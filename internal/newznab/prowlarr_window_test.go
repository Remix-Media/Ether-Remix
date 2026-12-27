package newznab

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func rollingConfig(queries, grabs, hours int) config.Indexer {
	return config.Indexer{ID: "prowlarr-a-5", Name: "test", URL: "https://example.invalid/5", Enabled: true, ProwlarrImport: &config.IndexerImport{QueryLimit: queries, GrabLimit: grabs, WindowHours: hours}}
}

func TestProwlarrRollingWindow(t *testing.T) {
	for _, persist := range []bool{false, true} {
		t.Run(fmt.Sprintf("persistent=%t", persist), func(t *testing.T) {
			var db *sql.DB
			if persist {
				db = store.OpenTest(t)
			}
			ctx := t.Context()
			clock := &fakeClock{t: time.Date(2026, 12, 25, 23, 59, 57, 0, time.UTC)}
			cfg := rollingConfig(2, 1, 1)
			cfg.UnlimitedDailyLimit = true
			opts := Options{Now: clock.now}
			c := New(cfg, db, opts)
			finish, err := c.reserveRequest(ctx, "hit", time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if err := finish(false); err != nil {
				t.Fatal(err)
			}
			if err := c.reserve(ctx, "hit"); err != nil {
				t.Fatal(err)
			}
			if err := c.reserve(ctx, "grab"); err != nil {
				t.Fatal(err)
			}
			clock.add(4 * time.Second)
			if persist {
				cfg.APIKey = "rotated"
				c = New(cfg, db, opts)
			}
			if err := c.reserve(ctx, "hit"); err != nil {
				t.Fatal(err)
			}
			for _, kind := range []string{"hit", "grab"} {
				for _, purpose := range []string{core.IndexerPurposeTest, core.IndexerPurposePlayback} {
					if err := c.reserve(core.WithIndexerPurpose(ctx, purpose), kind); !errors.Is(err, core.ErrBudgetExhausted) {
						t.Fatalf("expected refusal after UTC midnight: %s %s: %v", kind, purpose, err)
					}
				}
			}
			if r, err := c.Remaining(ctx); err != nil || r.GrabsRemaining != 0 || r.HitsRemaining != 0 {
				t.Fatalf("remaining %+v %v", r, err)
			}
			clock.add(time.Hour - 4*time.Second)
			if err := c.reserve(ctx, "hit"); err != nil {
				t.Fatal(err)
			}
			if err := c.reserve(ctx, "grab"); err != nil {
				t.Fatal(err)
			}
			if err := c.reserve(ctx, "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
				t.Fatalf("second hit should stay in the window: %v", err)
			}
		})
	}
}

func TestProwlarrRollingBackground(t *testing.T) {
	for _, test := range []struct{ q, hours, daily, want int }{{0, 24, 500, 0}, {120, 0, 500, 0}, {19, 1, 0, 0}, {100, 1, 40, 2}, {40, 24, 0, 2}} {
		cfg := rollingConfig(test.q, 8, test.hours)
		cfg.DailyLimit = test.daily
		if got := cfg.ProwlarrBackgroundLimit(); got != test.want {
			t.Fatalf("limit for %+v = %d", test, got)
		}
		c := New(cfg, store.OpenTest(t), Options{})
		ctx := t.Context()
		for i := range test.want + 1 {
			purpose := core.IndexerPurposeFeed
			if i%2 == 1 {
				purpose = core.IndexerPurposeAvailability
			}
			err := c.reserve(core.WithIndexerPurpose(ctx, purpose), "hit")
			if (i < test.want && err != nil) || (i == test.want && !errors.Is(err, core.ErrBudgetExhausted)) {
				t.Fatalf("background hit %d for %+v: %v", i, test, err)
			}
		}
		if err := c.reserve(core.WithIndexerPurpose(ctx, core.IndexerPurposeFeed), "grab"); !errors.Is(err, core.ErrBudgetExhausted) {
			t.Errorf("background grab %v", err)
		}
		if err := c.reserve(ctx, "hit"); err != nil {
			t.Errorf("foreground refused %v", err)
		}
	}
}

func TestProwlarrConcurrentPeersAndAliases(t *testing.T) {
	db := store.OpenTest(t)
	cfg := rollingConfig(3, 0, 24)
	alias := config.Indexer{ID: "manual", Name: "alias", URL: "https://EXAMPLE.INVALID:443/5/api/", Enabled: true}
	ctx := t.Context()
	m := NewManager(db, []config.Indexer{cfg, alias}, Options{})
	clients := append(m.Clients(), New(cfg, db, Options{}))
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			err := clients[i%len(clients)].reserve(ctx, "hit")
			if err == nil {
				admitted.Add(1)
			} else if !errors.Is(err, core.ErrBudgetExhausted) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if admitted.Load() != 3 {
		t.Fatalf("admitted %d requests across aliases", admitted.Load())
	}
}

func TestProwlarrManualProbeRespects429AndWindow(t *testing.T) {
	ctx := t.Context()
	db := store.OpenTest(t)
	cfg := rollingConfig(1, 1, 1)
	clock := &fakeClock{t: time.Date(2026, 12, 25, 23, 59, 57, 0, time.UTC)}
	sent := 0
	opts := Options{testDB: db, Now: clock.now, UnguardedTransportForTests: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent++
		return &http.Response{Request: r, StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("<caps/>"))}, nil
	})}
	c := New(cfg, db, opts)
	_ = c.recordRateLimit(ctx, "60", core.ErrBudgetExhausted)
	if _, err := TestCapsWithOptions(ctx, cfg, opts); err == nil || sent != 0 {
		t.Fatalf("probe during pause reached server: sent=%d err=%v", sent, err)
	}
	clock.add(61 * time.Second)
	if _, err := TestCapsWithOptions(ctx, cfg, opts); err != nil || sent != 1 {
		t.Fatalf("expected one successful probe: sent=%d err=%v", sent, err)
	}
	if _, err := TestCapsWithOptions(ctx, cfg, opts); err == nil || sent != 1 {
		t.Fatalf("probe after exhaustion reached server: sent=%d err=%v", sent, err)
	}
}

