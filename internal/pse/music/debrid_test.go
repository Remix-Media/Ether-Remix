package music

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

type fakeFinder struct {
	hits    []TorrentHit
	queries atomic.Int32
}

func (f *fakeFinder) FindAlbum(_ context.Context, q string) ([]TorrentHit, error) {
	f.queries.Add(1)
	return f.hits, nil
}

func (f *fakeFinder) Magnet(_ context.Context, h TorrentHit) (TorrentHit, error) {
	h.Magnet = "magnet:?xt=urn:btih:" + strings.Repeat("c", 40)
	return h, nil
}

type fakeAccount struct {
	cached map[string][]DebridFile // magnet → fichiers
	opened []string
}

func (a *fakeAccount) OpenCached(_ context.Context, h TorrentHit) ([]DebridFile, error) {
	a.opened = append(a.opened, h.Title)
	if fs, ok := a.cached[h.Magnet]; ok {
		return fs, nil
	}
	return nil, ErrNotCached
}

func (a *fakeAccount) Unlock(_ context.Context, file DebridFile) (Stream, error) {
	return Stream{URL: "https://cdn.example/" + file.Link}, nil
}

func track(id int64, n int, title string) Track {
	return Track{ID: id, Number: n, Title: title, Artist: Artist{Name: "Stromae"}, Album: Album{ID: 9, Title: "Racine carrée (Deluxe Edition)"}}
}

func TestDebridResolverPlaysCachedAlbum(t *testing.T) {
	album := []DebridFile{
		{Path: "Stromae - Racine Carree [FLAC]/cover.jpg", Link: "jpg"},
		{Path: "Stromae - Racine Carree [FLAC]/01 - Ta fête.flac", Link: "a1"},
		{Path: "Stromae - Racine Carree [FLAC]/02 - Papaoutai.flac", Link: "a2"},
		{Path: "Stromae - Racine Carree [FLAC]/03 - Bâtard.flac", Link: "a3"},
	}
	f := &fakeFinder{hits: []TorrentHit{
		{Title: "Daft Punk - Discovery", Magnet: "m0", Seeders: 500},
		{Title: "Stromae - Racine Carree (2013) MP3 320", Magnet: "m1", Seeders: 40},
		{Title: "Stromae - Racine Carrée [FLAC]", Magnet: "m2", Seeders: 10},
		{Title: "Stromae - Discographie", Magnet: "m3", Seeders: 90},
		{Title: "Stromae - Racine Carree [FLAC]", Magnet: "m2", Seeders: 10}, // doublon
	}}
	acc := &fakeAccount{cached: map[string][]DebridFile{"m2": album}}
	r := &DebridResolver{Finder: f, Account: acc}

	s, err := r.Resolve(context.Background(), track(1, 2, "Papaoutai"))
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "https://cdn.example/a2" || s.Mime != "audio/flac" || s.Quality != "LOSSLESS" {
		t.Fatalf("flux %+v", s)
	}
	// Le FLAC passe avant le MP3, l'album hors sujet n'est jamais ouvert.
	if len(acc.opened) != 1 || acc.opened[0] != "Stromae - Racine Carrée [FLAC]" {
		t.Fatalf("ouverts : %v", acc.opened)
	}
	// Le titre suivant du même album ne relance ni recherche ni vérification.
	s, err = r.Resolve(context.Background(), track(2, 3, "Bâtard"))
	if err != nil || s.URL != "https://cdn.example/a3" {
		t.Fatalf("titre 3 : %+v %v", s, err)
	}
	if f.queries.Load() != 1 || len(acc.opened) != 1 {
		t.Fatalf("recherches %d, ouvertures %d", f.queries.Load(), len(acc.opened))
	}
}

