package releasedb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/sfrapi"
)

const testSFRKey = "cle-factice"

// fakeSFR simule l'API des torrents de StreamFusion (/etat, /titres, /recherche).
type fakeSFR struct {
	mu         sync.Mutex
	srv        *httptest.Server
	revision   string
	cats       []string
	etatStatus int
	titres     []sfrapi.Titre
	titresPage int // taille de page de /titres
	titresFail int // numéro (1…) de l'appel /titres qui échoue
	pages      [][]sfrapi.Release
	rechFail   int // numéro (1…) de l'appel /recherche qui échoue
	calls      map[string]int
	queries    map[string][]string
	bodies     []map[string]any
	badKey     int
}

func newFakeSFR(t *testing.T) *fakeSFR {
	t.Helper()
	f := &fakeSFR{revision: "r1", cats: []string{"public"}, titresPage: 2, calls: map[string]int{}, queries: map[string][]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/", f.handle)
	f.srv = httptest.NewServer(http.StripPrefix("/api/torrents/v1", mux))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSFR) url() string { return f.srv.URL + "/api/torrents/v1" }

func (f *fakeSFR) client(t *testing.T) *sfrapi.Client {
	t.Helper()
	cl, err := sfrapi.New(f.url(), testSFRKey)
	if err != nil {
		t.Fatal(err)
	}
	return cl
}

func (f *fakeSFR) cfg() SFRSettings {
	return SFRSettings{Enabled: true, API: true, URL: f.url(), Key: testSFRKey}
}

func (f *fakeSFR) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

func (f *fakeSFR) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("torrents-key") != testSFRKey {
		f.badKey++
		http.Error(w, `{"detail":{"code":"cle"}}`, http.StatusUnauthorized)
		return
	}
	f.calls[r.URL.Path]++
	f.queries[r.URL.Path] = append(f.queries[r.URL.Path], r.URL.RawQuery)
	var body map[string]any
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.bodies = append(f.bodies, body)
	}
	apres := 0
	if s, ok := body["apres"].(string); ok {
		apres, _ = strconv.Atoi(s)
	}
	switch r.URL.Path {
	case "/etat":
		if f.etatStatus != 0 {
			http.Error(w, `{"detail":{"code":"refus"}}`, f.etatStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(sfrapi.Etat{Version: 1, Revision: f.revision, CategoriesAutorisees: f.cats})
	case "/titres":
		if f.titresFail > 0 && f.calls["/titres"] == f.titresFail {
			http.Error(w, `{"detail":{"code":"indispo"}}`, http.StatusServiceUnavailable)
			return
		}
		end := min(apres+f.titresPage, len(f.titres))
		out := map[string]any{"elements": f.titres[apres:end], "suivant": nil}
		if end < len(f.titres) {
			out["suivant"] = strconv.Itoa(end)
		}
		_ = json.NewEncoder(w).Encode(out)
	case "/recherche":
		if f.rechFail > 0 && f.calls["/recherche"] == f.rechFail {
			http.Error(w, `{"detail":{"code":"indispo"}}`, http.StatusServiceUnavailable)
			return
		}
		out := map[string]any{"elements": f.pages[apres], "suivant": nil}
		if apres+1 < len(f.pages) {
			out["suivant"] = strconv.Itoa(apres + 1)
		}
		_ = json.NewEncoder(w).Encode(out)
	default:
		http.NotFound(w, r)
	}
}

func apiRelease(i int, title string) sfrapi.Release {
	return sfrapi.Release{ID: "id" + strconv.Itoa(i), RawTitle: title, InfoHash: fmt.Sprintf("%040x", i), Size: 1 << 30,
		TMDBID: 42, TMDBMediaType: "movie", Seasons: []int{}, Episodes: []int{}, CreatedAt: 100}
}

func apiPages(pages, per int) [][]sfrapi.Release {
	n := 0
	var out [][]sfrapi.Release
	for p := 0; p < pages; p++ {
		var page []sfrapi.Release
		for i := 0; i < per; i++ {
			n++
			page = append(page, apiRelease(n, "Film.2020.FRENCH.1080p."+strconv.Itoa(n)))
		}
		out = append(out, page)
	}
	return out
}

func TestSearchSFRAPIPaginatesAndDedupes(t *testing.T) {
	f := newFakeSFR(t)
	f.pages = apiPages(3, 120)
	f.pages[2][0] = f.pages[0][0] // même empreinte sur deux pages
	req := core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}}
	got, err := SearchSFR(context.Background(), f.cfg(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 359 || f.count("/recherche") != 3 {
		t.Fatalf("%d résultats en %d appels", len(got), f.count("/recherche"))
	}
	if f.badKey != 0 {
		t.Fatal("en-tête torrents-key manquant")
	}
	if b := f.bodies[0]; b["tmdb_id"] != float64(42) || b["media_type"] != "movie" {
		t.Fatalf("corps : %v", b)
	}
	if f.bodies[1]["apres"] != "1" || f.bodies[2]["apres"] != "2" {
		t.Fatalf("curseur non suivi : %v", f.bodies)
	}
}

func TestSearchSFRAPISeasonEpisodeFilter(t *testing.T) {
	f := newFakeSFR(t)
	r := apiRelease(1, "Serie.S02E03.FRENCH.1080p")
	r.TMDBMediaType, r.Seasons, r.Episodes = "tv", []int{2}, []int{3}
	f.pages = [][]sfrapi.Release{{r}}
	req := core.SearchRequest{Type: core.TypeEpisode, Season: 2, Episode: 3, IDs: core.IDs{TMDB: 42}}
	got, err := SearchSFR(context.Background(), f.cfg(), req)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	b := f.bodies[0]
	if b["media_type"] != "tv" || b["saison"] != float64(2) || b["episode"] != float64(3) {
		t.Fatalf("filtre non transmis : %v", b)
	}
}

func TestSearchSFRAPIErrorKeepsPartialResultsAndHidesKey(t *testing.T) {
	f := newFakeSFR(t)
	f.pages = apiPages(3, 10)
	f.rechFail = 2
	got, err := SearchSFR(context.Background(), f.cfg(), core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}})
	if len(got) != 10 || err == nil || !errors.Is(err, core.ErrSourceUnavailable) {
		t.Fatalf("%d résultats, %v", len(got), err)
	}
	if strings.Contains(err.Error(), testSFRKey) || strings.Contains(err.Error(), f.srv.URL) {
		t.Fatalf("erreur trop bavarde : %v", err)
	}
	// Clé refusée : erreur d'autorisation, sans clé ni adresse.
	cfg := f.cfg()
	cfg.Key = "mauvaise-cle-factice"
	_, err = SearchSFR(context.Background(), cfg, core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}})
	if !errors.Is(err, core.ErrUnauthorized) || strings.Contains(err.Error(), cfg.Key) || strings.Contains(err.Error(), f.srv.URL) {
		t.Fatalf("clé refusée : %v", err)
	}
}

