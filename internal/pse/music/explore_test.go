package music

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

func TestExplorerPaginationFallbackAndSaveIsolation(t *testing.T) {
	var requests atomic.Int32
	dzsrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/genre":
			w.Write([]byte(`{"data":[{"id":132,"name":"Pop"}]}`))
		case "/chart/132/albums":
			if r.URL.Query().Get("limit") != "24" {
				t.Error("unbounded page")
			}
			if r.URL.Query().Get("index") == "24" {
				w.Write([]byte(`{"data":[]}`))
			} else {
				w.Write([]byte(`{"data":[{"id":1,"title":"Album","artist":{"id":2,"name":"Artiste"}}],"next":"https://untrusted.invalid/never-follow"}`))
			}
		case "/editorial/132/releases":
			w.Write([]byte(`{"data":[]}`))
		case "/search/playlist":
			if r.URL.Query().Get("q") != "nouveautés Pop" {
				t.Error(r.URL.RawQuery)
			}
			w.Write([]byte(`{"data":[{"id":3,"title":"Nouveautés pop"}]}`))
		case "/album/1":
			w.Write([]byte(`{"id":1,"title":"Album","nb_tracks":1,"artist":{"id":2,"name":"Artiste"},"tracks":{"data":[{"id":10,"title":"Morceau"}]}}`))
		case "/playlist/1109890291/tracks":
			w.Write([]byte(`{"data":[{"id":10,"album":{"id":1,"title":"Album"},"artist":{"id":2,"name":"Artiste"}},{"id":11,"album":{"id":1,"title":"Album"}}]}`))
		default:
			t.Error("unexpected request", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer dzsrv.Close()
	dz := NewDeezerSource(nil, dzsrv.Client())
	dz.API = dzsrv.URL
	pls := &Playlists{DB: store.OpenTest(t)}
	a := &PlaylistAPI{Sync: &PlaylistSync{Store: pls, Deezer: dz}, Viewers: func(context.Context) ([]Viewer, error) { return []Viewer{{7, "Owner"}, {8, "Other"}}, nil }}
	h := a.Handler()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	get := func(path string) explorePage {
		w := call("GET", path, "")
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var p explorePage
		json.Unmarshal(w.Body.Bytes(), &p)
		return p
	}
	p := get("/explore?mode=charts&genre=132")
	if !p.More || p.Next != 24 || len(p.Items) != 1 {
		t.Fatal(p)
	}
	before := requests.Load()
	get("/explore?mode=charts&genre=132")
	if requests.Load() != before {
		t.Fatal("cache missed")
	}
	p = get("/explore?mode=charts&genre=132&offset=24")
	if p.More || len(p.Items) != 0 {
		t.Fatal(p)
	}
	p = get("/explore?mode=releases&genre=132")
	if p.Note != "release-playlists" || p.Items[0].Kind != "playlist" {
		t.Fatal(p)
	}
	p = get("/explore?mode=country&country=FR")
	if len(p.Items) != 1 || p.Items[0].Artist != "Artiste" {
		t.Fatal(p)
	}
	for _, path := range []string{"/explore?offset=-24", "/explore?offset=1008", "/explore?offset=abc", "/explore?genre=-1", "/explore/detail?id=0&kind=album"} {
		if w := call("GET", path, ""); w.Code != 400 {
			t.Fatal(path, w.Code)
		}
	}
	before = requests.Load()
	if w := call("POST", "/explore/save", `{"viewer":999,"id":1,"kind":"album"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if requests.Load() != before {
		t.Fatal("unknown viewer reached source")
	}
	if w := call("GET", "/explore/detail?id=1&kind=album", ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := call("POST", "/explore/save", `{"viewer":7,"id":1,"kind":"album"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	owned, _ := pls.List(context.Background(), 7)
	other, _ := pls.List(context.Background(), 8)
	if len(owned) != 1 || len(owned[0].Tracks) != 1 || len(other) != 0 {
		t.Fatal(owned, other)
	}
	if requests.Load() != before+1 {
		t.Fatal("save should reuse preview without tracks refetch", requests.Load()-before)
	}
}

func TestDeezerPaceCancellationAndCooldown(t *testing.T) {
	p := &deezerPace{gap: time.Hour}
	if err := p.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := p.wait(ctx); err != context.DeadlineExceeded {
		t.Fatal(err)
	}
	p.cooldown()
	if err := p.wait(context.Background()); err != errDeezerQuota {
		t.Fatal(err)
	}
}

func TestSubsonicUsesAlbumAndArtistCache(t *testing.T) {
	var calls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/artist/2":
			w.Write([]byte(`{"id":2,"name":"Artiste"}`))
		case "/artist/2/albums":
			w.Write([]byte(`{"data":[{"id":1,"title":"Album"}]}`))
		case "/album/1":
			w.Write([]byte(`{"id":1,"title":"Album","nb_tracks":1,"artist":{"id":2,"name":"Artiste"},"tracks":{"data":[{"id":10,"title":"Morceau"}]}}`))
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer remote.Close()
	dz := NewDeezerSource(nil, remote.Client())
	dz.API = remote.URL
	s := NewServer(Options{Source: dz, Library: NewLibrary(store.OpenTest(t)), Auth: func(context.Context, string, string) (int64, error) { return 7, nil }})
	for i := 0; i < 3; i++ {
		for _, path := range []string{"getArtist?id=ar-2", "getAlbum?id=al-1"} {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, httptest.NewRequest("GET", "/rest/"+path+"&u=a&p=b&f=json&v=1.16.1&c=t", nil))
			if !strings.Contains(w.Body.String(), `"status":"ok"`) {
				t.Fatal(w.Body.String())
			}
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("three repeated artist plays caused %d upstream calls, want 3", calls.Load())
	}
}

func TestCatalogueCoalescesRequestsAndAllowsWaitingClientToCancel(t *testing.T) {
	m := newMemo(time.Minute, 10)
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	result := make(chan int, 1)
	go func() {
		v, _ := memoized(m, "album", time.Now(), func() (int, error) { close(entered); <-release; return 42, nil })
		result <- v
	}()
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := memoizedContext(ctx, m, "album", time.Now(), func() (int, error) { t.Error("duplicate upstream call"); return 0, nil })
	if err != context.DeadlineExceeded {
		t.Fatal(err)
	}
}

func TestDeezerEmbeddedTracksFallbackAndQuota(t *testing.T) {
	var tracksCalls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/album/1":
			w.Write([]byte(`{"id":1,"title":"Album","nb_tracks":2,"tracks":{"data":[{"id":10}],"next":"https://invalid.test/not-followed"}}`))
		case "/album/1/tracks":
			tracksCalls.Add(1)
			w.Write([]byte(`{"data":[{"id":10},{"id":11}]}`))
		case "/chart/0/albums":
			w.Write([]byte(`{"error":{"code":4,"message":"Quota limit exceeded"}}`))
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer remote.Close()
	dz := NewDeezerSource(nil, remote.Client())
	dz.API = remote.URL
	_, tt, err := dz.Album(context.Background(), 1)
	if err != nil || len(tt) != 2 || tracksCalls.Load() != 1 {
		t.Fatal(tt, err)
	}
	a := &PlaylistAPI{Sync: &PlaylistSync{Deezer: dz}}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/explore?mode=charts", nil))
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" || !strings.Contains(w.Body.String(), "minute") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDeezerAlbumNumbersSingleTracks(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/album/904902112" {
			t.Errorf("appel Deezer inattendu : %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`{"id":904902112,"title":"What Is Love","nb_tracks":4,"tracks":{"data":[{"id":10},{"id":11},{"id":12,"track_position":7,"disk_number":2},{"id":13}]}}`))
	}))
	defer remote.Close()
	dz := NewDeezerSource(nil, remote.Client())
	dz.API = remote.URL

	_, tracks, err := dz.Album(context.Background(), 904902112)
	if err != nil || len(tracks) != 4 {
		t.Fatalf("pistes de l’album : %v, %v", tracks, err)
	}
	for i, want := range []int{1, 2, 7, 4} {
		if tracks[i].ID != int64(10+i) || tracks[i].Number != want {
			t.Errorf("piste %d : id=%d, numéro=%d, numéro attendu=%d", i+1, tracks[i].ID, tracks[i].Number, want)
		}
	}
	if tracks[2].Volume != 2 {
		t.Errorf("disque = %d, attendu 2", tracks[2].Volume)
	}
}
