package newznab

import (
	"fmt"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPassiveFeedsAndSearch(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_PASSIVE": "on"})()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/public/torznab/api" && r.URL.Path != "/torznab/instance/api" {
			t.Error("wrong endpoint")
		}
		switch r.URL.Query().Get("t") {
		case "caps":
			fmt.Fprint(w, "<caps/>")
		case "search":
			if r.URL.Query().Get("q") != "" {
				t.Error("per-title query")
			}
			fmt.Fprint(w, `<rss><channel><item><title>Film.2025.1080p.WEB</title><guid>test</guid></item></channel></rss>`)
		default:
			t.Error("unexpected operation")
		}
	}))
	defer srv.Close()
	cfg := testConfig(srv.URL + "/1/api")
	cfg.Protocol = "torrent"
	m := NewManager(nil, []config.Indexer{cfg}, Options{})
	if _, err := m.Recent(t.Context(), cfg.ID, 0, 50); err == nil {
		t.Fatal("accepted tracker feed")
	}
	if _, err := m.Search(core.WithUnattendedSearch(t.Context()), core.SearchRequest{}); err != nil {
		t.Fatal(err)
	}
	result, err := m.SearchWithOptions(core.WithIndexerPurpose(t.Context(), core.IndexerPurposeWarmup), core.SearchRequest{}, SearchOptions{})
	if err != nil || len(result.Indexers) != 1 || result.Indexers[0].Status != core.IndexerStatusSkipped {
		t.Fatalf("statuses=%v err=%v", result.Indexers, err)
	}
	if calls.Load() != 0 {
		t.Fatal("tracker contacted")
	}
	cfg.AIOSources = true
	if hasRecentFeed(cfg) {
		t.Fatal("unexpected endpoint")
	}
	for _, path := range []string{"/public/torznab/api", "/torznab/instance/api"} {
		cfg.URL = srv.URL + path
		before := calls.Load()
		m = NewManager(nil, []config.Indexer{cfg}, Options{})
		if _, err := m.Recent(t.Context(), cfg.ID, 50, 50); err != nil || calls.Load() != before {
			t.Fatal("unexpected pagination")
		}
		if _, err := m.Recent(t.Context(), cfg.ID, 0, 50); err != nil || calls.Load() <= before {
			t.Fatalf("%s: %v", path, err)
		}
	}
}