func TestSFRAPIModeSettingsAndAlko(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_SFR": "on", "PSE_SFR_URL": "http://hote.test:8080/api/torrents/v1"})()
	cfg := LoadSFRSettings()
	if !cfg.API || cfg.Enabled {
		t.Fatalf("mode API sans clé : %+v", cfg)
	}
	pseenv.Replace(map[string]string{"PSE_SFR": "on", "PSE_SFR_URL": "https://hote.test/api/torrents/v1", "PSE_SFR_KEY": testSFRKey, "PSE_SFR_UNKNOWN": "on"})
	cfg = LoadSFRSettings()
	if !cfg.API || !cfg.Enabled || !cfg.Unknown || cfg.Key != testSFRKey || cfg.Every.Hours() != 3 {
		t.Fatalf("mode API avec clé : %+v", cfg)
	}
	pseenv.Replace(map[string]string{"PSE_SFR": "on", "PSE_SFR_URL": "postgres://u:p@hote.test/db"})
	if cfg = LoadSFRSettings(); cfg.API || !cfg.Enabled {
		t.Fatalf("mode PostgreSQL : %+v", cfg)
	}
	// Sans clé, SearchSFR ne fait rien.
	got, err := SearchSFR(context.Background(), SFRSettings{API: true, URL: "http://hote.test/api/torrents/v1"}, core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}})
	if got != nil || err != nil {
		t.Fatal(got, err)
	}
	// Les Alkodiques ne passent jamais par l'API.
	got, err = SearchSFRAlko(context.Background(), SFRSettings{Enabled: true, API: true, URL: "http://hote.test/api/torrents/v1", Key: testSFRKey}, core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}})
	if got != nil || err != nil {
		t.Fatal(got, err)
	}
}

func apiTitre(id int, media string, rel int) sfrapi.Titre {
	return sfrapi.Titre{TMDBID: id, MediaType: media, Releases: rel, Langues: sfrapi.Langues{FR: rel}}
}

func TestSFRAPISyncFillsSkipsAndDiffs(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 2), apiTitre(2, "tv", 3), apiTitre(3, "movie", 1),
		apiTitre(0, "movie", 1), apiTitre(4, "music", 1), apiTitre(5, "TV", 4)}
	cl, cfg := f.client(t), f.cfg()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	got := titlesOf(t, e.s.st, SFRAPISourceID)
	if len(got) != 4 || got[core.MovieKey(1)].Releases != 2 || got[core.ShowKey(2)].Releases != 3 ||
		got[core.MovieKey(3)].Releases != 1 || got[core.ShowKey(5)].FR != 4 {
		t.Fatalf("table : %+v", got)
	}
	if st := e.s.st.LoadSFRStatus(e.ctx); st.State != "ok" || st.Titles != 4 || st.Releases != 10 || !st.API {
		t.Fatalf("état : %+v", st)
	}
	// Même révision, même périmètre : aucune lecture de /titres, aucune écriture.
	calls := f.count("/titres")
	f.mu.Lock()
	f.titres = []sfrapi.Titre{apiTitre(9, "movie", 9)}
	f.mu.Unlock()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	if f.count("/titres") != calls || len(titlesOf(t, e.s.st, SFRAPISourceID)) != 4 {
		t.Fatal("la passe n'a pas été sautée")
	}
	// Nouvelle révision : le diff retire, met à jour et ajoute.
	f.mu.Lock()
	f.revision = "r2"
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 5), apiTitre(2, "tv", 3), apiTitre(6, "movie", 1)}
	f.mu.Unlock()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	got = titlesOf(t, e.s.st, SFRAPISourceID)
	if len(got) != 3 || got[core.MovieKey(1)].Releases != 5 || got[core.MovieKey(6)].Releases != 1 {
		t.Fatalf("diff : %+v", got)
	}
	if _, ok := got[core.MovieKey(3)]; ok {
		t.Fatal("titre retiré encore présent")
	}
}

