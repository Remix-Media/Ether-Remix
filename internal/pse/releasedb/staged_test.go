package releasedb

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestStagedSources(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	for _, tc := range []struct {
		name                            string
		pre, feed, wantFeed, wantSearch int
	}{
		{"two PREs, local links only", 2, 0, 1, 0}, {"one of each", 1, 1, 1, 0}, {"feed only", 0, 2, 1, 0}, {"duplicate", 1, -1, 1, 1}, {"missing", 0, 0, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := store.OpenTest(t)
			cfg := config.Config{Indexers: []config.Indexer{{ID: "addon", Kind: "stremio", Enabled: true}, {ID: "prowlarr-1", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 200, WindowHours: 24}}, {ID: "nzb", Enabled: true}}}
			movie := core.Title{Key: core.MovieKey(123), Title: "Example Movie", Type: core.TypeMovie, Year: 2020, IDs: core.IDs{TMDB: 123}}
			feed, search := 0, 0
			rel := func(n string) core.Release {
				name := "Example.Movie.2020.FRENCH.1080p.WEB-DL-" + n
				return core.Release{Name: name, ID: n, IndexerID: "prowlarr-1", Indexer: "Prowlarr", Protocol: core.ProtocolTorrent, Info: releaseparse.Parse(name), NZBURL: "https://example.invalid/torrent", InfoHash: "1234567890123456789012345678901234567890", Size: 1 << 30}
			}
			s := New(Deps{DB: db, Config: func() config.Config { return cfg }, Settings: Settings{Enabled: true, Sources: []string{"prowlarr-1"}, Daily: 20, PreDB: PreDBSettings{Enabled: true, Public: true}},
				Feed: func(context.Context, core.SearchRequest) []core.Release {
					feed++
					if tc.feed < 0 {
						return []core.Release{rel("ONE")}
					}
					return []core.Release{rel("THREE"), rel("FOUR")}[:tc.feed]
				},
				Search: func(ctx context.Context, _ core.SearchRequest) ([]core.Release, error) {
					search++
					if !core.IndexerSkipped(ctx, "addon") || !core.IndexerSkipped(ctx, "nzb") || !pseenv.ProtectedWork(ctx) {
						t.Fatal("unprotected")
					}
					return nil, nil
				}})
			if !slices.Contains(s.activeSourceIDs(), "addon") {
				t.Fatal("enabled playback source lost")
			}
			if sources := s.sources(); len(sources) != 1 || sources[0].id != "prowlarr-1" {
				t.Fatal(sources)
			}
			for _, name := range []string{"ONE", "TWO"}[:tc.pre] {
				r := rel(name)
				if err := s.st.Save(t.Context(), []Release{FromCore(movie, 0, 0, PreDBSourceID, r, nil)}, time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.IndexTitle(t.Context(), movie, s.sources()); err != nil {
				t.Fatal(err)
			}
			if feed != tc.wantFeed || search != tc.wantSearch {
				t.Fatalf("RSS=%d Prowlarr=%d", feed, search)
			}
		})
	}
}

