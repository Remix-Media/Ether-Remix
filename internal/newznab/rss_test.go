package newznab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
)

func TestRSSExactURLAndMixedLinks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != "/feed?passkey=fake-test-only" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		w.Write([]byte(`<rss><channel>
  <item><title>Film.2024.FRENCH.1080p</title><link>https://site.example/details/1</link><enclosure url="https://site.example/download/1" type="application/x-nzb"/><pubDate>Tue, 01 Dec 2026 10:00:00 GMT</pubDate></item>
  <item><title>Series.S01E02.FRENCH.1080p</title><enclosure url="https://site.example/2.torrent" type="application/x-bittorrent"/></item>
  <item><title>Other.2024</title><link>https://site.example/details/3</link></item>
  </channel></rss>`))
	}))
	defer srv.Close()
	c := New(config.Indexer{ID: "rss:test", Name: "Fixture", URL: srv.URL + "/feed?passkey=fake-test-only", Enabled: true}, nil, Options{})
	rs, err := c.ReadRSS(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 3 || rs[0].NZBURL != "https://site.example/download/1" || rs[0].Protocol != core.ProtocolUsenet || rs[1].Protocol != core.ProtocolTorrent || rs[2].NZBURL != "" {
		t.Fatalf("unexpected releases: %+v", rs)
	}
	for _, r := range rs {
		if r.IndexerID != "rss:test" {
			t.Fatal("unbound release")
		}
	}
}
func TestRSSFailuresDoNotExposeURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`<html>login required</html>`)) }))
	defer srv.Close()
	c := New(config.Indexer{URL: srv.URL + "?key=fake-test-secret", Enabled: true}, nil, Options{})
	_, err := c.ReadRSS(context.Background())
	if err == nil || strings.Contains(err.Error(), "fake-test-secret") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("unsafe failure: %v", err)
	}
}
