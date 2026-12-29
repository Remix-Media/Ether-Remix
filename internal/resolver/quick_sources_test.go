package resolver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
	"github.com/braedonsaunders/ether/internal/stremio"
)

func TestQuickSeedstremAvailabilityNeverStartsDownload(t *testing.T) {
	var opens atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { opens.Add(1); w.WriteHeader(503) }))
	defer server.Close()
	hash := "0123456789abcdef0123456789abcdef01234567"
	link := server.URL + "/stremio/play/" + hash + "?magnet=" + url.QueryEscape("magnet:?xt=urn:btih:"+hash)
	seed := stremio.Convert([]stremio.Stream{{Name: "Seedstrem", Title: "The.Signal.1999.1080p.WEB-DL.H.264", URL: link}}, core.SearchRequest{Type: core.TypeMovie}, stremio.Lookup{}, stremio.ConvertOptions{Origin: server.URL, Instance: "seed"}).Releases
	if len(seed) != 1 || seed[0].MagnetURL != "" || seed[0].Protocol != core.ProtocolHTTP {
		t.Fatal("Seedstrem link converted to torrent")
	}
	seed[0].ID = "seed-http"
	cfg := testCfg()
	cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: []string{"seedstrem", "usenet"}, SeedstremID: "seed"}
	good := rel("news-good", "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
	good.Protocol = core.ProtocolUsenet
	ix := debrid.NewIndexer(&fakeIndexer{}, debrid.NewService(config.Debrid{}, debrid.Options{}))
	svc := New(ix, fakeHealth{}, nil, cfg, Options{QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
		if source == "seedstrem" {
			return seed, nil
		}
		return []core.Release{good}, nil
	}})
	defer svc.Close()
	for _, purpose := range []string{core.IndexerPurposeAvailability, core.IndexerPurposeDetail, core.IndexerPurposeWarmup} {
		ctx := core.WithOnDemandStreamsForAvailability(core.WithIndexerPurpose(t.Context(), purpose))
		got, err := svc.Resolve(ctx, core.ResolveRequest{Title: matrixTitle(), Client: webCaps()})
		if err != nil || got.Release.ID != "news-good" {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	}
	if opens.Load() != 0 {
		t.Fatalf("opened Seedstrem %d times", opens.Load())
	}
}

func TestQuickSeriesAndAnime(t *testing.T) {
	for _, anime := range []bool{false, true} {
		title := &core.Title{Key: core.EpisodeKey(1396, 2, 3), Type: core.TypeEpisode, ShowIDs: core.IDs{TMDB: 1396}, ShowTitle: "Boundary Bay", Title: "Episode", Season: 2, Episode: 3, Runtime: 45 * time.Minute}
		if anime {
			title.Keywords = []string{"anime"}
		}
		cfg := testCfg()
		cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: []string{"usenet"}}
		svc := New(&fakeIndexer{}, fakeHealth{}, nil, cfg, Options{QuickSearch: func(_ context.Context, req core.SearchRequest, source, _ string) ([]core.Release, error) {
			if req.IDs.TMDB != 1396 || req.Season != 2 || req.Episode != 3 || req.Anime != anime {
				t.Fatalf("wrong request: %+v", req)
			}
			r := rel("episode", "Boundary.Bay.S02E03.1080p.WEB-DL.H.264", 2500)
			r.Protocol = core.ProtocolUsenet
			return []core.Release{r}, nil
		}})
		defer svc.Close()
		got, err := svc.Resolve(t.Context(), core.ResolveRequest{Title: title, Client: webCaps()})
		if err != nil || got.Release.ID != "episode" {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	}
}