func TestProwlarrUpgradeCountsPreviousRequestsOnce(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	cfg := rollingConfig(2, 1, 1)
	now := time.Now()
	for _, kind := range []string{"search", "grab"} {
		if _, err := db.ExecContext(ctx, "INSERT INTO newznab_request_usage(at,indexer_id,kind,background,count) VALUES(?,?,?,0,1)", now.Add(-time.Minute).Unix(), cfg.ID, kind); err != nil {
			t.Fatal(err)
		}
	}
	c := New(cfg, db, Options{})
	if r, err := c.Remaining(ctx); err != nil || r.HitsRemaining != 1 || r.GrabsRemaining != 0 {
		t.Fatalf("remaining before first request: %+v %v", r, err)
	}
	if err := c.reserve(ctx, "grab"); !errors.Is(err, core.ErrBudgetExhausted) {
		t.Errorf("legacy grab %v", err)
	}
	if err := c.reserve(ctx, "hit"); err != nil {
		t.Fatal(err)
	}
	if err := c.reserve(ctx, "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
		t.Errorf("legacy hit %v", err)
	}
}

func TestProwlarrFeedMustBeSelectedEvenWithAIOFlag(t *testing.T) {
	cfg := rollingConfig(100, 1, 24)
	cfg.Protocol, cfg.AIOSources = "torrent", true
	cfg.URL = "https://example.invalid/public/torznab/api"
	alias := config.Indexer{ID: "manual", Name: "manual", Enabled: true, URL: cfg.URL, Protocol: "torrent", AIOSources: true}
	for _, tc := range []struct {
		selected string
		passive  bool
		want     string
	}{
		{"", false, ""}, {"__none__", false, ""}, {"prowlarr-a-55", false, ""},
		{"unrelated, " + cfg.ID + ",x", false, cfg.ID}, {alias.ID, false, alias.ID},
		{cfg.ID + "," + alias.ID, true, ""},
	} {
		t.Run(fmt.Sprintf("selected=%q/passive=%t", tc.selected, tc.passive), func(t *testing.T) {
			defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on", "PSE_INDEXER_PASSIVE": fmt.Sprint(tc.passive), "PSE_INDEXER_SOURCES": tc.selected})()
			m := NewManager(nil, []config.Indexer{cfg, alias}, Options{})
			if got := hasRecentFeed(cfg); got != (cfg.ID == tc.want) {
				t.Errorf("hasRecentFeed = %t", got)
			}
			feeds := m.FeedSources()
			if len(feeds) != 2 {
				t.Fatal(feeds)
			}
			for _, f := range feeds {
				if f.Supported != (f.ID == tc.want) {
					t.Errorf("wrong status %+v", f)
				}
			}
			for _, cl := range m.Clients() {
				for _, purpose := range []string{core.IndexerPurposeFeed, core.IndexerPurposeAvailability} {
					err := cl.reserve(core.WithIndexerPurpose(t.Context(), purpose), "hit")
					if (cl.indexerID() == tc.want && err != nil) || (cl.indexerID() != tc.want && !errors.Is(err, core.ErrBudgetExhausted)) {
						t.Errorf("%s %s: %v", cl.indexerID(), purpose, err)
					}
				}
			}
		})
	}
}

