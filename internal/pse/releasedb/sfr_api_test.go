package releasedb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/sfrapi"
)

const testSFRKey = "cle-factice"

// fakeSFR simule l'API des torrents de StreamFusion (/etat, /titres, /recherche).
type fakeSFR struct {
	mu          sync.Mutex
	srv         *httptest.Server
	revision    string
	filtres     bool
	cats        []string
	etatStatus  int
	etatPerFail bool // /etat avec périmètre (privés/inconnus) répond 503
	titres      []sfrapi.Titre
	titresPage  int // taille de page de /titres
	titresFail  int // numéro (1…) de l'appel /titres qui échoue
	pages       [][]sfrapi.Release
	rechFail    int // numéro (1…) de l'appel /recherche qui échoue
	calls       map[string]int
	queries     map[string][]string
	bodies      []map[string]any
	badKey      int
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
		if f.etatPerFail && r.URL.RawQuery != "" {
			http.Error(w, `{"detail":{"code":"indispo"}}`, http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(sfrapi.Etat{Version: 1, Revision: f.revision, CategoriesAutorisees: f.cats, FiltresTitres: f.filtres})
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

func TestSFRAPITitleSelection(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	key := core.ShowKey(67915)
	sfrCatalog(t, e, "show", key)
	strict := NewPlayable(2, "lang=fr,vff,vfi,multi;min=1080;cached=1", false)
	t.Cleanup(OverridePlayable(strict))
	cl, cfg := f.client(t), f.cfg()
	syncTitles := func() {
		t.Helper()
		if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
			t.Fatal(err)
		}
	}
	check := func(p PlayableSettings, want bool) {
		t.Helper()
		clause, args := p.PlayableSQL(e.s.st.db, "t.key", false)
		if got := visibleBy(t, e.s.st, clause, args, key); got != want {
			t.Fatalf("filtre %q, visible %v, attendu %v", p.raw, got, want)
		}
	}
	f.titresPage = 1
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 1), apiTitre(67915, "tv", 3)}
	// Ancien serveur et anciennes lignes PostgreSQL après migration.
	insertLegacy(t, e, SFRSourceID, 2)
	syncTitles()
	if f.bodies[0]["filtres"] != nil || countSource(t, e, SFRSourceID) != 0 {
		t.Fatal("migration ou compatibilité avec l'API précédente")
	}
	check(strict, false)
	check(NewPlayable(2, "lang=fr", false), true)
	setSelection := func(n int, until int64) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.filtres = true
		f.titres[0].Selection = &sfrapi.Selection{}
		f.titres[1].Selection = &sfrapi.Selection{Releases: n, ExpirationCache: until}
	}
	until := time.Now().Add(time.Hour).Unix()
	setSelection(2, until)
	syncTitles()
	if f.count("/titres") != 4 {
		t.Fatal("la nouvelle capacité doit déclencher une synchronisation")
	}
	for _, body := range f.bodies[2:] {
		got, _ := json.Marshal(body["filtres"])
		if string(got) != `{"en_cache":true,"hauteur_min":1080,"langues":["fr","multi"]}` {
			t.Fatalf("filtres envoyés sur chaque page %s", got)
		}
	}
	check(strict, true)
	check(NewPlayable(2, "lang=multi,fr;cached=1;min=1080", false), true)
	check(NewPlayable(3, strict.raw, false), false)
	check(NewPlayable(2, "lang=fr;min=2160;cached=1", false), false)
	check(NewPlayable(3, "lang=fr", false), true)
	// Même révision des torrents, mais moins de preuves valides.
	setSelection(1, until)
	syncTitles()
	check(strict, false)
	setSelection(2, time.Now().Add(-time.Minute).Unix())
	syncTitles()
	check(strict, false)
	setSelection(2, until)
	syncTitles()
	check(strict, true)
	// Une réponse incomplète ne doit pas remplacer l'index précédent.
	setSelection(2, 0)
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); !errors.Is(err, sfrapi.ErrProtocole) {
		t.Fatalf("preuve absente, erreur %v", err)
	}
	check(strict, true)
	f.mu.Lock()
	f.filtres = false
	f.titres[1].Selection = nil
	f.mu.Unlock()
	syncTitles()
	check(strict, false)
	check(NewPlayable(2, "lang=fr", false), true)
}

