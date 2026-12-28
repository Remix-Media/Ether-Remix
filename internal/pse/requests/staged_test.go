package requests

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
)

func TestStagedNativeSearchCanReachProwlarr(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on", "PSE_INDEXER_SOURCES": "prowlarr-1", "PSE_INDEXER_PASSIVE": "off"})()
	var searches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/prowlarr/api" {
			t.Errorf("unexpected source %s", r.URL.Path)
		}
		body := "<caps/>"
		if r.URL.Query().Get("t") != "caps" {
			searches.Add(1)
			body = "<rss><channel/></rss>"
		}
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	manager := newznab.NewManager(nil, []config.Indexer{
		{ID: "prowlarr-1", Enabled: true, URL: srv.URL + "/prowlarr/api", Name: "Prowlarr", ProwlarrImport: &config.IndexerImport{QueryLimit: 200, WindowHours: 24}},
		{ID: "other", Enabled: true, URL: srv.URL + "/other/api", Name: "Other"},
		{ID: "addon", Enabled: true, Kind: config.IndexerKindStremio, URL: srv.URL + "/addon/manifest.json"},
	}, newznab.Options{})
	defer manager.Close()
	search := seerrcatalog.New(nil, nil)
	search.RequestContext = func(ctx context.Context) (context.Context, error) {
		return core.WithQuotaBudget(ctx, func(_ context.Context, resource, source string, _ int64) error {
			if resource != "hit" || source != "prowlarr-1" {
				t.Errorf("unexpected quota %q for %q", resource, source)
				return core.ErrBudgetExhausted
			}
			return nil
		}), nil
	}
	in := seerrcatalog.SearchInput{Media: seerrcatalog.Media{Type: "movie", Title: "Film", Year: 2020, TMDB: 123, IMDB: "tt1234567"}}
	for _, cacheOnly := range []bool{false, true} {
		parent := t.Context()
		if cacheOnly {
			parent = core.WithCachedIndexerSearch(parent)
		}
		search.Search = func(ctx context.Context, req core.SearchRequest) ([]core.Release, error) {
			if core.CachedIndexerSearch(ctx) != cacheOnly || !pseenv.ProtectedWork(ctx) || !RequiresUHD(ctx) {
				t.Errorf("cacheOnly=%t, protected=%t, UHD=%t", core.CachedIndexerSearch(ctx), pseenv.ProtectedWork(ctx), RequiresUHD(ctx))
			}
			return manager.Search(ctx, req)
		}
		b := cycle{search: search, remaining: 1}
		searches.Store(0)
		_, _ = b.discover(parent, &Job{Request: Request{Is4k: true}}, in, Evidence{}, Evidence{}, 1)
		if (searches.Load() == 0) != cacheOnly {
			t.Fatalf("cache only=%t, Prowlarr searches=%d", cacheOnly, searches.Load())
		}
	}
}