func TestStagedLocalOnlyAndUHD(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	movie := core.Title{Title: "Example Movie", Key: core.MovieKey(123), Type: core.TypeMovie, Year: 2020, IDs: core.IDs{TMDB: 123}}
	rel := func(group string) core.Release {
		name := "Example.Movie.2020.1080p.WEB-DL-" + group
		return core.Release{Name: name, ID: group, IndexerID: "feed", Protocol: core.ProtocolTorrent, Info: releaseparse.Parse(name), NZBURL: "https://example.invalid/" + group, InfoHash: "1234567890123456789012345678901234567890", Size: 1 << 30}
	}
	cfg := config.Config{Indexers: []config.Indexer{{ID: "feed", Enabled: true}}}
	var refs []core.Release
	searched := false
	s := New(Deps{DB: store.OpenTest(t), Config: func() config.Config { return cfg }, Settings: Settings{Enabled: true, Sources: []string{"prowlarr-1"}, Daily: 20, Types: []core.MediaType{core.TypeMovie}, PreDB: PreDBSettings{Enabled: true, Public: true}},
		Browse: func(context.Context, core.BrowseQuery) (core.Page, error) {
			return core.Page{Items: []core.Title{movie}}, nil
		},
		Feed: func(context.Context, core.SearchRequest) []core.Release {
			return []core.Release{rel("ONE"), rel("TWO")}
		},
		Remember: func(_ context.Context, k core.RatingKey, rs []core.Release) {
			if k != movie.Key {
				t.Error(k)
			}
			refs = append(refs, rs...)
		},
		Search: func(context.Context, core.SearchRequest) ([]core.Release, error) { searched = true; return nil, nil }})
	if _, err := s.RequestContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Step(t.Context()); err != nil || searched || len(refs) != 2 || refs[0].NZBURL == "" {
		t.Fatal(err, searched, refs)
	}
	for _, group := range []string{"THREE", "FOUR"} {
		if err := s.st.Save(t.Context(), []Release{FromCore(movie, 0, 0, PreDBSourceID, rel(group), nil)}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	cfg.Indexers = append(cfg.Indexers, config.Indexer{ID: "prowlarr-1", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 200, WindowHours: 24}})
	req := core.SearchRequest{IDs: movie.IDs, Title: movie.Title, Year: movie.Year, Type: movie.Type}
	if _, err := s.SearchRequest(requests.WithUHDRequest(t.Context()), req); err != nil || !searched {
		t.Fatal(err, searched)
	}
	searched = false
	ctx, coverage := core.WithSearchCoverage(t.Context())
	if results, err := s.SearchRequest(ctx, req); err != nil || searched || len(results) != 2 || coverage.Incomplete() {
		t.Fatal("PRE must not hide RSS references", err, searched, coverage.Incomplete())
	}
}

func TestStagedOneRSSCanSupplyTheLinkForAPre(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	movie := core.Title{Type: core.TypeMovie, Key: core.MovieKey(12), Title: "Example Movie", Year: 2020, IDs: core.IDs{TMDB: 12}}
	name := "Example.Movie.2020.FRENCH.1080p.WEB-DL-GROUP"
	r := core.Release{ID: "feed-link", Name: name, IndexerID: "feed", Protocol: core.ProtocolTorrent, Info: releaseparse.Parse(name), InfoHash: "1234567890123456789012345678901234567890"}
	cfg := config.Config{Indexers: []config.Indexer{{ID: "feed", Enabled: true}, {ID: "prowlarr-1", Enabled: true}}}
	cfg.Prowlarr.Disabled = true
	s := New(Deps{
		DB: store.OpenTest(t), Config: func() config.Config { return cfg },
		Settings: Settings{Enabled: true, Daily: 5, PreDB: PreDBSettings{Enabled: true, Public: true}},
		Feed:     func(context.Context, core.SearchRequest) []core.Release { return []core.Release{r} },
		Search: func(context.Context, core.SearchRequest) ([]core.Release, error) {
			t.Fatal("disabled Prowlarr contacted")
			return nil, nil
		},
	})
	if err := s.st.Save(t.Context(), []Release{FromCore(movie, 0, 0, PreDBSourceID, r, nil)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	ctx, coverage := core.WithSearchCoverage(t.Context())
	got, err := s.SearchRequest(ctx, core.SearchRequest{Type: movie.Type, IDs: movie.IDs, Title: movie.Title, Year: movie.Year})
	if err != nil || len(got) != 1 || got[0].InfoHash != r.InfoHash || coverage.Incomplete() {
		t.Fatalf("RSS link lost behind PRE, count=%d, incomplete=%t, err=%v", len(got), coverage.Incomplete(), err)
	}
}

func TestStagedProwlarrReservationAcrossMidnight(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	now := time.Date(2026, 1, 1, 23, 59, 0, 0, time.UTC)
	const sourceID = "prowlarr-1"
	cfg := config.Config{Indexers: []config.Indexer{{ID: sourceID, Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 100, WindowHours: 24}}}}
	s := New(Deps{DB: store.OpenTest(t), Config: func() config.Config { return cfg }, Settings: Settings{Enabled: true, Daily: 1, Sources: []string{sourceID}}, Now: func() time.Time { return now }})
	s.d.Search = func(ctx context.Context, req core.SearchRequest) ([]core.Release, error) {
		settle, err := core.ReserveBackground(ctx, "hit", sourceID, 1)
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Hour)
		if err := core.SpendBackground(ctx, "hit", sourceID, 1); err != nil {
			t.Fatal(err)
		}
		settle(0)
		if core.SpendBackground(ctx, "hit", sourceID, 1) == nil {
			t.Fatal("old reservation refunded to the new day")
		}
		now = now.Add(-time.Hour)
		if err := core.SpendBackground(ctx, "hit", sourceID, 1); err != nil {
			t.Fatal(err)
		}
		return nil, nil
	}
	ctx, err := s.RequestContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SearchRequest(ctx, core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 1}}); err != nil {
		t.Fatal(err)
	}
}