func TestSFRAPITitleSelectionWithQualityProfile(t *testing.T) {
	e := newFreshEnv(t)
	st := e.s.st
	profiles, err := quality.New(e.ctx, st.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(profiles.Close)
	p := NewPlayable(2, "min=1080", false)
	t.Cleanup(OverridePlayable(p))
	f := newFakeSFR(t)
	f.filtres = true
	f.titres = []sfrapi.Titre{apiTitre(42, "movie", 2)}
	f.titres[0].Selection = &sfrapi.Selection{Releases: 2}
	cl, cfg := f.client(t), f.cfg()
	check := func(want bool) {
		t.Helper()
		clause, args := p.PlayableSQL(st.db, "t.key", false)
		if got := visibleBy(t, st, clause, args, core.MovieKey(42)); got != want {
			t.Fatalf("visible %t, attendu %t", got, want)
		}
	}
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	check(true)
	profile := quality.Profile{ID: "video", Name: "HEVC", Scope: "global", Rules: []core.ReleaseRule{{
		ID: "r", Name: "HEVC", Action: "require", Match: "any",
		Conditions: []core.ReleaseCondition{{Field: "video", Operator: "equals", Value: "hevc"}},
	}}}
	if err := profiles.Save(e.ctx, quality.Config{Mode: "profiles", Profiles: []quality.Profile{profile}}); err != nil {
		t.Fatal(err)
	}
	check(false) // La sélection existante ne prouve pas le codec.
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	if len(f.bodies) != 2 || f.bodies[0]["filtres"] == nil || f.bodies[1]["filtres"] != nil {
		t.Fatalf("requêtes sous profil %v", f.bodies)
	}
	check(false)
}

func TestSFRAPITitleLanguageUnion(t *testing.T) {
	e := newFreshEnv(t)
	p := NewPlayable(2, "lang=fr,multi", false)
	t.Cleanup(OverridePlayable(p))
	f := newFakeSFR(t)
	f.titres = []sfrapi.Titre{apiTitre(42, "movie", 2), apiTitre(43, "movie", 2)}
	for i := range f.titres {
		f.titres[i].Langues = sfrapi.Langues{FR: 1, Multi: 1}
	}
	cl, cfg := f.client(t), f.cfg()
	check := func(distinct bool) {
		t.Helper()
		if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
			t.Fatal(err)
		}
		clause, args := p.PlayableSQL(e.s.st.db, "t.key", false)
		if visibleBy(t, e.s.st, clause, args, core.MovieKey(42)) != distinct ||
			visibleBy(t, e.s.st, clause, args, core.MovieKey(43)) {
			t.Fatal("les compteurs FR et MULTi peuvent se recouper")
		}
	}
	check(false)
	f.mu.Lock()
	f.filtres = true
	f.titres[0].Selection = &sfrapi.Selection{Releases: 2}
	f.titres[1].Selection = &sfrapi.Selection{Releases: 1}
	f.mu.Unlock()
	check(true)
	got, _ := json.Marshal(f.bodies[1]["filtres"])
	if string(got) != `{"langues":["fr","multi"]}` {
		t.Fatalf("langues demandées %s", got)
	}
}