func TestQuickCancellationStopsFallback(t *testing.T) {
	cfg := testCfg()
	cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: []string{"alko", "usenet"}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	svc := New(&fakeIndexer{}, fakeHealth{}, nil, cfg, Options{QuickSearch: func(context.Context, core.SearchRequest, string, string) ([]core.Release, error) {
		calls++
		cancel()
		return nil, ctx.Err()
	}})
	defer svc.Close()
	_, err := svc.Resolve(ctx, core.ResolveRequest{Title: matrixTitle(), Client: webCaps()})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestQuickTriesAllUsableReleasesBeforeNextSource(t *testing.T) {
	cfg := testCfg()
	cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: []string{"usenet", "alko"}}
	calls := 0
	svc := New(&fakeIndexer{}, fakeHealth{unhealthy: map[string]bool{"first-bad": true}}, nil, cfg, Options{QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
		calls++
		if source != "usenet" {
			t.Fatal("left source before trying its next release")
		}
		a := rel("first-bad", "The.Signal.1999.1080p.BluRay.H.264", 6000)
		a.Protocol = core.ProtocolUsenet
		b := rel("second-good", "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
		b.Protocol = core.ProtocolUsenet
		return []core.Release{a, b}, nil
	}})
	defer svc.Close()
	got, err := svc.Resolve(t.Context(), core.ResolveRequest{Title: matrixTitle(), Client: webCaps()})
	if err != nil || got.Release.ID != "second-good" || calls != 1 {
		t.Fatalf("got=%+v err=%v calls=%d", got, err, calls)
	}
}

func TestQuickSourceOrderAndFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order []string
		bad   map[string]bool
		want  string
		calls []string
	}{
		{"first source wins", []string{"usenet", "alko"}, nil, "usenet-release", []string{"usenet"}},
		{"reordered", []string{"alko", "usenet"}, nil, "sfr-alko:file", []string{"alko"}},
		{"failed playback", []string{"alko", "usenet"}, map[string]bool{"sfr-alko:file": true}, "usenet-release", []string{"alko", "usenet"}},
		{"final addons", []string{"alko", "usenet"}, map[string]bool{"sfr-alko:file": true, "usenet-release": true}, "backup", []string{"alko", "usenet", "addons"}},
		{"duplicate source", []string{"alko", "alko", "usenet"}, map[string]bool{"sfr-alko:file": true}, "usenet-release", []string{"alko", "usenet"}},
		{"unconfigured", []string{"seedstrem", "usenet"}, nil, "usenet-release", []string{"seedstrem", "usenet"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testCfg()
			cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: tc.order}
			name := "The.Signal.1999.1080p.WEB-DL.DDP5.1.H.264-GRP"
			nzb := rel("usenet-release", name, 6000)
			nzb.Protocol = core.ProtocolUsenet
			alko := alkoRelease("file", name, 6000)
			backup := rel("backup", name, 6000)
			backup.Protocol = core.ProtocolHTTP
			backup.StreamURL = "https://example.org/video"
			var calls []string
			svc := New(&fakeIndexer{}, fakeHealth{unhealthy: tc.bad}, nil, cfg, Options{
				QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
					calls = append(calls, source)
					return map[string][]core.Release{"usenet": {nzb}, "alko": {alko}, "addons": {backup}}[source], nil
				},
				Discovered: func(context.Context, *core.Title) []core.Release {
					t.Fatal("indexed release bypassed source order")
					return []core.Release{backup}
				},
			})
			defer svc.Close()
			svc.rememberReleases(matrixTitle(), []core.Release{backup})
			ctx := core.WithIndexerPurpose(t.Context(), core.IndexerPurposePlayback)
			got, err := svc.Resolve(ctx, core.ResolveRequest{Title: matrixTitle(), Client: webCaps()})
			if err != nil || got.Release.ID != tc.want {
				t.Fatalf("got=%+v err=%v traces=%+v", got, err, svc.Traces())
			}
			if !reflect.DeepEqual(calls, tc.calls) {
				t.Fatalf("calls=%v want=%v", calls, tc.calls)
			}
		})
	}
}