func TestStagedPartialCoveragePreservesPriorSightings(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	e := newFreshEnv(t)
	e.s.d.Settings.Sources = []string{"prowlarr-1"}
	e.cfg.Indexers = []config.Indexer{{ID: "prowlarr-1", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 100, WindowHours: 24}}}
	key := core.MovieKey(123)
	partial := true
	e.s.d.Search = func(ctx context.Context, req core.SearchRequest) ([]core.Release, error) {
		if partial {
			// A source can deliver useful results and still signal that part
			// of the search failed without returning an error to the caller.
			core.NoteSearchIncomplete(ctx)
		}
		return []core.Release{frRelease("Film.2020.FRENCH.1080p.WEB-DL-NEW")}, nil
	}
	if err := e.s.st.Save(t.Context(), []Release{{ID: "old", SourceID: "prowlarr-1", TitleKey: key, Name: "Film.2020.FRENCH.1080p.WEB-DL-OLD"}}, e.now); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{2, 1} {
		e.index(t, key)
		if got, err := e.s.st.Count(t.Context(), key, Filter{}); err != nil || got != want {
			t.Fatalf("partial=%t, sightings=%d, want=%d, err=%v", partial, got, want, err)
		}
		partial = false
	}
}

func TestStagedAlkoThresholdStillReturnsRetainedRSSForRequests(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	cfg := config.Config{Indexers: []config.Indexer{{ID: "prowlarr-1", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 200, WindowHours: 24}}}}
	movie := core.Title{Key: core.MovieKey(123), Title: "Example Movie", Type: core.TypeMovie, Year: 2020, IDs: core.IDs{TMDB: 123}}
	req := core.SearchRequest{IDs: movie.IDs, Title: movie.Title, Year: movie.Year, Type: movie.Type}
	rel := func(group string) core.Release {
		name := "Example.Movie.2020.FRENCH.1080p.WEB-DL-" + group
		return core.Release{ID: group, Name: name, Info: releaseparse.Parse(name), IndexerID: "rss:feed", Protocol: core.ProtocolTorrent, InfoHash: "1234567890123456789012345678901234567890"}
	}
	feed := 0
	s := New(Deps{DB: store.OpenTest(t), Config: func() config.Config { return cfg },
		Settings: Settings{Enabled: true, Alko: true, Daily: 20, Sources: []string{"prowlarr-1"}},
		Feed: func(context.Context, core.SearchRequest) []core.Release {
			feed++
			return []core.Release{rel("ONE"), rel("THREE")}
		},
		Search: func(context.Context, core.SearchRequest) ([]core.Release, error) {
			t.Fatal("unnecessary Prowlarr request")
			return nil, nil
		},
	})
	for _, group := range []string{"ONE", "TWO"} {
		if err := s.st.Save(t.Context(), []Release{FromCore(movie, 0, 0, AlkoSourceID, rel(group), nil)}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.IndexTitle(t.Context(), movie, s.sources()); err != nil || feed != 0 {
		t.Fatal(err, feed)
	}
	ctx, coverage := core.WithSearchCoverage(t.Context())
	got, err := s.SearchRequest(ctx, req)
	if err != nil || len(got) != 2 || feed != 1 || coverage.Incomplete() {
		t.Fatal(err, got, feed, coverage.Incomplete())
	}
	for _, r := range got {
		if r.IndexerID != "rss:feed" {
			t.Fatal("private source returned", r.IndexerID)
		}
	}
}

func TestStagedTwoPREsRecoverOnlyMatchingLocalLinks(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	movie := core.Title{Type: core.TypeMovie, Key: core.MovieKey(12), Title: "Example Movie", Year: 2020, IDs: core.IDs{TMDB: 12}}
	rel := func(group string) core.Release {
		name := "Example.Movie.2020.FRENCH.1080p.WEB-DL-" + group
		return core.Release{ID: group, Name: name, IndexerID: "feed", Protocol: core.ProtocolTorrent, Info: releaseparse.Parse(name), NZBURL: "https://example.invalid/" + group}
	}
	a, b := rel("ONE"), rel("TWO")
	cfg := config.Config{Indexers: []config.Indexer{{ID: "feed", Enabled: true}, {ID: "prowlarr-1", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 100, WindowHours: 24}}}}
	var remembered []core.Release
	s := New(Deps{
		DB: store.OpenTest(t), Config: func() config.Config { return cfg },
		Settings: Settings{Enabled: true, Daily: 5, Sources: []string{"prowlarr-1"}, PreDB: PreDBSettings{Enabled: true, Public: true}},
		Feed: func(context.Context, core.SearchRequest) []core.Release {
			return []core.Release{rel("UNRELATED"), b, b, a}
		},
		Remember: func(_ context.Context, _ core.RatingKey, rs []core.Release) {
			remembered = append(remembered, rs...)
		},
		Search: func(context.Context, core.SearchRequest) ([]core.Release, error) {
			t.Fatal("two retained links must stop remote discovery")
			return nil, nil
		},
	})
	if err := s.st.Save(t.Context(), []Release{FromCore(movie, 0, 0, PreDBSourceID, a, nil), FromCore(movie, 0, 0, PreDBSourceID, b, nil)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	ctx, coverage := core.WithSearchCoverage(t.Context())
	got, err := s.SearchRequest(ctx, core.SearchRequest{Type: movie.Type, IDs: movie.IDs, Title: movie.Title, Year: movie.Year})
	if err != nil || coverage.Incomplete() {
		t.Fatal("missing local links", err, coverage.Incomplete())
	}
	for _, links := range [][]core.Release{got, remembered} {
		if len(links) != 2 || links[0].NZBURL != b.NZBURL || links[1].NZBURL != a.NZBURL {
			t.Fatal("only the two distinct links matching PRE names should be admitted")
		}
	}
	if n, err := s.st.Count(ctx, movie.Key, Filter{}); err != nil || n != 4 {
		t.Fatalf("want two PREs and their RSS observations, got %d, err=%v", n, err)
	}
}

func TestStagedTwoPREsWithoutLinksStopMonitoringButNotFileRequests(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	movie := core.Title{Type: core.TypeMovie, Key: core.MovieKey(12), Title: "Example Movie", Year: 2020, IDs: core.IDs{TMDB: 12}}
	cfg := config.Config{Indexers: []config.Indexer{{ID: "prowlarr-1", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: 100, WindowHours: 24}}}}
	calls := 0
	s := New(Deps{
		DB: store.OpenTest(t), Config: func() config.Config { return cfg },
		Settings: Settings{Enabled: true, Daily: 5, Sources: []string{"prowlarr-1"}, PreDB: PreDBSettings{Enabled: true, Public: true}},
		Search: func(context.Context, core.SearchRequest) ([]core.Release, error) {
			calls++
			return nil, nil
		},
	})
	for _, group := range []string{"ONE", "TWO"} {
		name := "Example.Movie.2020.FRENCH.1080p.WEB-DL-" + group
		r := core.Release{ID: group, Name: name, Info: releaseparse.Parse(name)}
		if err := s.st.Save(t.Context(), []Release{FromCore(movie, 0, 0, PreDBSourceID, r, nil)}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.IndexTitle(t.Context(), movie, s.sources()); err != nil || calls != 0 {
		t.Fatalf("monitoring with two PREs: %d calls, err=%v", calls, err)
	}
	got, err := s.SearchRequest(t.Context(), core.SearchRequest{Type: movie.Type, IDs: movie.IDs, Title: movie.Title, Year: movie.Year})
	if err != nil || len(got) != 0 || calls != 1 {
		t.Fatalf("file request without links: %d calls, %d results, err=%v", calls, len(got), err)
	}
}