func TestSFRAPISyncPerimeter(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 1)}
	cfg := f.cfg()
	cfg.Private, cfg.Unknown = true, true
	if err := e.s.sfrAPISync(e.ctx, f.client(t), cfg); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/etat", "/titres"} {
		for _, q := range f.queries[p] {
			if strings.Contains(q, "prives") || strings.Contains(q, "inconnus") {
				t.Fatalf("%s demandé hors périmètre autorisé : %q", p, q)
			}
		}
	}
	// Privés autorisés, inconnus non : seul prives=true part.
	f.mu.Lock()
	f.cats, f.revision = []string{"public", "prive"}, "r2"
	f.mu.Unlock()
	if err := e.s.sfrAPISync(e.ctx, f.client(t), cfg); err != nil {
		t.Fatal(err)
	}
	last := f.queries["/titres"][len(f.queries["/titres"])-1]
	if last != "prives=true" {
		t.Fatalf("périmètre des titres : %q", last)
	}
}

func TestSFRAPISyncFailedPageKeepsOldShare(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 1), apiTitre(2, "movie", 1), apiTitre(3, "movie", 1)}
	cl, cfg := f.client(t), f.cfg()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.revision = "r2"
	f.titres = []sfrapi.Titre{apiTitre(7, "movie", 1), apiTitre(8, "movie", 1), apiTitre(9, "movie", 1)}
	f.titresFail = f.calls["/titres"] + 2 // la deuxième page de la nouvelle passe échoue
	f.mu.Unlock()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err == nil {
		t.Fatal("échec attendu")
	}
	got := titlesOf(t, e.s.st, SFRAPISourceID)
	if len(got) != 3 || got[core.MovieKey(1)].Releases != 1 {
		t.Fatalf("ancienne part perdue : %+v", got)
	}
	if _, ok := got[core.MovieKey(7)]; ok {
		t.Fatal("part partielle appliquée")
	}
}

func TestSFRAPICycleForbiddenClearsShare(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 1)}
	cfg := f.cfg()
	if err := e.s.sfrAPICycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if sig, _ := e.s.st.sfrGet(e.ctx, sfrAPISigKey); sig == "" {
		t.Fatal("signature non enregistrée")
	}
	f.mu.Lock()
	f.etatStatus = http.StatusForbidden
	f.mu.Unlock()
	err := e.s.sfrAPICycle(e.ctx, cfg)
	if !errors.Is(err, sfrapi.ErrInterdit) {
		t.Fatal(err)
	}
	if n, _, _ := e.s.st.CountSourceTitles(e.ctx, SFRAPISourceID); n != 0 {
		t.Fatal("part non vidée")
	}
	if sig, _ := e.s.st.sfrGet(e.ctx, sfrAPISigKey); sig != "" {
		t.Fatal("signature non effacée")
	}
	// Une panne passagère (503) conserve la part.
	f.mu.Lock()
	f.etatStatus = 0
	f.mu.Unlock()
	if err := e.s.sfrAPICycle(e.ctx, cfg); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.etatStatus = http.StatusServiceUnavailable
	f.mu.Unlock()
	if err := e.s.sfrAPICycle(e.ctx, cfg); err == nil {
		t.Fatal("503 attendu")
	}
	if n, _, _ := e.s.st.CountSourceTitles(e.ctx, SFRAPISourceID); n != 1 {
		t.Fatal("part perdue sur une panne passagère")
	}
}

func TestIndexerSourcesIgnoreSFRSearchInAPIMode(t *testing.T) {
	cfg := config.Config{Indexers: []config.Indexer{{ID: core.SFRSearchIndexerID, Name: "SFR", Enabled: true}}}
	mk := func(api bool) *Service {
		return New(Deps{Config: func() config.Config { return cfg },
			Settings: Settings{Daily: 10, Sources: []string{core.SFRSearchIndexerID}, SFR: SFRSettings{Enabled: true, API: api}}})
	}
	if got := mk(true).sources(); len(got) != 0 {
		t.Fatalf("source retenue en mode API : %v", got)
	}
	if got := mk(false).sources(); len(got) != 1 || got[0].id != core.SFRSearchIndexerID {
		t.Fatalf("source perdue en mode PostgreSQL : %v", got)
	}
}