func TestProwlarrUsageSharesRollingCounters(t *testing.T) {
	for _, db := range []*sql.DB{nil, store.OpenTest(t)} {
		cfg := rollingConfig(50, 10, 1)
		alias := config.Indexer{ID: "manual", Name: "alias", URL: cfg.URL + "/api", Enabled: true}
		m := NewManager(db, []config.Indexer{cfg, alias}, Options{})
		ctx := t.Context()
		clients := m.Clients()
		if err := clients[0].reserve(core.WithIndexerPurpose(ctx, core.IndexerPurposeFeed), "hit"); err != nil {
			t.Fatal(err)
		}
		if err := clients[1].reserve(ctx, "hit"); err != nil {
			t.Fatal(err)
		}
		if err := clients[1].reserve(ctx, "grab"); err != nil {
			t.Fatal(err)
		}
		report, err := m.Usage(ctx)
		if err != nil {
			t.Fatal(err)
		}
		want := ProwlarrWindowUsage{WindowHours: 1, QueryLimit: 50, GrabLimit: 10, Queries: 2, Grabs: 1, BackgroundLimit: 2, BackgroundQueries: 1}
		for _, u := range report.Indexers {
			if u.ProwlarrWindow == nil || *u.ProwlarrWindow != want {
				t.Errorf("%s: usage=%+v", u.ID, u.ProwlarrWindow)
			}
		}
	}
}

func TestProwlarrManualFeedWithoutImportHasNoBackgroundBudget(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on", "PSE_INDEXER_SOURCES": "custom"})()
	for _, path := range []string{"/5/api", "/api/v1/indexer/5", "/005/api/"} {
		cfg := config.Indexer{ID: "custom", URL: "https://example.invalid/prowlarr" + path, DailyLimit: 200, Enabled: true}
		c := New(cfg, nil, Options{ProwlarrURL: "https://EXAMPLE.INVALID:443/prowlarr/"})
		for _, purpose := range []string{core.IndexerPurposeFeed, core.IndexerPurposeWarmup, core.IndexerPurposeRescue} {
			ctx := core.WithIndexerPurpose(t.Context(), purpose)
			if err := c.reserve(capsPurpose(ctx), "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
				t.Errorf("manual feed %s %s: %v", path, purpose, err)
			}
		}
		if err := c.reserve(core.WithIndexerPurpose(t.Context(), core.IndexerPurposePlayback), "hit"); err != nil {
			t.Fatalf("playback was blocked: %v", err)
		}
	}
}