func TestQuickRejectsUnusableAndContinues(t *testing.T) {
	for _, name := range []string{"Wrong.Movie.1999.1080p.WEB-DL.H.264", "The.Signal.1999.480p.WEB-DL.H.264", "The.Signal.1999.FRENCH.1080p.WEB-DL.H.264"} {
		t.Run(name, func(t *testing.T) {
			cfg := testCfg()
			cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: []string{"alko", "usenet"}}
			for i := range cfg.Quality.Profiles {
				cfg.Quality.Profiles[i].PreferredLanguages = []string{"en"}
				cfg.Quality.Profiles[i].Language = "en"
			}
			good := rel("good", "The.Signal.1999.ENGLISH.1080p.WEB-DL.H.264", 6000)
			good.Protocol = core.ProtocolUsenet
			svc := New(&fakeIndexer{}, fakeHealth{}, nil, cfg, Options{QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
				if source == "alko" {
					return []core.Release{alkoRelease("bad", name, 6000)}, nil
				}
				return []core.Release{good}, nil
			}})
			defer svc.Close()
			title := matrixTitle()
			title.Language = "en"
			got, err := svc.Resolve(t.Context(), core.ResolveRequest{Title: title, Client: webCaps()})
			if err != nil || got.Release.ID != "good" {
				t.Fatalf("got=%+v err=%v", got, err)
			}
		})
	}
}

func TestQuickDisabledKeepsNormalResolver(t *testing.T) {
	good := rel("good", "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
	svc := New(&fakeIndexer{releases: []core.Release{good}}, fakeHealth{}, nil, testCfg(), Options{QuickSearch: func(context.Context, core.SearchRequest, string, string) ([]core.Release, error) {
		t.Fatal("quick mode used by default")
		return nil, nil
	}})
	defer svc.Close()
	if _, err := svc.Resolve(t.Context(), core.ResolveRequest{Title: matrixTitle(), Client: webCaps()}); err != nil {
		t.Fatal(err)
	}
}

func TestStreamFirstKeepsVerifiedFilesInTheirOwnStage(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	r := alkoRelease("a", "title", 1)
	if !quickReleaseAllowed("alko", r) || quickReleaseAllowed("addons", r) {
		t.Fatal("an addon must not bypass the configured Alkodiques stage")
	}
	r.StreamDebrid = ""
	r.StreamURL = "https://example.test/stream"
	if !quickReleaseAllowed("addons", r) {
		t.Fatal("direct HTTP stream refused")
	}
	r.StreamUncached = true
	if quickReleaseAllowed("addons", r) {
		t.Fatal("uncached stream admitted")
	}
}

func TestQuickAlkoNeverAdmitsMagnets(t *testing.T) {
	r := alkoRelease("a", "title", 1)
	if !quickReleaseAllowed("alko", r) {
		t.Fatal("verified file refused")
	}
	r.MagnetURL = "magnet:?xt=urn:btih:abc"
	if quickReleaseAllowed("alko", r) {
		t.Fatal("magnet admitted")
	}
	if quickReleaseAllowed("alko", remuxTorrent()) {
		t.Fatal("ordinary torrent admitted")
	}
}

func TestQuickSearchFailureAndExclusions(t *testing.T) {
	cfg := testCfg()
	cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: []string{"alko", "usenet"}}
	var calls []string
	good := rel("excluded", "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
	good.Protocol = core.ProtocolUsenet
	svc := New(&fakeIndexer{}, fakeHealth{}, nil, cfg, Options{QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
		calls = append(calls, source)
		if source == "alko" {
			return nil, errors.New("source unavailable")
		}
		return []core.Release{good}, nil
	}})
	defer svc.Close()
	_, err := svc.Resolve(t.Context(), core.ResolveRequest{Title: matrixTitle(), Client: webCaps(), Exclude: []string{"excluded"}})
	if !errors.Is(err, core.ErrNotAvailable) || !reflect.DeepEqual(calls, []string{"alko", "usenet", "addons", "addons-rescue"}) {
		t.Fatalf("err=%v calls=%v", err, calls)
	}
}

