package collections_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/core"
)

func TestRSSGroupingDatesAndPreviewNoRetention(t *testing.T) {
	var retained atomic.Int32
	e := newEnv(t, withOpts(collections.WithRSSRetain(func(context.Context, core.Title, []core.Release) error { retained.Add(1); return nil })))
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(503)
			return
		}
		item := func(id int, name, date string) string {
			return fmt.Sprintf(`<item><title>%s</title><pubDate>%s</pubDate><newznab:attr name="tmdbid" value="%d"/></item>`, name, date, id)
		}
		body := item(101, "Space.Saga.1977.FRENCH.1080p", "Mon, 30 Nov 2026 10:00:00 GMT")
		if r.URL.Path == "/b" {
			body = item(103, "Time.Car.1985.FRENCH.1080p", "Tue, 01 Dec 2026 10:00:00 GMT") + body
		}
		fmt.Fprintf(w, `<rss xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel>%s</channel></rss>`, body)
	}))
	defer srv.Close()
	sp := spec("Custom feed name", "mixed", []core.CollectionSource{{Kind: "rss", URL: srv.URL + "/a"}, {Kind: "rss", URL: srv.URL + "/b"}})
	sp.Refresh = "hourly"
	sp.Sort = "source"
	p, err := e.svc.Preview(e.ctx, sp, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 2 || p.Items[0].Key != core.MovieKey(103) || p.Items[1].Key != core.MovieKey(101) {
		t.Fatalf("unexpected merged catalogue: %+v; warnings %v", p.Items, p.Warnings)
	}
	if retained.Load() != 0 {
		t.Fatal("preview retained release links")
	}
	created, err := e.svc.CreateSpecDeferred(e.ctx, sp)
	if err != nil {
		t.Fatal(err)
	}
	built, err := e.svc.Rebuild(e.ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if built.ItemCount != 2 || retained.Load() == 0 {
		t.Fatalf("build: %+v retained %d", built, retained.Load())
	}
	if _, ok := e.svc.RSSIndexer(e.ctx, collections.RSSSourceID(srv.URL+"/a")); !ok {
		t.Fatal("active source missing")
	}
	fail.Store(true)
	if _, err = e.svc.Rebuild(e.ctx, created.ID); err == nil {
		t.Fatal("failed feed must not replace last snapshot")
	}
	old, err := e.svc.GetSpec(e.ctx, created.ID)
	if err != nil || old.ItemCount != 2 {
		t.Fatalf("old snapshot lost: %+v %v", old, err)
	}
	old.Enabled = false
	if _, err = e.svc.UpdateSpec(e.ctx, created.ID, *old); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.svc.RSSIndexer(e.ctx, collections.RSSSourceID(srv.URL+"/a")); ok {
		t.Fatal("disabled feed still resolves")
	}
}
func TestRSSURLValidationAndBackgroundOnly(t *testing.T) {
	for _, raw := range []string{"file:///etc/passwd", "ftp://example.org/rss", "https://user:pass@example.org/rss", "https://example.org/rss#fragment"} {
		sp := spec("RSS", "mixed", []core.CollectionSource{{Kind: "rss", URL: raw}})
		sp.Refresh = "hourly"
		if err := collections.Validate(&sp); err == nil || strings.Contains(err.Error(), "user:pass") {
			t.Fatalf("invalid URL accepted/leaked: %v", err)
		}
	}
	sp := spec("RSS", "mixed", []core.CollectionSource{{Kind: "rss", URL: "https://example.org/feed"}})
	sp.Refresh = "live"
	if collections.Validate(&sp) == nil {
		t.Fatal("RSS cannot refresh on viewer requests")
	}
}