func TestSFRAPITitleFilterChange(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.filtres = true
	f.titres = []sfrapi.Titre{apiTitre(42, "movie", 2)}
	f.titres[0].Selection = &sfrapi.Selection{Releases: 1}
	cl, cfg := f.client(t), f.cfg()
	for i, filter := range []string{"min=720", "min=720", "min=720;max=1080;codec=hevc,h264"} {
		restore := OverridePlayable(NewPlayable(1, filter, false))
		err := e.s.sfrAPISync(e.ctx, cl, cfg)
		restore()
		if err != nil || f.count("/titres") != []int{1, 1, 2}[i] {
			t.Fatalf("passe %d, appels %d, erreur %v", i, f.count("/titres"), err)
		}
	}
	got, _ := json.Marshal(f.bodies[1]["filtres"])
	if string(got) != `{"codecs_video":["h264","hevc"],"hauteur_max":1080,"hauteur_min":720}` {
		t.Fatalf("filtres %s", got)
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

// Révocation : le périmètre réduit vide les résumés même si /titres échoue ;
// sans réduction, un échec conserve l'ancienne part.
func TestSFRAPISyncRevocationClearsShareDespiteFailure(t *testing.T) {
	cas := []struct {
		nom    string
		retire func(f *fakeSFR, cfg *SFRSettings)
	}{
		{"catégorie privée retirée côté StreamFusion", func(f *fakeSFR, _ *SFRSettings) { f.cats = []string{"public"} }},
		{"option privés retirée côté Remix", func(_ *fakeSFR, cfg *SFRSettings) { cfg.Private = false }},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			e := newFreshEnv(t)
			f := newFakeSFR(t)
			f.cats = []string{"public", "prive"}
			f.titres = []sfrapi.Titre{apiTitre(1, "movie", 2)}
			cfg := f.cfg()
			cfg.Private = true
			cl := f.client(t)
			if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
				t.Fatal(err)
			}
			if n, _, _ := e.s.st.CountSourceTitles(e.ctx, SFRAPISourceID); n != 1 {
				t.Fatalf("part initiale : %d", n)
			}
			f.mu.Lock()
			f.revision = "r2"
			c.retire(f, &cfg)
			f.titresFail = f.calls["/titres"] + 1
			f.mu.Unlock()
			if err := e.s.sfrAPISync(e.ctx, cl, cfg); err == nil {
				t.Fatal("échec de /titres attendu")
			}
			if n, _, _ := e.s.st.CountSourceTitles(e.ctx, SFRAPISourceID); n != 0 {
				t.Fatalf("part non vidée malgré la réduction du périmètre : %d", n)
			}
		})
	}
	// Sans réduction de périmètre, l'échec conserve l'ancienne part.
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.cats = []string{"public", "prive"}
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 2)}
	cfg := f.cfg()
	cfg.Private = true
	cl := f.client(t)
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.revision = "r2"
	f.titresFail = f.calls["/titres"] + 1
	f.mu.Unlock()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err == nil {
		t.Fatal("échec de /titres attendu")
	}
	if n, _, _ := e.s.st.CountSourceTitles(e.ctx, SFRAPISourceID); n != 1 {
		t.Fatalf("ancienne part perdue sans réduction de périmètre : %d", n)
	}
}

func TestSFRAPIPerimeterShrinks(t *testing.T) {
	for sig, want := range map[string]bool{
		"":                 false,
		"r1|true|false|ab": true,
		"r1|false|true|ab": true,
		"r1|false|false|a": false,
	} {
		if got := sfrAPIPerimeterShrinks(sig, sfrapi.Perimetre{}); got != want {
			t.Errorf("%q : %v", sig, got)
		}
	}
	if sfrAPIPerimeterShrinks("r1|true|true|ab", sfrapi.Perimetre{Prives: true, Inconnus: true}) {
		t.Error("périmètre identique : pas de réduction")
	}
}

func TestActiveSourceIDsSFRMode(t *testing.T) {
	mk := func(sfr SFRSettings) []string {
		s := New(Deps{Config: func() config.Config { return config.Config{} }, Settings: Settings{SFR: sfr}})
		return s.activeSourceIDs()
	}
	api := mk(SFRSettings{Enabled: true, API: true, URL: "http://hote.test/api/torrents/v1", Key: testSFRKey})
	if slices.Contains(api, SFRSourceID) {
		t.Fatalf("sfr-db active en mode API : %v", api)
	}
	if pg := mk(SFRSettings{Enabled: true, URL: "postgres://u:p@hote.test/db"}); !slices.Contains(pg, SFRSourceID) {
		t.Fatalf("sfr-db absente en mode PostgreSQL : %v", pg)
	}
}