func TestProwlarrGrab429StopsPeerAndManualTest(t *testing.T) {
	cfg := rollingConfig(100, 5, 1)
	cfg.Protocol = "torrent"
	alias := config.Indexer{ID: "manual", Name: "alias", URL: "https://example.invalid/api/v1/indexer/5/api", Enabled: true, Protocol: "torrent"}
	var sent atomic.Int32
	opts := Options{UnguardedTransportForTests: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent.Add(1)
		return &http.Response{Request: r, StatusCode: http.StatusTooManyRequests, Header: http.Header{"Retry-After": {"60"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	db := store.OpenTest(t)
	m := NewManager(db, []config.Indexer{cfg, alias}, opts)
	rel := core.Release{Name: "test", Protocol: core.ProtocolTorrent, NZBURL: cfg.URL + "/download/torrent"}
	ctx := t.Context()
	if _, err := m.Clients()[0].ResolveTorrent(ctx, rel); !errors.Is(err, core.ErrBudgetExhausted) {
		t.Fatal(err)
	}
	for _, c := range m.Clients() {
		if err := c.reserve(core.WithIndexerPurpose(ctx, core.IndexerPurposeTest), "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
			t.Fatalf("unexpected test during 429 for %s: %v", c.Name(), err)
		}
	}
	report, err := m.Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range report.Indexers {
		if u.RetryAt == 0 || u.ProwlarrWindow == nil || u.ProwlarrWindow.Grabs != 1 || u.ProwlarrWindow.Queries != 0 {
			t.Errorf("%s unexpected counters %+v retry %d", u.ID, u.ProwlarrWindow, u.RetryAt)
		}
	}
	if sent.Load() != 1 {
		t.Fatalf("got %d requests", sent.Load())
	}
}

func TestProwlarrStagedRSSAndCapsSpendSameShare(t *testing.T) {
	cfg := rollingConfig(40, 2, 1)
	cfg.UnlimitedDailyLimit = true
	cfg.Protocol = "torrent"
	var sent atomic.Int32
	m := NewManager(store.OpenTest(t), []config.Indexer{cfg}, Options{UnguardedTransportForTests: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent.Add(1)
		body := "<caps/>"
		switch r.URL.Query().Get("t") {
		case "caps":
		case "search":
			body = "<rss><channel/></rss>"
		default:
			t.Error("unexpected API operation")
		}
		return &http.Response{Request: r, StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})})
	ctx := t.Context()
	stage := map[string]string{"PSE_INDEXER_STAGED": "on", "PSE_INDEXER_PASSIVE": "off", "PSE_INDEXER_SOURCES": ""}
	defer pseenv.Replace(stage)()
	if _, err := m.Recent(ctx, cfg.ID, 0, 50); err == nil || sent.Load() != 0 {
		t.Fatalf("unselected feed was queried: %d %v", sent.Load(), err)
	}
	stage["PSE_INDEXER_SOURCES"] = cfg.ID
	defer pseenv.Replace(stage)()
	if _, err := m.Recent(ctx, cfg.ID, 0, 50); err != nil || sent.Load() != 2 {
		t.Fatalf("expected one caps and one feed request: %d %v", sent.Load(), err)
	}
	if _, err := m.Recent(ctx, cfg.ID, 0, 50); !errors.Is(err, core.ErrBudgetExhausted) || sent.Load() != 2 {
		t.Fatalf("duplicate feed got through: %d %v", sent.Load(), err)
	}
	if err := m.Clients()[0].reserve(core.WithIndexerPurpose(ctx, core.IndexerPurposeAvailability), "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
		t.Fatalf("availability did not share the feed budget: %v", err)
	}
	if err := m.Clients()[0].reserve(core.WithIndexerPurpose(ctx, core.IndexerPurposePlayback), "hit"); err != nil {
		t.Fatal(err)
	}
}

func TestProwlarrPauseBeforeUpgradeAndAfterRestart(t *testing.T) {
	cfg := rollingConfig(100, 5, 24)
	ctx := t.Context()
	db := store.OpenTest(t)
	clock := &fakeClock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	opts := Options{Now: clock.now}
	if _, err := db.ExecContext(ctx, "INSERT INTO newznab_account_cooldowns(indexer_id,endpoint,retry_at_ns) VALUES(?,?,?)", cfg.ID, capsEndpointFor(cfg), clock.now().Add(time.Minute).UnixNano()); err != nil {
		t.Fatal(err)
	}
	first := New(cfg, db, opts)
	if err := first.reserve(ctx, "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
		t.Fatalf("missed earlier pause: %v", err)
	}
	clock.add(61 * time.Second)
	if err := first.reserve(ctx, "hit"); err != nil {
		t.Fatal(err)
	}
	_ = first.recordRateLimit(ctx, "120", core.ErrBudgetExhausted)
	cfg.APIKey = "new"
	cfg.ID = "prowlarr-b-5"
	second := New(cfg, db, opts)
	if err := second.reserve(ctx, "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
		t.Fatalf("lost shared pause after restart: %v", err)
	}
}

func TestProwlarrStoppedTagSupersedesSavedEnable(t *testing.T) {
	cfg := rollingConfig(100, 1, 1)
	cfg.ProwlarrTagStopped = true
	conf := config.Config{Indexers: []config.Indexer{cfg}}
	m := NewManager(nil, nil, Options{})
	m.ApplyConfig(conf)
	if m.Clients()[0].Config().Enabled || !conf.Indexers[0].Enabled || len(m.FeedSources()) != 0 {
		t.Fatal("automatic tag stop should disable a client without rewriting saved preferences")
	}
}

func TestProwlarrCollectionRSSUsesSelectedImportAndSharedBudget(t *testing.T) {
	cfg := rollingConfig(20, 1, 1)
	db := store.OpenTest(t)
	m := NewManager(db, []config.Indexer{cfg}, Options{ProwlarrURL: "https://example.invalid"})
	alias := config.Indexer{ID: "rss:opaque", Name: "collection", Enabled: true, URL: cfg.URL + "/api?t=search"}
	feed := New(alias, db, m.RSSOptions())
	ctx := core.WithIndexerPurpose(t.Context(), core.IndexerPurposeFeed)
	denied := func(c *Client) {
		t.Helper()
		if err := c.reserve(ctx, "hit"); !errors.Is(err, core.ErrBudgetExhausted) {
			t.Fatalf("expected exhausted background budget, got %v", err)
		}
	}
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on", "PSE_INDEXER_SOURCES": "__none__"})()
	denied(feed)
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on", "PSE_INDEXER_SOURCES": cfg.ID})()
	cfg.ProwlarrTagStopped = true
	m.Reload([]config.Indexer{cfg})
	denied(feed)
	cfg.ProwlarrTagStopped = false
	m.Reload([]config.Indexer{cfg})
	if err := feed.reserve(ctx, "hit"); err != nil {
		t.Fatal(err)
	}
	denied(m.Clients()[0])
	play := core.WithIndexerPurpose(t.Context(), core.IndexerPurposePlayback)
	if err := feed.reserve(play, "grab"); err != nil {
		t.Fatal(err)
	}
	if err := m.Clients()[0].reserve(play, "grab"); !errors.Is(err, core.ErrBudgetExhausted) {
		t.Fatalf("collection grab did not consume the Prowlarr grab slot: %v", err)
	}
}