// Quick resolution must retain the same History identity as normal resolution,
// including failures whose caller has already cancelled.
func TestQuickHistoryContext(t *testing.T) {
	for _, mode := range []string{"play", "warmup", "indexer", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			cfg := testCfg()
			cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Order: []string{"usenet"}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "warmup" {
				ctx, _ = core.WithSpeculative(ctx)
			}
			if mode == "indexer" {
				ctx = core.WithIndexerPurpose(ctx, core.IndexerPurposeAvailability)
			}
			svc := New(&fakeIndexer{}, fakeHealth{}, openTestDB(t), cfg, Options{QuickSearch: func(context.Context, core.SearchRequest, string, string) ([]core.Release, error) {
				if mode == "cancelled" {
					cancel()
					return nil, context.Canceled
				}
				r := rel("quick-news", "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
				r.Protocol = core.ProtocolUsenet
				return []core.Release{r}, nil
			}})
			defer svc.Close()
			caps := webCaps()
			caps.ClientID = "quick-client"
			caps.MaxBitrateKbps = 25000
			_, err := svc.Resolve(ctx, core.ResolveRequest{Title: matrixTitle(), User: &core.User{ID: 7}, Client: caps})
			if mode == "cancelled" {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("error=%v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if err := svc.flushBookkeeping(t.Context()); err != nil {
				t.Fatal(err)
			}
			rows, total, err := svc.History(t.Context(), HistoryFilter{Background: mode == "warmup" || mode == "indexer"})
			if err != nil || total != 1 {
				t.Fatalf("history total=%d error=%v", total, err)
			}
			entry, err := svc.HistoryEntry(t.Context(), rows[0].ID)
			if err != nil {
				t.Fatal(err)
			}
			tr := entry.Trace
			if tr == nil || tr.ClientID != "quick-client" || tr.UserID != 7 || tr.Speculative != (mode == "warmup" || mode == "indexer") {
				t.Fatalf("trace=%+v", tr)
			}
			if tr.Limits == nil || tr.Limits.ClientMaxHeight != caps.MaxHeight || tr.Limits.ClientMaxBitrateKbps != caps.MaxBitrateKbps {
				t.Fatalf("limits=%+v", tr.Limits)
			}
		})
	}
}

type routeIndexer struct {
	fakeIndexer
	attempts []string
}

func (ix *routeIndexer) FetchNZB(ctx context.Context, r core.Release) ([]byte, error) {
	ix.attempts = append(ix.attempts, core.QuickSource(ctx))
	if core.QuickSource(ctx) == "debrid" {
		return nil, core.ErrArticleMissing
	}
	return ix.fakeIndexer.FetchNZB(ctx, r)
}

func TestQuickExplicitTorrentFallback(t *testing.T) {
	for _, empty := range []bool{false, true} {
		cfg := testCfg()
		cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Explicit: true, Order: []string{"alko", "usenet", "debrid", "torrent", "seedstrem"}}
		ix := &routeIndexer{}
		var calls []string
		svc := New(ix, fakeHealth{}, nil, cfg, Options{QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
			calls = append(calls, source)
			if source != "debrid" || empty {
				return nil, nil
			}
			r := rel("torrent-file", "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
			r.Protocol = core.ProtocolTorrent
			r.InfoHash = "0123456789abcdef0123456789abcdef01234567"
			return []core.Release{r}, nil
		}})
		got, err := svc.Resolve(core.WithExplicitPlay(t.Context()), core.ResolveRequest{Title: matrixTitle(), Client: webCaps()})
		svc.Close()
		want := []string{"alko", "usenet", "debrid"}
		if empty {
			want = append(want, "seedstrem")
			if !errors.Is(err, core.ErrNotAvailable) {
				t.Fatal(err)
			}
		} else if err != nil || got.Release.ID != "torrent-file" || !reflect.DeepEqual(ix.attempts, []string{"debrid", "torrent"}) {
			t.Fatalf("err=%v attempts=%v", err, ix.attempts)
		}
		if !reflect.DeepEqual(calls, want) {
			t.Fatalf("calls=%v want=%v", calls, want)
		}
	}
}

type quickQueueIndexer struct {
	fakeIndexer
	failure error
	queued  int
}

func (x *quickQueueIndexer) QueueUsenet(context.Context, core.Release) ([]byte, error) {
	x.queued++
	return nil, x.failure
}
func (x *quickQueueIndexer) FetchNZB(ctx context.Context, r core.Release) ([]byte, error) {
	if r.Protocol == core.ProtocolUsenet {
		return nil, core.ErrArticleMissing
	}
	return x.fakeIndexer.FetchNZB(ctx, r)
}

type quickModeChangeIndexer struct {
	fakeIndexer
	title core.RatingKey
}