func insertLegacy(t *testing.T, e *freshEnv, source string, n int) {
	t.Helper()
	tx, err := e.s.st.db.BeginTx(e.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		if _, err := tx.ExecContext(e.ctx, `INSERT INTO pse_releases(id,title_key,media_type,source_id,source_name,name,first_seen,last_seen) VALUES(?,?,'movie',?,'Source','Release',1,1)`,
			fmt.Sprintf("%s-%d", source, i), i+1, source); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func countSource(t *testing.T, e *freshEnv, source string) int {
	t.Helper()
	var n int
	if err := e.s.st.db.QueryRowContext(e.ctx, `SELECT COUNT(*) FROM pse_releases WHERE source_id=?`, source).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSFRPurgeLegacyByBatches(t *testing.T) {
	e := newFreshEnv(t)
	insertLegacy(t, e, SFRSourceID, 5200) // plus d'un lot de 5000
	insertLegacy(t, e, "autre", 3)
	if err := e.s.sfrPurgeLegacy(e.ctx); err != nil {
		t.Fatal(err)
	}
	if n := countSource(t, e, SFRSourceID); n != 0 {
		t.Fatalf("%d lignes sfr-db restantes", n)
	}
	if n := countSource(t, e, "autre"); n != 3 {
		t.Fatalf("autre source touchée : %d", n)
	}
}

func TestSFRAPISyncPurgesLegacyAfterSuccess(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 1)}
	insertLegacy(t, e, SFRSourceID, 10)
	insertLegacy(t, e, "autre", 2)
	// Un échec ne purge rien.
	f.titresFail = 1
	if err := e.s.sfrAPISync(e.ctx, f.client(t), f.cfg()); err == nil {
		t.Fatal("échec attendu")
	}
	if n := countSource(t, e, SFRSourceID); n != 10 {
		t.Fatalf("purge malgré l'échec : %d", n)
	}
	if err := e.s.sfrAPISync(e.ctx, f.client(t), f.cfg()); err != nil {
		t.Fatal(err)
	}
	if n := countSource(t, e, SFRSourceID); n != 0 {
		t.Fatalf("%d lignes sfr-db après synchro réussie", n)
	}
	if n := countSource(t, e, "autre"); n != 2 {
		t.Fatalf("autre source touchée : %d", n)
	}
}

// searchServer répond à /recherche via h et compte les requêtes (corps ignoré).
func searchServer(t *testing.T, h func(n int, query string, w http.ResponseWriter)) (SFRSettings, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		queries = append(queries, r.URL.RawQuery)
		h(len(queries), r.URL.RawQuery, w)
	}))
	t.Cleanup(srv.Close)
	return SFRSettings{Enabled: true, API: true, URL: srv.URL + "/api/torrents/v1", Key: testSFRKey}, &queries
}

func TestSearchSFRAPIForbiddenPrivateFallsBackToPublic(t *testing.T) {
	cfg, queries := searchServer(t, func(_ int, q string, w http.ResponseWriter) {
		if strings.Contains(q, "prives=true") {
			http.Error(w, `{"detail":{"code":"refus"}}`, http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"elements": []sfrapi.Release{apiRelease(1, "Film.2020.MULTi.1080p")}, "suivant": nil})
	})
	cfg.Private = true
	req := core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}}
	got, err := searchSFRAPI(context.Background(), cfg, req)
	if err != nil || len(got) != 1 {
		t.Fatalf("%d résultats, erreur %v", len(got), err)
	}
	qs := *queries
	if len(qs) != 2 || !strings.Contains(qs[0], "prives=true") || strings.Contains(qs[1], "prives=true") {
		t.Fatalf("requêtes : %q", qs)
	}
}

func TestSearchSFRAPIForbiddenPublicIsError(t *testing.T) {
	cfg, _ := searchServer(t, func(_ int, _ string, w http.ResponseWriter) {
		http.Error(w, `{"detail":{"code":"refus"}}`, http.StatusForbidden)
	})
	cfg.Private = true
	got, err := searchSFRAPI(context.Background(), cfg, core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}})
	if err == nil || !errors.Is(err, core.ErrUnauthorized) || len(got) != 0 {
		t.Fatalf("%d résultats, erreur %v", len(got), err)
	}
}

func TestSearchSFRAPITruncationIsReported(t *testing.T) {
	cfg, queries := searchServer(t, func(n int, _ string, w http.ResponseWriter) {
		_ = json.NewEncoder(w).Encode(map[string]any{"elements": []sfrapi.Release{apiRelease(n, fmt.Sprintf("Film.2020.MULTi.1080p.v%d", n))}, "suivant": strconv.Itoa(n)})
	})
	got, err := searchSFRAPI(context.Background(), cfg, core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}})
	if err == nil || !errors.Is(err, core.ErrSourceUnavailable) {
		t.Fatalf("erreur attendue pour des résultats tronqués : %v", err)
	}
	if len(*queries) != sfrAPIMaxPages || len(got) != sfrAPIMaxPages {
		t.Fatalf("%d requêtes, %d résultats lus", len(*queries), len(got))
	}
}

