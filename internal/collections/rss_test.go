package collections_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/config"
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

func TestRSSProxySealedPreviewRefreshAndRetainedRoute(t *testing.T) {
	sealer, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var retainedID string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Proxy-Authorization") == "" {
			t.Error("proxy auth missing")
		}
		if r.URL.Path == "/file.nzb" {
			fmt.Fprint(w, `<nzb xmlns="http://www.newzbin.com/DTD/2003/nzb"><file poster="fixture" date="1" subject="fixture"><groups><group>alt.test</group></groups><segments><segment bytes="10" number="1">fixture@example.test</segment></segments></file></nzb>`)
			return
		}
		fmt.Fprint(w, `<rss xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel><item><title>Space.Saga.1977.FRENCH.1080p</title><newznab:attr name="tmdbid" value="101"/></item></channel></rss>`)
	}))
	defer proxy.Close()
	e := newEnv(t, withOpts(collections.WithSealer(sealer), collections.WithRSSRetain(func(ctx context.Context, title core.Title, rs []core.Release) error {
		if len(rs) > 0 {
			retainedID = rs[0].IndexerID
		}
		return nil
	})))
	sp := spec("Proxy feed", "movie", []core.CollectionSource{{Kind: "rss", URL: "http://93.184.216.34/feed?apikey=fixture-key", RSSProxy: &core.RSSProxy{Mode: "proxy", URL: proxy.URL, Auth: "user:fixture-secret"}}})
	sp.Refresh = "hourly"
	created, err := e.svc.CreateSpecDeferred(e.ctx, sp)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(created)
	for _, secret := range []string{proxy.URL, "fixture-secret", "fixture-key"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("plaintext source credentials returned")
		}
	}
	stored, err := e.svc.GetSpec(e.ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !config.IsSealed(stored.Sources[0].RSSProxy.URL) || !config.IsSealed(stored.Sources[0].RSSProxy.Auth) {
		t.Fatal("proxy not sealed")
	}
	preview, err := e.svc.Preview(e.ctx, *stored, 20)
	if err != nil || len(preview.Items) != 1 {
		t.Fatalf("saved preview failed: %v", err)
	}
	if _, err = e.svc.Rebuild(e.ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if retainedID == "" {
		t.Fatal("no retained origin")
	}
	client := e.svc.RSSClient(e.ctx, retainedID)
	if client == nil {
		t.Fatal("retained origin unavailable")
	}
	if _, err = client.FetchNZB(e.ctx, core.Release{ID: "fixture", IndexerID: retainedID, Name: "Fixture.2024", Protocol: core.ProtocolUsenet, NZBURL: "http://93.184.216.34/file.nzb"}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("proxy calls=%d", calls.Load())
	}
	// A rename keeps sealed credentials usable; changing the route revokes old links.
	stored.Name = "Renamed"
	saved, err := e.svc.UpdateSpec(e.ctx, stored.ID, *stored)
	if err != nil {
		t.Fatal(err)
	}
	if e.svc.RSSClient(e.ctx, retainedID) == nil {
		t.Fatal("rename revoked route")
	}
	saved.Sources[0].RSSProxy = &core.RSSProxy{Mode: "direct"}
	if _, err = e.svc.UpdateSpec(e.ctx, saved.ID, *saved); err != nil {
		t.Fatal(err)
	}
	if e.svc.RSSClient(e.ctx, retainedID) != nil {
		t.Fatal("changed route reused old references")
	}
	// A saved password cannot be silently sent to a different proxy destination.
	stored.Sources[0].RSSProxy.URL = "http://other.example:8888"
	if _, err = e.svc.UpdateSpec(e.ctx, stored.ID, *stored); err == nil {
		t.Fatal("moved credential accepted")
	}
}