func (x *quickModeChangeIndexer) FetchNZB(context.Context, core.Release) ([]byte, error) {
	pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})
	return nil, core.ErrNotAvailable
}

func (x *quickModeChangeIndexer) QueueUsenet(_ context.Context, r core.Release) ([]byte, error) {
	x.title = r.QueueTitleKey
	return nil, core.ErrDownloadQueued
}

func TestQuickUsenetKeepsTitleAcrossModeChange(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "off"})()
	cfg := testCfg()
	cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Explicit: true, AllowQueue: true, Order: []string{"usenet"}}
	ix := &quickModeChangeIndexer{}
	svc := New(ix, fakeHealth{}, nil, cfg, Options{QuickSearch: func(context.Context, core.SearchRequest, string, string) ([]core.Release, error) {
		r := rel("nz", "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
		r.Protocol = core.ProtocolUsenet
		return []core.Release{r}, nil
	}})
	defer svc.Close()
	ctx := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	title := matrixTitle()
	_, err := svc.Resolve(ctx, core.ResolveRequest{Title: title, Client: webCaps()})
	if !errors.Is(err, core.ErrDownloadQueued) || ix.title == 0 || ix.title != title.Key {
		t.Fatalf("queued title %v, want %v, error %v", ix.title, title.Key, err)
	}
}

func TestQuickPreflightFallback(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	for _, err := range []error{errors.Join(core.ErrNotSubmitted, debrid.ErrAuth), core.ErrDownloadQueued, context.Canceled, debrid.ErrTransport, errors.Join(core.ErrSubmissionUncertain, debrid.ErrStorageFull), errors.Join(core.ErrSubmissionUncertain, core.ErrNotAvailable)} {
		cfg := testCfg()
		cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Explicit: true, AllowQueue: true, Order: []string{"usenet", "torrent"}}
		ix := &quickQueueIndexer{failure: err}
		next := false
		svc := New(ix, fakeHealth{}, nil, cfg, Options{QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
			r := rel(source, "The.Signal.1999.1080p.WEB-DL.H.264", 6000)
			r.Protocol = core.ProtocolUsenet
			if source == "torrent" {
				next = true
				r.Protocol = core.ProtocolTorrent
				r.InfoHash = "0123456789abcdef0123456789abcdef01234567"
			}
			return []core.Release{r}, nil
		}})
		ctx := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
		got, e := svc.Resolve(ctx, core.ResolveRequest{Title: matrixTitle(), Client: webCaps()})
		svc.Close()
		if ix.queued != 1 || next != errors.Is(err, core.ErrNotSubmitted) || next != (got != nil && e == nil) {
			t.Fatalf("failure=%v queued=%d fallback=%v err=%v", err, ix.queued, next, e)
		}
	}
}

type uncertainTorrentIndexer struct {
	fakeIndexer
	calls  int
	result error
}

func (x *uncertainTorrentIndexer) FetchNZB(context.Context, core.Release) ([]byte, error) {
	return nil, core.ErrNotCached
}
func (x *uncertainTorrentIndexer) QueueDownload(context.Context, core.Release) ([]byte, error) {
	x.calls++
	return nil, x.result
}

func TestQuickUncertainTorrentStopsFallback(t *testing.T) {
	for _, result := range []error{core.ErrSubmissionUncertain, &core.PreparingError{RetryAfter: time.Second, Err: core.ErrDownloadWaiting}} {
		t.Run(result.Error(), func(t *testing.T) {
			testQuickTorrentStopsFallback(t, result)
		})
	}
}