// Révocation partielle : « inconnu » retiré, privés toujours autorisés ; le
// second /etat (avec périmètre) échoue, mais les résumés sont déjà vidés.
func TestSFRAPISyncPartialRevocationClearsBeforeSecondEtat(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.cats = []string{"public", "prive", "inconnu"}
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 2)}
	cfg := f.cfg()
	cfg.Private, cfg.Unknown = true, true
	cl := f.client(t)
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := e.s.st.CountSourceTitles(e.ctx, SFRAPISourceID); n != 1 {
		t.Fatalf("part initiale : %d", n)
	}
	f.mu.Lock()
	f.cats, f.revision, f.etatPerFail = []string{"public", "prive"}, "r2", true
	f.mu.Unlock()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err == nil {
		t.Fatal("503 du second /etat attendu")
	}
	if n, _, _ := e.s.st.CountSourceTitles(e.ctx, SFRAPISourceID); n != 0 {
		t.Fatalf("résumés non vidés : %d", n)
	}
	if sig, _ := e.s.st.sfrGet(e.ctx, sfrAPISigKey); sig != "" {
		t.Fatalf("signature non effacée : %q", sig)
	}
}

// Signature inchangée : la purge de l'ancien import reprend quand même, et son
// échec remonte.
func TestSFRAPISyncUnchangedSignatureResumesPurge(t *testing.T) {
	e := newFreshEnv(t)
	f := newFakeSFR(t)
	f.titres = []sfrapi.Titre{apiTitre(1, "movie", 1)}
	cl, cfg := f.client(t), f.cfg()
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	calls := f.count("/titres")
	insertLegacy(t, e, SFRSourceID, 10)
	insertLegacy(t, e, "autre", 2)
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err != nil {
		t.Fatal(err)
	}
	if f.count("/titres") != calls {
		t.Fatal("la branche « rien à relire » n'a pas été empruntée")
	}
	if n := countSource(t, e, SFRSourceID); n != 0 {
		t.Fatalf("%d lignes sfr-db non purgées", n)
	}
	if n := countSource(t, e, "autre"); n != 2 {
		t.Fatalf("autre source touchée : %d", n)
	}
	// Purge impossible : l'erreur remonte au lieu d'être ignorée.
	if _, err := e.s.st.db.ExecContext(e.ctx, `ALTER TABLE pse_releases RENAME TO pse_releases_off`); err != nil {
		t.Fatal(err)
	}
	if err := e.s.sfrAPISync(e.ctx, cl, cfg); err == nil {
		t.Fatal("échec de purge attendu")
	}
}

// Repli en public au milieu de la pagination : on repart de la première page,
// sans curseur ni prives=true, et rien de la page privée n'est conservé.
func TestSearchSFRAPIFallbackMidPaginationRestartsPublic(t *testing.T) {
	type req struct{ query, apres string }
	var mu sync.Mutex
	var reqs []req
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		apres, _ := body["apres"].(string)
		mu.Lock()
		reqs = append(reqs, req{r.URL.RawQuery, apres})
		mu.Unlock()
		if strings.Contains(r.URL.RawQuery, "prives=true") {
			if apres != "" {
				http.Error(w, `{"detail":{"code":"refus"}}`, http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"elements": []sfrapi.Release{apiRelease(1, "Film.2020.PRIVE.1080p")}, "suivant": "1"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"elements": []sfrapi.Release{apiRelease(2, "Film.2020.PUBLIC.1080p")}, "suivant": nil})
	}))
	t.Cleanup(srv.Close)
	cfg := SFRSettings{Enabled: true, API: true, URL: srv.URL + "/api/torrents/v1", Key: testSFRKey, Private: true}
	got, err := searchSFRAPI(context.Background(), cfg, core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42}})
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 3 || !strings.Contains(reqs[0].query, "prives=true") || !strings.Contains(reqs[1].query, "prives=true") || reqs[1].apres != "1" ||
		strings.Contains(reqs[2].query, "prives=true") || reqs[2].apres != "" {
		t.Fatalf("requêtes : %+v", reqs)
	}
	if len(got) != 1 || strings.Contains(got[0].Name, "PRIVE") {
		t.Fatalf("résultats : %+v", got)
	}
}
