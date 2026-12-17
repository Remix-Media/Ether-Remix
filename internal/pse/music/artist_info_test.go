package music

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/plex/model"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestPlexArtistEnrichment(t *testing.T) {
	const mbid = "01234567-89ab-cdef-0123-456789abcdef"
	const fakeARL = "test-artist-session"
	var searches, bios atomic.Int32
	var mbMu sync.Mutex
	var mbStarts []time.Time

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != artistInfoUA {
			t.Errorf("%s User-Agent = %q", r.URL.Path, r.UserAgent())
		}
		if r.URL.Path != "/deezer" && (r.Header.Get("Cookie") != "" || strings.Contains(r.URL.RawQuery, fakeARL)) {
			t.Errorf("session Deezer transmise à %s", r.URL.Path)
		}
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/wikidata":
			switch {
			case q.Get("srsearch") == "haswbstatement:P2722=5":
				searches.Add(1)
				fmt.Fprint(w, `{"query":{"search":[{"title":"Q1"}]}}`)
			case q.Get("ids") == "Q1":
				fmt.Fprintf(w, `{"entities":{"Q1":{"sitelinks":{"frwiki":{"title":"Artiste français"},"enwiki":{"title":"English artist"}},"claims":{"P434":[{"mainsnak":{"datavalue":{"value":%q}}}],"P27":[{"mainsnak":{"datavalue":{"value":{"id":"Q2"}}}}]}}}}`, mbid)
			case q.Get("ids") == "Q2":
				fmt.Fprint(w, `{"entities":{"Q2":{"labels":{"fr":{"value":"Belgique"},"en":{"value":"Belgium"}}}}}`)
			default:
				t.Errorf("requête Wikidata inattendue : %s", r.URL)
				http.NotFound(w, r)
			}
		case "/fr/api/rest_v1/page/summary/Artiste_français":
			http.NotFound(w, r)
		case "/en/api/rest_v1/page/summary/English_artist":
			fmt.Fprint(w, `{"extract":"Biographie Wikipédia","originalimage":{"source":"https://upload.wikimedia.org/wikipedia/commons/Artiste.jpg","width":4000},"thumbnail":{"source":"https://upload.wikimedia.org/wikipedia/commons/thumb/Artiste.jpg/400px-Artiste.jpg","width":400}}`)
		case "/mb/artist/" + mbid:
			mbMu.Lock()
			mbStarts = append(mbStarts, time.Now())
			mbMu.Unlock()
			if q.Get("inc") != "genres" || q.Get("fmt") != "json" {
				t.Errorf("requête MusicBrainz : %s", r.URL)
			}
			fmt.Fprint(w, `{"genres":[{"name":"pop","count":1},{"name":"électro","count":5},{"name":"chanson","count":4},{"name":"dance","count":3},{"name":"rock","count":2},{"name":"jazz","count":0}]}`)
		case "/deezer":
			if cookie, err := r.Cookie("arl"); err != nil || cookie.Value != fakeARL {
				t.Error("session absente de la requête Deezer")
			}
			switch q.Get("method") {
			case "deezer.getUserData":
				fmt.Fprint(w, `{"results":{"checkForm":"test-token","USER":{"USER_ID":42}}}`)
			case "deezer.pageArtist":
				var body struct {
					ID   string `json:"art_id"`
					Lang string `json:"lang"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID != "5" ||
					body.Lang != "fr" || q.Get("api_token") != "test-token" {
					t.Errorf("requête pageArtist : %v, %v", body, err)
				}
				if bios.Add(1) == 1 {
					fmt.Fprint(w, `{"results":{"BIO":{"BIO":"<b>Biographie Deezer</b><br />Deuxième ligne &amp; suite"}}}`)
				} else {
					http.Error(w, "indisponible", http.StatusServiceUnavailable)
				}
			default:
				t.Errorf("méthode Deezer inattendue : %s", r.URL)
				http.NotFound(w, r)
			}
		case "/wikipedia/commons/thumb/Artiste.jpg/1920px-Artiste.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			fmt.Fprint(w, "image Wikimedia")
		default:
			t.Errorf("chemin inattendu : %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)

	deezer := fakeDiscoverDeezer(t)
	source := NewDeezerSource(nil, deezer.Client())
	source.API = deezer.URL
	data, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = data.Close() })
	s := NewServer(Options{
		Source:         source,
		Library:        NewLibrary(data),
		ArtistARL:      fakeARL,
		ArtistLanguage: func() string { return "fr-FR" },
	})
	now := time.Now()
	s.clock = func() time.Time { return now }
	s.artistMeta.wikidataAPI = upstream.URL + "/wikidata"
	s.artistMeta.wikipedia = upstream.URL + "/%s"
	s.artistMeta.mb = upstream.URL + "/mb"
	s.artistMeta.deezerGW = upstream.URL + "/deezer"
	localURL, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	s.artistMeta.http.Transport = artistInfoTestTransport{upstream.Client().Transport, localURL}

	env := frontend.PSEMusicPlex{Write: func(w http.ResponseWriter, _ *http.Request, v any) {
		b, err := model.Marshal(v, model.XML)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(b)
	}}
	request := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		if !s.ServePlex(rec, httptest.NewRequest(method, path, nil), 1, env) || rec.Code != http.StatusOK {
			t.Fatalf("%s %s : %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec
	}
	artist := "/library/metadata/" + psemKey(psemArtist, 5)
	request(http.MethodGet, artist+"/children")
	if searches.Load() != 0 || bios.Load() != 0 {
		t.Fatal("la liste des albums a chargé la biographie")
	}

	detail := request(http.MethodGet, artist).Body.String()
	artwork := artist + "/art/wiki"
	for _, want := range []string{
		"Biographie Deezer", "Deuxième ligne &amp; suite", `<Country tag="Belgique"`,
		`<Genre tag="Électro"`, `<Genre tag="Rock"`, `art="` + artwork + `"`,
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("fiche sans %q : %s", want, detail)
		}
	}
	if strings.Contains(detail, `tag="Pop"`) || strings.Count(detail, "<Genre ") != 4 ||
		strings.Index(detail, `tag="Électro"`) > strings.Index(detail, `tag="Rock"`) {
		t.Errorf("genres non classés : %s", detail)
	}
	got := request(http.MethodGet, "/photo/:/transcode?url="+url.QueryEscape(artwork))
	if got.Body.String() != "image Wikimedia" || got.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("image de fond : %s (%s)", got.Body.String(), got.Header().Get("Content-Type"))
	}
	if got := request(http.MethodHead, artwork); got.Body.Len() != 0 || got.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("HEAD art : %s (%s)", got.Body.String(), got.Header().Get("Content-Type"))
	}

	now = now.Add(24*time.Hour - time.Second)
	request(http.MethodGet, artist)
	if searches.Load() != 1 || bios.Load() != 1 {
		t.Fatal("fiche rechargée avant l’expiration du cache")
	}
	now = now.Add(time.Second)
	if detail := request(http.MethodGet, artist).Body.String(); !strings.Contains(detail, "Biographie Wikipédia") {
		t.Fatalf("biographie de repli après l’expiration du cache : %s", detail)
	}
	if searches.Load() != 2 || bios.Load() != 2 {
		t.Fatal("fiche non rechargée après 24 h")
	}
	mbMu.Lock()
	defer mbMu.Unlock()
	if len(mbStarts) != 2 || mbStarts[1].Sub(mbStarts[0]) < 990*time.Millisecond {
		t.Errorf("cadence MusicBrainz : %v", mbStarts)
	}
}

// Toutes les requêtes restent locales, y compris le relais de l'URL Wikimedia.
type artistInfoTestTransport struct {
	http.RoundTripper
	local *url.URL
}

func (tr artistInfoTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host == "upload.wikimedia.org" {
		req = req.Clone(req.Context())
		req.URL.Scheme, req.URL.Host = tr.local.Scheme, tr.local.Host
	}
	if req.URL.Host != tr.local.Host {
		return nil, fmt.Errorf("requête inattendue : %s", req.URL.Host)
	}
	return tr.RoundTripper.RoundTrip(req)
}

func TestArtistInfoRejectsExternalArtwork(t *testing.T) {
	for _, raw := range []string{
		"http://upload.wikimedia.org/file.jpg",
		"https://upload.wikimedia.org.example.com/file.jpg",
		"https://upload.wikimedia.org@127.0.0.1/file.jpg",
		"https://upload.wikimedia.org/file.svg",
	} {
		if wikimediaImage(raw) {
			t.Errorf("image acceptée : %s", raw)
		}
	}
}