func testQuickTorrentStopsFallback(t *testing.T, result error) {
	t.Helper()
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	cfg := testCfg()
	cfg.Debrid.CachedOnly = false
	cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Explicit: true, AllowQueue: true, Order: []string{"torrent", "usenet"}}
	ix := &uncertainTorrentIndexer{result: result}
	svc := New(ix, fakeHealth{}, nil, cfg, Options{QuickSearch: func(_ context.Context, _ core.SearchRequest, source, _ string) ([]core.Release, error) {
		if source != "torrent" {
			t.Error("unexpected fallback", source)
		}
		a := torrent(rel("one", "The.Signal.1999.1080p.WEB-DL.H.264-A", 6000))
		b := torrent(rel("two", "The.Signal.1999.1080p.WEB-DL.H.264-B", 5500))
		a.InfoHash = "0123456789abcdef0123456789abcdef01234567"
		b.InfoHash = "0123456789abcdef0123456789abcdef01234568"
		return []core.Release{a, b}, nil
	}})
	defer svc.Close()
	ctx := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	_, err := svc.Resolve(ctx, core.ResolveRequest{Title: matrixTitle(), Client: webCaps()})
	if !errors.Is(err, result) || errors.Is(err, core.ErrDownloadRefused) || ix.calls != 1 {
		t.Fatal(err, ix.calls)
	}
}

