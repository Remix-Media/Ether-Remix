package plex

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/music"
	"github.com/braedonsaunders/ether/internal/store"
)

const (
	musicArtistKey  = "50000000000000027"
	musicArtistPath = "/library/metadata/" + musicArtistKey
	musicTrackKey   = "52000000000000042"
	musicCover      = "0123456789abcdef0123456789abcdef"
)

type musicCalls struct {
	top, tracks, playlists, detail, entries atomic.Int32
}

type testTrackReader struct{ *strings.Reader }

func (testTrackReader) Close() error { return nil }

type artistResolver struct{}

func (artistResolver) Resolve(_ context.Context, tr music.Track) (music.Stream, error) {
	return music.Stream{Mime: "audio/flac", Provider: "test", Open: func() (io.ReadSeekCloser, time.Time, error) {
		payload := fmt.Sprintf("fLaC-test-%d", tr.ID)
		return testTrackReader{strings.NewReader(payload)}, time.Time{}, nil
	}}, nil
}

// Les requêtes traversent le routeur et le sérialiseur Plex avec le vrai
// serveur Musique, y compris la couche des bibliothèques personnelles.
func artistFixture(t *testing.T) (*fixture, *musicCalls) {
	t.Helper()
	calls := new(musicCalls)
	dz := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/artist/27":
			fmt.Fprint(w, `{"id":27,"name":"Alpha"}`)
		case "/artist/27/albums":
			fmt.Fprint(w, `{"data":[{"id":11,"title":"Studio","record_type":"album","release_date":"2020-05-01"},{"id":12,"title":"Court","record_type":"EP","release_date":"2021-10-10"},{"id":13,"title":"Live at Home"},{"id":14,"title":"Sélection","record_type":"compile"},{"id":15,"title":"Remixes"}]}`)
		case "/artist/27/top":
			calls.top.Add(1)
			fmt.Fprint(w, `{"data":[{"id":41,"title":"Premier"},{"id":42,"title":"Second"}]}`)
		case "/track/43":
			calls.tracks.Add(1)
			fmt.Fprint(w, `{"id":43,"title":"Hors liste"}`)
		case "/track/42":
			calls.tracks.Add(1)
			fmt.Fprint(w, `{"id":42,"title":"Second"}`)
		case "/track/44":
			http.NotFound(w, r)
		case "/artist/27/related":
			fmt.Fprint(w, `{"data":[{"id":28,"name":"Beta"}]}`)
		case "/artist/28/related":
			fmt.Fprint(w, `{"data":[{"id":27,"name":"Alpha"}]}`)
		case "/artist/27/radio":
			fmt.Fprint(w, `{"data":[{"id":91,"title":"Radio Alpha"}]}`)
		case "/artist/28/radio":
			fmt.Fprint(w, `{"data":[{"id":92,"title":"Radio Beta"}]}`)
		case "/artist/27/playlists":
			calls.playlists.Add(1)
			if r.URL.Query().Get("limit") != "20" {
				t.Errorf("limite de playlists %s", r.URL)
			}
			fmt.Fprintf(w, `{"data":[{"id":123,"title":"Sélection publique","md5_image":%q,"picture_type":"playlist"}]}`, musicCover)
		case "/playlist/123":
			calls.detail.Add(1)
			fmt.Fprintf(w, `{"id":123,"title":"Sélection publique","md5_image":%q,"picture_type":"playlist","public":true}`, musicCover)
		case "/playlist/123/tracks":
			calls.entries.Add(1)
			fmt.Fprint(w, `{"data":[{"id":41,"title":"Premier"},{"id":45,"title":"Indisponible","readable":false},{"id":42,"title":"Second"}]}`)
		case "/artist/28", "/artist/28/albums", "/artist/28/playlists":
			http.NotFound(w, r)
		default:
			if strings.HasPrefix(r.URL.Path, "/images/playlist/"+musicCover+"/") {
				fmt.Fprint(w, "image de la playlist")
				return
			}
			t.Errorf("requête Deezer inattendue %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(dz.Close)
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	src := music.NewDeezerSource(artistResolver{}, dz.Client())
	src.API, src.Images = dz.URL, dz.URL+"/images"
	srv := music.NewServer(music.Options{Source: &music.OwnedSource{Remote: src, DB: db}, Library: music.NewLibrary(db), Playlists: &music.Playlists{DB: db}, Media: dz.Client()})
	frontend.SetPSEMusic(srv)
	t.Cleanup(func() { frontend.SetPSEMusic(nil) })
	f := newFixture()
	t.Cleanup(func() { f.srv.Close() })
	return f, calls
}

func artistQueue(t *testing.T, f *fixture, uri, track string) map[string]any {
	t.Helper()
	v := url.Values{"type": {"audio"}, "uri": {uri}}
	if track != "" {
		v.Set("key", "/library/metadata/"+track)
	}
	rec := f.request(t, "POST", "/playQueues?"+v.Encode(), map[string]string{"Accept": "application/json"})
	if rec.Code != 200 {
		t.Fatalf("file %s : %d %s", uri, rec.Code, rec.Body)
	}
	return decodeJSON(t, rec)
}

func TestPSEMusicArtistFilterAndQueue(t *testing.T) {
	f, calls := artistFixture(t)
	section := "/library/sections/5053/all?artist.id=" + musicArtistKey
	top := section + "&type=10&sort=ratingCount:desc"
	get := func(path string) map[string]any { return decodeJSON(t, f.get(t, path, jsonAccept...)) }
	for path, want := range map[string]string{
		section + "&type=8":                "Alpha",
		section + "&type=9&sort=year:desc": "Court",
		top:                                "Premier",
		top + "&X-Plex-Container-Start=1&X-Plex-Container-Size=1": "Second",
	} {
		mc := get(path)
		items, _ := mc["Metadata"].([]any)
		if len(items) == 0 || items[0].(map[string]any)["title"] != want {
			t.Fatalf("%s : %v", path, mc)
		}
	}
	for _, uri := range []string{
		"server://machine/com.plexapp.plugins.library" + top,
		"library://uuid/directory/" + url.PathEscape(top),
		"library://uuid/directory/" + url.QueryEscape(url.QueryEscape(top)),
	} {
		q := artistQueue(t, f, uri, musicTrackKey)
		if q["playQueueSelectedMetadataItemID"] != musicTrackKey || q["playQueueSelectedItemOffset"] != float64(1) || q["playQueueTotalCount"] != float64(2) {
			t.Fatalf("sélection %s : %v", uri, q)
		}
	}
	const missing = "52000000000000043"
	q := artistQueue(t, f, top, missing)
	if q["playQueueSelectedMetadataItemID"] != missing || q["playQueueSelectedItemOffset"] != float64(0) || q["playQueueTotalCount"] != float64(3) {
		t.Fatalf("hors liste : %v", q)
	}
	if calls.top.Load() != 1 || calls.tracks.Load() != 1 {
		t.Fatalf("appels top=%d, titres individuels=%d", calls.top.Load(), calls.tracks.Load())
	}
	if rec := f.request(t, "POST", "/playQueues?uri="+url.QueryEscape(top)+"&key=/library/metadata/52000000000000044", nil); rec.Code != 404 {
		t.Fatalf("titre introuvable : %d", rec.Code)
	}
}

func TestPSEMusicArtistRows(t *testing.T) {
	f, calls := artistFixture(t)
	get := func(path string) map[string]any { return decodeJSON(t, f.get(t, path, jsonAccept...)) }
	albums := get(musicArtistPath + "/children")
	if albums["size"] != float64(1) || albums["Metadata"].([]any)[0].(map[string]any)["title"] != "Studio" {
		t.Fatalf("albums %v", albums)
	}
	expected := map[string]string{
		"music.singles":      "Court",
		"music.live":         "Live at Home",
		"music.compilations": "Sélection",
		"music.remixes":      "Remixes",
		"music.similar":      "Beta",
		"music.radio":        "Radio Alpha",
		"music.playlists":    "Sélection publique",
	}
	var playlist map[string]any
	for _, n := range []int{27, 28} {
		artist := "500000000000000" + strconv.Itoa(n)
		if n == 28 {
			expected = map[string]string{"music.similar": "Alpha", "music.radio": "Radio Beta"}
		}
		rows, _ := get("/hubs/metadata/" + artist + "/related")["Hub"].([]any)
		for _, row := range rows {
			hub := row.(map[string]any)
			id := hub["hubIdentifier"].(string)
			key, _ := hub["key"].(string)
			if !strings.HasPrefix(key, "/library/metadata/"+artist+"/") || hub["hubKey"] != key || expected[id] == "" {
				t.Fatalf("rangée %v", hub)
			}
			path, err := url.Parse(key)
			if err != nil {
				t.Fatal(err)
			}
			v := path.Query()
			v.Set("excludeElements", "Media")
			v.Set("X-Plex-Container-Start", "0")
			v.Set("X-Plex-Container-Size", "1")
			mc := get(path.Path + "?" + v.Encode())
			items, _ := mc["Metadata"].([]any)
			if len(items) != 1 || items[0].(map[string]any)["title"] != expected[id] || hub["Metadata"].([]any)[0].(map[string]any)["title"] != expected[id] {
				t.Fatalf("relecture de %s : %v", key, mc)
			}
			if id == "music.radio" {
				q := artistQueue(t, f, "library://uuid/directory/"+url.QueryEscape(key), "")
				if q["Metadata"].([]any)[0].(map[string]any)["title"] != expected[id] {
					t.Fatalf("file radio : %v", q)
				}
			}
			if id == "music.playlists" {
				playlist = items[0].(map[string]any)
			}
			delete(expected, id)
		}
		if len(expected) != 0 {
			t.Fatalf("rangées absentes %v", expected)
		}
	}
	if playlist["leafCount"] != nil {
		t.Fatal("nombre de titres inconnu annoncé")
	}
	composite := playlist["composite"].(string)
	for _, path := range []string{composite, playlist["thumb"].(string), "/photo/:/transcode?width=250&url=" + url.QueryEscape(composite)} {
		if got := f.get(t, path); got.Code != 200 || got.Body.String() != "image de la playlist" {
			t.Fatalf("jaquette %s : %d %s", path, got.Code, got.Body)
		}
	}
	if calls.detail.Load() != 0 || calls.entries.Load() != 0 {
		t.Fatal("playlist relue pour la rangée ou son image")
	}
	rk := playlist["ratingKey"].(string)
	if pl := get("/playlists/" + rk)["Metadata"].([]any)[0].(map[string]any); pl["leafCount"] != float64(2) {
		t.Fatalf("taille %v", pl)
	}
	for _, path := range []string{playlist["key"].(string), "/library/metadata/" + rk + "/children"} {
		if mc := get(path); mc["size"] != float64(2) {
			t.Fatalf("titres %s : %v", path, mc)
		}
		q := artistQueue(t, f, path, musicTrackKey)
		if q["playQueueSelectedItemOffset"] != float64(1) || q["playQueueTotalCount"] != float64(2) {
			t.Fatalf("file playlist : %v", q)
		}
		track := q["Metadata"].([]any)[1].(map[string]any)
		media := track["Media"].([]any)[0].(map[string]any)
		part := media["Part"].([]any)[0].(map[string]any)
		if got := f.get(t, part["key"].(string)); got.Code != 200 || got.Body.String() != "fLaC-test-42" {
			t.Fatalf("lecture du second titre : %d %s", got.Code, got.Body)
		}
		// La suppression ne doit affecter ni la playlist ni la prochaine file.
		first := q["Metadata"].([]any)[0].(map[string]any)
		if first["title"] != "Premier" {
			t.Fatalf("playlist modifiée par la file : %v", first)
		}
		target := fmt.Sprintf("/playQueues/%.0f/items/%.0f", q["playQueueID"], first["playQueueItemID"])
		if got := f.request(t, "DELETE", target, nil); got.Code != 200 {
			t.Fatalf("suppression de la file : %d", got.Code)
		}
	}
	if got := f.request(t, "DELETE", "/playlists/"+rk, nil); got.Code != 403 {
		t.Fatalf("suppression : %d", got.Code)
	}
	if calls.playlists.Load() != 1 || calls.detail.Load() != 1 || calls.entries.Load() != 1 {
		t.Fatalf("cache playlists %d, fiche %d, pistes %d", calls.playlists.Load(), calls.detail.Load(), calls.entries.Load())
	}
	if got := get("/playlists?playlistType=audio"); got["size"] != float64(0) {
		t.Fatalf("playlist publique enregistrée %v", got)
	}
}