func TestDebridResolverMissIsRemembered(t *testing.T) {
	f := &fakeFinder{hits: []TorrentHit{{Title: "Stromae Racine Carree", Magnet: "m9"}}}
	acc := &fakeAccount{}
	r := &DebridResolver{Finder: f, Account: acc}
	if _, err := r.Resolve(context.Background(), track(1, 1, "Ta fête")); err == nil {
		t.Fatal("un album hors cache ne doit pas se lire")
	}
	if _, err := r.Resolve(context.Background(), track(2, 2, "Papaoutai")); err == nil {
		t.Fatal("toujours hors cache")
	}
	if f.queries.Load() != 1 {
		t.Fatalf("l'absence doit être gardée : %d recherches", f.queries.Load())
	}
}

func TestDebridResolverCompletesDownloadOnlyHits(t *testing.T) {
	magnet := "magnet:?xt=urn:btih:" + strings.Repeat("c", 40)
	f := &fakeFinder{hits: []TorrentHit{{Title: "Stromae - Racine Carree", Download: "https://ix/dl/1"}}}
	acc := &fakeAccount{cached: map[string][]DebridFile{magnet: {{Path: "1-01 Ta fete.mp3", Link: "x"}}}}
	r := &DebridResolver{Finder: f, Account: acc}
	s, err := r.Resolve(context.Background(), track(1, 1, "Ta fête"))
	if err != nil || s.Mime != "audio/mpeg" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestPickDebridFileByNumberAndDisc(t *testing.T) {
	files := []DebridFile{
		{Path: "CD1/01 Intro.flac", Link: "d1"},
		{Path: "CD2/01 Intro (Reprise).flac", Link: "d2"},
		{Path: "CD1/02 Intro du soir.flac", Link: "d3"},
	}
	f, ok := pickDebridFile(files, Track{Title: "Intro", Number: 1, Volume: 1})
	if !ok || f.Link != "d1" {
		t.Fatalf("disque 1 : %+v", f)
	}
	f, ok = pickDebridFile(files, Track{Title: "Intro (Reprise)", Number: 1, Volume: 2})
	if !ok || f.Link != "d2" {
		t.Fatalf("disque 2 : %+v", f)
	}
	if _, ok := pickDebridFile(files, Track{Title: "Absent", Number: 9}); ok {
		t.Fatal("aucun fichier ne correspond")
	}
}

type staticResolver struct {
	s   Stream
	err error
}

func (r staticResolver) Resolve(context.Context, Track) (Stream, error) { return r.s, r.err }

func TestResolversFallBack(t *testing.T) {
	rs := Resolvers{staticResolver{err: ErrNotFound}, staticResolver{s: Stream{URL: "https://b"}}}
	s, err := rs.Resolve(context.Background(), Track{})
	if err != nil || s.URL != "https://b" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestSettingsAllDebridAlone(t *testing.T) {
	s := Settings{Debrid: true}
	if !s.Enabled() || s.Mode() != "alldebrid" {
		t.Fatalf("%+v %s", s, s.Mode())
	}
	if _, ok := s.NewSource(DebridSources{{Kind: "alldebrid", Name: "AllDebrid", Resolver: staticResolver{}}}).(*DeezerSource); !ok {
		t.Fatal("catalogue Deezer attendu")
	}
	if (Settings{EclipseURLs: "https://e/manifest.json", Debrid: true}).Mode() != "eclipse+alldebrid" {
		t.Fatal("mode combiné")
	}
}

func TestIndexerFinderProwlarrAndTorznab(t *testing.T) {
	hash := strings.Repeat("a", 40)
	var searches, grabs atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/1/api", "/direct/api":
			searches.Add(1)
			if q.Get("t") != "search" || q.Get("q") != "stromae" || q.Get("cat") != "3000" || q.Get("apikey") != "tk" {
				t.Errorf("requête Torznab incorrecte")
			}
			if r.URL.Path == "/1/api" {
				_, _ = w.Write([]byte(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
					<item><title>Stromae - Racine Carree</title><torznab:attr name="infohash" value="` + hash + `"/><torznab:attr name="seeders" value="12"/></item>
					<item><title>Sans empreinte</title><enclosure url="http://` + r.Host + `/1/download" type="application/x-bittorrent"/></item>
				</channel></rss>`))
				return
			}
			_, _ = w.Write([]byte(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
				<item><title>Stromae - Multitude FLAC</title><link>https://ix/t.torrent</link>
				<torznab:attr name="seeders" value="7"/><torznab:attr name="magneturl" value="magnet:?xt=urn:btih:` + strings.Repeat("b", 40) + `"/></item>
			</channel></rss>`))
		case "/1/download":
			grabs.Add(1)
			w.Header().Set("Location", "magnet:?xt=urn:btih:"+hash)
			w.WriteHeader(http.StatusFound)
		default:
			t.Errorf("requête hors sélection vers %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := config.Config{Prowlarr: config.Prowlarr{URL: srv.URL, APIKey: "pk", Tags: []int{1}}, Indexers: []config.Indexer{
		{Enabled: true, ID: "prowlarr-1", Name: "Prowlarr", URL: srv.URL + "/1/api", Protocol: "torrent", APIKey: "tk", Priority: 1},
		{Enabled: true, ID: "direct", Name: "Direct", URL: srv.URL + "/direct/", Protocol: "torrent", APIKey: "tk", Priority: 2},
		{Enabled: false, ID: "prowlarr-2", URL: srv.URL + "/2/api", Protocol: "torrent"},
		{Enabled: true, ID: "prowlarr-3", URL: srv.URL + "/3/api", Protocol: "torrent", ProwlarrTagStopped: true},
		{Enabled: true, ID: "prowlarr-4", URL: srv.URL + "/4/api", Protocol: "usenet"},
		{Enabled: true, ID: "addon", URL: srv.URL + "/5/api", Protocol: "torrent", Kind: config.IndexerKindStremio},
	}}
	m := newznab.NewManager(nil, nil, newznab.Options{})
	defer m.Close()
	m.ApplyConfig(cfg)
	f := &IndexerFinder{Indexers: m}
	hits, err := f.FindAlbum(t.Context(), "stromae")
	if err != nil || len(hits) != 3 || searches.Load() != 2 {
		t.Fatalf("résultats %d, recherches %d, erreur %v", len(hits), searches.Load(), err)
	}
	if hits[0].Source != "Prowlarr" || hits[0].InfoHash != hash || !strings.HasPrefix(hits[0].Magnet, "magnet:?xt=urn:btih:"+hash) || hits[0].Seeders != 12 {
		t.Fatalf("résultat : %+v", hits[0])
	}
	if hits[1].Magnet != "" || hits[1].Download != srv.URL+"/1/download" {
		t.Fatalf("sans empreinte : %+v", hits[1])
	}
	if hits[2].Source != "Direct" || hits[2].InfoHash != strings.Repeat("b", 40) || hits[2].Seeders != 7 {
		t.Fatalf("torznab : %+v", hits[2])
	}
	denied := core.WithQuotaBudget(t.Context(), func(_ context.Context, resource, id string, n int64) error {
		if resource != "grab" || id != "prowlarr-1" || n != 1 {
			t.Errorf("réservation inattendue %s %s %d", resource, id, n)
		}
		return core.ErrBudgetExhausted
	})
	if _, err := f.Magnet(denied, hits[1]); !errors.Is(err, core.ErrBudgetExhausted) || grabs.Load() != 0 {
		t.Fatalf("grab hors budget : %d, erreur %v", grabs.Load(), err)
	}
	hit, err := f.Magnet(t.Context(), hits[1])
	if err != nil || hit.InfoHash != hash || hit.Source != "Prowlarr" || grabs.Load() != 1 {
		t.Fatalf("grab autorisé : %d, erreur %v", grabs.Load(), err)
	}
	cfg.Prowlarr.Disabled = true
	m.ApplyConfig(cfg)
	if _, err := f.Magnet(t.Context(), hits[1]); err == nil || grabs.Load() != 1 {
		t.Fatalf("source désactivée après recherche : %d, erreur %v", grabs.Load(), err)
	}
	cfg.Indexers[1].Enabled = false
	m.ApplyConfig(cfg)
	if _, err := f.FindAlbum(t.Context(), "test"); err == nil || searches.Load() != 2 || m.HasMusicIndexer() {
		t.Fatalf("recherche sur sources désactivées : %d, erreur %v", searches.Load(), err)
	}
}

func TestMusicIndexerQuotaAndCooldown(t *testing.T) {
	var calls, budgets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "3600")
		http.Error(w, "quota", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	m := newznab.NewManager(nil, []config.Indexer{{ID: "prowlarr-1", Name: "Local", Enabled: true, Protocol: "torrent", URL: srv.URL + "/1/api", ProwlarrImport: &config.IndexerImport{QueryLimit: 100, WindowHours: 24}}}, newznab.Options{ProwlarrURL: srv.URL})
	defer m.Close()
	f := &IndexerFinder{Indexers: m}
	denied := core.WithQuotaBudget(t.Context(), func(_ context.Context, resource, id string, n int64) error {
		budgets.Add(1)
		return core.ErrBudgetExhausted
	})
	if _, err := f.FindAlbum(denied, "test"); !errors.Is(err, core.ErrBudgetExhausted) || budgets.Load() != 1 || calls.Load() != 0 {
		t.Fatalf("budget refusé : réservations %d, appels %d, erreur %v", budgets.Load(), calls.Load(), err)
	}
	for _, query := range []string{"test", "autre album"} {
		if _, err := f.FindAlbum(t.Context(), query); err == nil || calls.Load() != 1 {
			t.Fatalf("après 429 : appels %d, erreur %v", calls.Load(), err)
		}
	}
}

func TestProtectedMusicWork(t *testing.T) {
	for _, key := range []string{"PSE_INDEXER_PASSIVE", "PSE_INDEXER_STAGED"} {
		t.Run(key, func(t *testing.T) {
			defer pseenv.Replace(map[string]string{key: "on"})()
			ctx := core.WithUnattendedSearch(t.Context())
			f := &fakeFinder{}
			resolver := &DebridResolver{Finder: f, Account: &fakeAccount{}}
			if _, err := resolver.Resolve(ctx, Track{}); !errors.Is(err, core.ErrForegroundOnly) || f.queries.Load() != 0 {
				t.Fatalf("recherche automatique : appels %d, erreur %v", f.queries.Load(), err)
			}
			if _, err := (&IndexerFinder{}).FindAlbum(ctx, "test"); !errors.Is(err, core.ErrForegroundOnly) {
				t.Fatalf("recherche directe de fond : %v", err)
			}
		})
	}
}

// slowFinder ne répond qu'une fois libéré.
type slowFinder struct {
	fakeFinder
	release chan struct{}
}

func (f *slowFinder) FindAlbum(ctx context.Context, q string) ([]TorrentHit, error) {
	select {
	case <-f.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return f.fakeFinder.FindAlbum(ctx, q)
}

func TestDebridResolverLookupOutlivesClient(t *testing.T) {
	f := &slowFinder{fakeFinder: fakeFinder{hits: []TorrentHit{{Title: "Stromae - Racine Carree [FLAC]", Magnet: "m2"}}}, release: make(chan struct{})}
	acc := &fakeAccount{cached: map[string][]DebridFile{"m2": {{Path: "a/01 - Ta fête.flac", Link: "a1"}}}}
	r := &DebridResolver{Finder: f, Account: acc}

	// Le client abandonne avant la fin de la recherche…
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Resolve(ctx, track(1, 1, "Ta fête")); err == nil {
		t.Fatal("la requête abandonnée doit échouer")
	}
	// … la recherche continue, et la tentative suivante en profite.
	close(f.release)
	s, err := r.Resolve(context.Background(), track(1, 1, "Ta fête"))
	if err != nil || s.URL != "https://cdn.example/a1" {
		t.Fatalf("seconde tentative : %+v %v", s, err)
	}
	if f.queries.Load() != 1 {
		t.Fatalf("une seule recherche attendue : %d", f.queries.Load())
	}
}

func TestDebridSourcesActivationAndFallback(t *testing.T) {
	sources := DebridSources{
		{Kind: "torbox", Name: "TorBox", Resolver: staticResolver{err: ErrNotCached}},
		{Kind: "realdebrid", Name: "Real-Debrid", Resolver: staticResolver{s: Stream{URL: "https://rd.example/track"}}},
		{Kind: "alldebrid", Name: "AllDebrid", Resolver: staticResolver{s: Stream{URL: "https://ad.example/track"}}},
	}
	for _, cfg := range []Settings{{TorBox: true}, {RealDebrid: true}, {TorBox: true, RealDebrid: true}} {
		if !cfg.Enabled() {
			t.Fatal("source not enabled")
		}
		src := cfg.NewSource(sources).(*DeezerSource)
		rs := src.Streams.(Resolvers)
		want := 1
		if cfg.TorBox && cfg.RealDebrid {
			want = 2
		}
		if len(rs) != want {
			t.Fatalf("disabled account included: %d", len(rs))
		}
		st, err := rs.Resolve(t.Context(), Track{})
		if cfg.RealDebrid && (err != nil || st.URL != "https://rd.example/track") {
			t.Fatalf("fallback failed: %+v %v", st, err)
		}
	}
}

type expiringMusicAccount struct {
	calls int
	now   time.Time
}

func (a *expiringMusicAccount) OpenCached(context.Context, TorrentHit) ([]DebridFile, error) {
	return []DebridFile{{Path: "01 Ta fête.flac", TorrentID: "7", FileID: "0"}}, nil
}
func (a *expiringMusicAccount) Unlock(context.Context, DebridFile) (Stream, error) {
	a.calls++
	return Stream{URL: "https://audio.example/" + strconv.Itoa(a.calls), ExpiresAt: a.now.Add(20 * time.Second).Unix()}, nil
}
func TestDebridRenewsExpiredAndRefusedLinks(t *testing.T) {
	now := time.Now()
	acc := &expiringMusicAccount{now: now}
	r := &DebridResolver{Account: acc, Finder: &fakeFinder{hits: []TorrentHit{{Title: "Stromae Racine Carree FLAC", Magnet: "cached"}}}, Now: func() time.Time { return now }}
	tr := track(1, 1, "Ta fête")
	first, err := r.Resolve(t.Context(), tr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Resolve(t.Context(), tr); err != nil || acc.calls != 1 {
		t.Fatal("valid link not cached")
	}
	if _, err := r.Resolve(WithSkippedStreams(t.Context(), first.URL), tr); err == nil {
		t.Fatal("refused source did not yield to fallback")
	}
	second, err := r.Resolve(t.Context(), tr)
	if err != nil || second.URL == first.URL {
		t.Fatalf("refused link not refreshed for next playback: %+v %v", second, err)
	}
	now = now.Add(21 * time.Second)
	acc.now = now
	third, err := r.Resolve(t.Context(), tr)
	if err != nil || third.URL == second.URL || acc.calls != 3 {
		t.Fatalf("expired link reused: %+v %v", third, err)
	}
}

type fixedDebridAccount struct{ url string }

func (a fixedDebridAccount) OpenCached(context.Context, TorrentHit) ([]DebridFile, error) {
	return []DebridFile{{Path: "01 Song.flac", Link: "cached"}}, nil
}
func (a fixedDebridAccount) Unlock(context.Context, DebridFile) (Stream, error) {
	return Stream{URL: a.url}, nil
}

type debridRelaySource struct {
	Source
	rs Resolvers
}

func (s debridRelaySource) Stream(ctx context.Context, _ int64, _ string) (Stream, error) {
	return s.rs.Resolve(ctx, Track{ID: 1, Number: 1, Title: "Song", Artist: Artist{Name: "Artist"}, Album: Album{ID: 1, Title: "Album"}})
}
func TestDebridRelayRefusalFallsBack(t *testing.T) {
	refused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer refused.Close()
	audio := []byte("fLaC-test-audio")
	ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/flac")
		_, _ = w.Write(audio)
	}))
	defer ready.Close()
	finder := &fakeFinder{hits: []TorrentHit{{Source: "Music indexer", Title: "Artist Album FLAC", Magnet: "cached"}}}
	source := debridRelaySource{rs: Resolvers{
		&DebridResolver{Provider: "Real-Debrid", Finder: finder, Account: fixedDebridAccount{refused.URL}},
		&DebridResolver{Provider: "TorBox", Finder: finder, Account: fixedDebridAccount{ready.URL}},
	}}
	rec := httptest.NewRecorder()
	library := newHarness(t, "").srv.o.Library
	server := NewServer(Options{Source: source, Library: library})
	request := httptest.NewRequest("GET", "/rest/stream?c=player", nil)
	request.Form = request.URL.Query()
	ctx := withMusicRequest(request, 7, "subsonic")
	request = request.WithContext(ctx)
	if err := server.relayAudio(rec, request, 1); err != nil {
		t.Fatal(err)
	}
	if rec.Body.String() != string(audio) || rec.Header().Get("X-Accent-Audio-Source") != "TorBox" {
		t.Fatalf("fallback stream: %s %v", rec.Body.String(), rec.Header())
	}
	identity, _ := ctx.Value(musicDeliveryContextKey{}).(string)
	if got := library.delivery(identity, 1); got.Source != "Music indexer" || got.Debrid != "TorBox" {
		t.Fatalf("wrong successful source: %+v", got)
	}
	var count int
	if err := library.db.QueryRow("SELECT COUNT(*) FROM pse_music_plays").Scan(&count); err != nil || count != 0 {
		t.Fatalf("stream created listening history: %d %v", count, err)
	}
}

func TestMusicProwlarrRollingLimits(t *testing.T) {
	var queries, grabs atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/5/api":
			queries.Add(1)
			_, _ = w.Write([]byte(`<rss><channel>
				<item><title>Album</title><link>http://` + r.Host + `/first</link></item>
				<item><title>Album</title><link>http://` + r.Host + `/second</link></item>
			</channel></rss>`))
		case "/first", "/second":
			grabs.Add(1)
			w.Header().Set("Location", "magnet:?xt=urn:btih:"+strings.Repeat("a", 40))
			w.WriteHeader(http.StatusFound)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := []config.Indexer{
		{Enabled: true, ID: "prowlarr-5", Name: "import", Priority: 1, Protocol: "torrent", URL: srv.URL + "/5/api", UnlimitedDailyLimit: true,
			ProwlarrImport: &config.IndexerImport{QueryLimit: 2, GrabLimit: 1, WindowHours: 1}},
		{Enabled: true, ID: "alias", Name: "alias", Priority: 2, Protocol: "torrent", URL: srv.URL + "/5", UnlimitedDailyLimit: true},
	}
	m := newznab.NewManager(nil, cfg, newznab.Options{ProwlarrURL: srv.URL})
	defer m.Close()
	f := &IndexerFinder{Indexers: m}
	hits, err := f.FindAlbum(t.Context(), "album")
	if err != nil || len(hits) != 2 || queries.Load() != 1 {
		t.Fatalf("first query: hits=%d, queries=%d, error=%v", len(hits), queries.Load(), err)
	}
	if _, err := f.Magnet(t.Context(), hits[0]); err != nil || grabs.Load() != 1 {
		t.Fatalf("first grab: grabs=%d, error=%v", grabs.Load(), err)
	}
	if _, err := f.Magnet(t.Context(), hits[1]); !errors.Is(err, core.ErrBudgetExhausted) || grabs.Load() != 1 {
		t.Fatalf("second grab: grabs=%d, error=%v", grabs.Load(), err)
	}
	if _, err := f.FindAlbum(t.Context(), "second album"); err != nil || queries.Load() != 2 {
		t.Fatalf("second query: queries=%d, error=%v", queries.Load(), err)
	}
	if _, err := f.FindAlbum(t.Context(), "third album"); !errors.Is(err, core.ErrBudgetExhausted) || queries.Load() != 2 {
		t.Fatalf("third query: queries=%d, error=%v", queries.Load(), err)
	}
}