func TestQuickFollowNZBWithQueueDisabledAndMixedAccounts(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var adds, reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer original" {
			t.Error("contacted another account")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "POST /add":
			adds.Add(1)
			fmt.Fprint(w, `{"job":{"id":"tracked","status":"queued"}}`)
		case "GET /jobs/tracked":
			reads.Add(1)
			fmt.Fprint(w, `{"job":{"id":"tracked","status":"completed","files":[{"id":"f","path":"The.Signal.1999.720p.WEB-DL.H.264.mkv","size":1000000000}]}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	opts := debrid.Options{DB: store.OpenTest(t), ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()}}
	cfg := testCfg()
	account := config.DebridProvider{ID: "original", Kind: "libnup", Enabled: true, APIKey: "original", Libnup: config.LibnupOptions{Usenet: true}}
	cfg.Debrid = config.Debrid{Providers: []config.DebridProvider{account}}
	cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Explicit: true, AllowQueue: true, Order: []string{"usenet"}}
	inner := &routeIndexer{}
	ctx := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
	original := rel("original", "The.Signal.1999.720p.WEB-DL.H.264-A", 3000)
	better := rel("better", "The.Signal.1999.1080p.WEB-DL.H.264-B", 6000)
	original.Protocol, better.Protocol = core.ProtocolUsenet, core.ProtocolUsenet
	original.IndexerID, better.IndexerID = "news", "news"
	// Recreate the service to exclude any cached result or live queue claim.
	resolve := func(caps core.ClientCaps, choices ...core.Release) (*core.Resolution, error) {
		deb := debrid.NewService(cfg.Debrid, opts)
		defer deb.Close()
		ix := debrid.NewIndexer(inner, deb)
		ix.SetUsenetReady(func() bool { return false })
		svc := New(ix, fakeHealth{}, nil, cfg, Options{QuickSearch: func(context.Context, core.SearchRequest, string, string) ([]core.Release, error) {
			return choices, nil
		}})
		defer svc.Close()
		return svc.Resolve(ctx, core.ResolveRequest{Title: matrixTitle(), Client: caps})
	}
	if _, err := resolve(webCaps(), original); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
		t.Fatal("initial queue", err, adds.Load())
	}
	other := account
	other.ID, other.APIKey = "other", "other"
	account.Libnup.AvailableOnly = true
	cfg.Debrid.Providers = []config.DebridProvider{other, account}
	cfg.Resolver.SourceOrder.Quick.AllowQueue = false
	// The Apple TV profile requires 1080p. A 720p job must stay filtered.
	if got, err := resolve(appleTVCaps(), better, original); err == nil || got != nil || reads.Load() != 0 {
		t.Fatal("profile bypassed or untracked release submitted", err, reads.Load())
	}
	got, err := resolve(webCaps(), better, original)
	if err != nil || got == nil || got.Release.ID != original.ID || reads.Load() != 1 || adds.Load() != 1 || len(inner.attempts) != 1 {
		t.Fatalf("read-only resume: err=%v reads=%d adds=%d grabs=%d", err, reads.Load(), adds.Load(), len(inner.attempts))
	}
}

type quickMarkedNZB struct {
	fakeIndexer
	mark func(context.Context, string) error
}

func (ix *quickMarkedNZB) FetchNZB(ctx context.Context, r core.Release) ([]byte, error) {
	if err := ix.mark(ctx, r.ID); err != nil {
		return nil, err
	}
	return ix.fakeIndexer.FetchNZB(ctx, r)
}

func TestQuickCompletedNZBRespectsRejections(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	for _, scenario := range []string{"marked before ranking", "marked during fetch", "negative verdict", "native unavailable"} {
		t.Run(scenario, func(t *testing.T) {
			var adds, reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "POST /add":
					adds.Add(1)
					fmt.Fprint(w, `{"job":{"id":"tracked","status":"queued"}}`)
				case "GET /jobs/tracked":
					reads.Add(1)
					fmt.Fprint(w, `{"job":{"id":"tracked","status":"completed","files":[{"id":"f","path":"The.Signal.1999.720p.WEB-DL.H.264.mkv","size":1000000000}]}}`)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			cfg := testCfg()
			cfg.Debrid = config.Debrid{Providers: []config.DebridProvider{{ID: "test", Kind: "libnup", Enabled: true, APIKey: "test", Libnup: config.LibnupOptions{Usenet: true}}}}
			cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Explicit: true, AllowQueue: true, Order: []string{"usenet"}}
			opts := debrid.Options{DB: store.OpenTest(t), ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()}}
			ctx := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
			req := core.ResolveRequest{Title: matrixTitle(), Client: webCaps()}
			r := rel("original", "The.Signal.1999.720p.WEB-DL.H.264-A", 3000)
			r.Protocol, r.NZBURL = core.ProtocolUsenet, "https://example.invalid/original"
			search := Options{QuickSearch: func(context.Context, core.SearchRequest, string, string) ([]core.Release, error) {
				return []core.Release{r}, nil
			}}
			// Drop in-memory claims. Only the persisted job can supply the payload.
			seed := debrid.NewService(cfg.Debrid, opts)
			first := debrid.NewIndexer(&fakeIndexer{}, seed)
			first.SetUsenetReady(func() bool { return false })
			initial := New(first, fakeHealth{}, nil, cfg, search)
			_, err := initial.Resolve(ctx, req)
			initial.Close()
			seed.Close()
			if !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
				t.Fatal("initial queue", err, adds.Load())
			}
			deb := debrid.NewService(cfg.Debrid, opts)
			defer deb.Close()
			inner := &quickMarkedNZB{}
			ix := debrid.NewIndexer(inner, deb)
			ix.SetUsenetReady(func() bool { return scenario == "marked during fetch" })
			svc := New(ix, fakeHealth{}, nil, cfg, search)
			defer svc.Close()
			inner.mark = func(ctx context.Context, id string) error { return svc.MarkBad(ctx, id, "bad file") }
			switch scenario {
			case "marked before ranking":
				if err := inner.mark(ctx, r.ID); err != nil {
					t.Fatal(err)
				}
			case "negative verdict":
				svc.recordUsenetVerdict(r, nil, false, "bad NZB")
			}
			got, err := svc.Resolve(ctx, req)
			if scenario == "native unavailable" {
				if err != nil || got == nil || got.Release.ID != r.ID || reads.Load() != 1 || adds.Load() != 1 {
					t.Fatalf("saved job not resumed: err=%v reads=%d adds=%d", err, reads.Load(), adds.Load())
				}
				return
			}
			if err == nil || got != nil || reads.Load() != 0 || adds.Load() != 1 || !svc.Traces()[0].Candidates[0].Rejected {
				t.Fatalf("rejection bypassed: err=%v reads=%d adds=%d", err, reads.Load(), adds.Load())
			}
		})
	}
}

func TestQuickFollowQueuedNZBAfterReorder(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	for _, tc := range []struct {
		state         string
		availableOnly bool
	}{{"completed", false}, {"failed", false}, {"completed", true}, {"downloading", true}} {
		t.Run(fmt.Sprintf("%s/availableOnly=%t", tc.state, tc.availableOnly), func(t *testing.T) {
			var adds, reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "/add":
					n := adds.Add(1)
					fmt.Fprintf(w, `{"job":{"id":"%d","status":"queued"}}`, n)
				case "/jobs/1":
					reads.Add(1)
					fmt.Fprintf(w, `{"job":{"id":"1","status":"%s","files":[{"id":"f","path":"The.Signal.1999.720p.WEB-DL.H.264.mkv","size":1000000000}]}}`, tc.state)
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			cfg := testCfg()
			cfg.Debrid = config.Debrid{Providers: []config.DebridProvider{{ID: "test", Kind: "libnup", Enabled: true, APIKey: "test", Libnup: config.LibnupOptions{Usenet: true}}}}
			cfg.Resolver.SourceOrder.Quick = config.QuickSources{Enabled: true, Explicit: true, AllowQueue: true, Order: []string{"usenet"}}
			deb := debrid.NewService(cfg.Debrid, debrid.Options{DB: store.OpenTest(t), ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()}})
			defer deb.Close()
			ix := debrid.NewIndexer(&fakeIndexer{}, deb)
			ix.SetUsenetReady(func() bool { return false })
			original := rel("original", "The.Signal.1999.720p.WEB-DL.H.264-A", 3000)
			better := rel("better", "The.Signal.1999.1080p.WEB-DL.H.264-B", 6000)
			original.Protocol, better.Protocol = core.ProtocolUsenet, core.ProtocolUsenet
			original.NZBURL, better.NZBURL = "https://example.invalid/original", "https://example.invalid/better"
			var searches atomic.Int32
			svc := New(ix, fakeHealth{}, nil, cfg, Options{QuickSearch: func(context.Context, core.SearchRequest, string, string) ([]core.Release, error) {
				switch searches.Add(1) {
				case 1:
					return []core.Release{original}, nil
				case 2:
					// Matching the old ID must not reintroduce a filtered copy.
					rejected := original
					rejected.Name = "Wrong.Movie.1999.720p.WEB-DL.H.264-A"
					return []core.Release{better, rejected}, nil
				}
				return []core.Release{better, original}, nil
			}})
			defer svc.Close()
			ctx := core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback)
			req := core.ResolveRequest{Title: matrixTitle(), Client: webCaps()}
			if _, err := svc.Resolve(ctx, req); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 {
				t.Fatal("initial queue", err, adds.Load())
			}
			if tc.availableOnly {
				cfg.Debrid.Providers[0].Libnup.AvailableOnly = true
				deb.UpdateConfig(cfg.Debrid)
			}
			if _, err := svc.Resolve(ctx, req); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 || reads.Load() != 0 {
				t.Fatal("ineligible claim was opened or replaced", err, adds.Load(), reads.Load())
			}
			got, err := svc.Resolve(ctx, req)
			if reads.Load() != 1 || adds.Load() != 1 {
				t.Fatalf("expected read-only follow-up: reads=%d adds=%d err=%v", reads.Load(), adds.Load(), err)
			}
			if tc.state == "downloading" {
				if !errors.Is(err, core.ErrDownloadQueued) {
					t.Fatalf("queued job hidden: %v", err)
				}
				return
			}
			if tc.state == "completed" {
				if err != nil || got == nil || got.Release.ID != original.ID {
					t.Fatalf("wrong winning release: got=%v err=%v", got, err)
				}
				if !tc.availableOnly {
					// QueueUsenet succeeded after validation and a ranking change.
					// Only the winning candidate's old error should be cleared.
					var winner, failed bool
					for _, ct := range svc.Traces()[0].Candidates {
						switch ct.ReleaseID {
						case original.ID:
							winner = ct.Outcome.State == core.AttemptSucceeded && ct.Attempted && ct.Healthy &&
								!ct.Rejected && !ct.HealthChecked && ct.Reason == "" && ct.err == nil
						case better.ID:
							failed = ct.err != nil && ct.Reason != ""
						}
					}
					if !winner || !failed || got.HealthVerified {
						t.Fatalf("inconsistent queue trace: %+v, verified=%t", svc.Traces()[0].Candidates, got.HealthVerified)
					}
				}
				return
			}
			if !errors.Is(err, core.ErrReleaseRejected) {
				t.Fatalf("failed job hidden: %v", err)
			}
			if _, err := svc.Resolve(ctx, req); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 2 {
				t.Fatal("failed job still holds title", err, adds.Load())
			}
		})
	}
}
