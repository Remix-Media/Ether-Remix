package newznab

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
)

const proxyFeed = `<rss version="2.0"><channel><item><title>Fixture.2024.FRENCH.1080p</title></item></channel></rss>`

func TestRSSProxyRouteAndNoFallback(t *testing.T) {
	var direct, proxied atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct.Add(1); fmt.Fprint(w, proxyFeed) }))
	defer origin.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		if !r.URL.IsAbs() || r.Header.Get("Proxy-Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("user:fixture-password")) {
			t.Error("proxy target or authentication missing")
		}
		if r.URL.Path == "/feed" {
			w.Header().Set("Location", "http://93.184.216.34/next")
			w.WriteHeader(302)
			return
		}
		fmt.Fprint(w, proxyFeed)
	}))
	defer proxy.Close()
	cfg := config.Indexer{ID: "rss:test", URL: "http://93.184.216.34/feed", Enabled: true}
	p := core.RSSProxy{Mode: "proxy", URL: proxy.URL, Auth: "user:fixture-password"}
	if _, err := New(cfg, nil, Options{RSSProxy: p}).ReadRSS(context.Background()); err != nil {
		t.Fatal(err)
	}
	if direct.Load() != 0 || proxied.Load() != 2 {
		t.Fatalf("direct=%d proxy=%d", direct.Load(), proxied.Load())
	}
	privateCfg := cfg
	privateCfg.URL = origin.URL
	if _, err := New(privateCfg, nil, Options{RSSProxy: p}).ReadRSS(context.Background()); err == nil {
		t.Fatal("private target bypassed proxy")
	}
	proxy.Close()
	if _, err := New(cfg, nil, Options{RSSProxy: p}).ReadRSS(context.Background()); err == nil || strings.Contains(err.Error(), "fixture-password") {
		t.Fatal("missing safe proxy error")
	}
	if direct.Load() != 0 {
		t.Fatal("direct fallback")
	}
}

func TestRSSDirectAndInheritedRoutes(t *testing.T) {
	var direct, proxyHits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { direct.Add(1); fmt.Fprint(w, proxyFeed) }))
	defer origin.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { proxyHits.Add(1); fmt.Fprint(w, proxyFeed) }))
	defer proxy.Close()
	u, _ := url.Parse(proxy.URL)
	previous := egress.Current()
	defer egress.Set(previous)
	egress.Set(egress.Policy{Enabled: true, Indexers: true, Proxy: u})
	cfg := config.Indexer{ID: "rss:test", URL: origin.URL, Enabled: true}
	for _, mode := range []string{"", "direct"} {
		cfg.URL = "http://93.184.216.34/feed"
		if mode == "direct" {
			cfg.URL = origin.URL
		}
		if _, err := New(cfg, nil, Options{RSSProxy: core.RSSProxy{Mode: mode}}).ReadRSS(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if direct.Load() != 1 || proxyHits.Load() != 1 {
		t.Fatalf("direct=%d proxy=%d", direct.Load(), proxyHits.Load())
	}
}

func TestRSSMediaFlowEncryptedAndNoRedirectFallback(t *testing.T) {
	const password = "fixture-password"
	target := "http://93.184.216.34/feed?apikey=fixture-key"
	var hits atomic.Int32
	var redirect atomic.Bool
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/proxy/stream" || r.Header.Get("api_password") != password || strings.Contains(r.URL.String(), "fixture-key") {
			t.Error("unsafe relay request")
		}
		raw, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("token"))
		if err != nil || len(raw) < 32 {
			t.Error("missing encrypted token")
			w.WriteHeader(400)
			return
		}
		block, _ := aes.NewCipher([]byte(password + strings.Repeat(" ", 32-len(password))))
		cipher.NewCBCDecrypter(block, raw[:16]).CryptBlocks(raw[16:], raw[16:])
		plain := raw[16:]
		plain = plain[:len(plain)-int(plain[len(plain)-1])]
		var payload map[string]any
		if json.Unmarshal(plain, &payload) != nil || payload["d"] != target {
			t.Error("wrong encrypted destination")
		}
		if redirect.Load() {
			w.Header().Set("Location", "http://127.0.0.1:1/leak")
			w.WriteHeader(302)
			return
		}
		fmt.Fprint(w, proxyFeed)
	}))
	defer relay.Close()
	cfg := config.Indexer{ID: "rss:test", URL: target, Enabled: true}
	p := core.RSSProxy{Mode: "mediaflow", URL: relay.URL, Auth: password}
	if _, err := New(cfg, nil, Options{RSSProxy: p}).ReadRSS(context.Background()); err != nil {
		t.Fatal(err)
	}
	redirect.Store(true)
	if _, err := New(cfg, nil, Options{RSSProxy: p}).ReadRSS(context.Background()); err == nil {
		t.Fatal("relay redirect accepted")
	}
	cfg.URL = "http://169.254.169.254/private"
	if _, err := New(cfg, nil, Options{RSSProxy: p}).ReadRSS(context.Background()); err == nil {
		t.Fatal("private target accepted")
	}
	if hits.Load() != 2 {
		t.Fatal("private target reached relay")
	}
}

func TestRSSProxyValidation(t *testing.T) {
	for _, p := range []core.RSSProxy{{Mode: "bad"}, {Mode: "proxy"}, {Mode: "proxy", URL: "ftp://example.invalid"}, {Mode: "proxy", URL: "http://user:secret@example.invalid"}, {Mode: "mediaflow", URL: "https://example.invalid"}} {
		if ValidateRSSProxy(p) == nil {
			t.Fatal("invalid proxy accepted")
		}
	}
	for _, mode := range []string{"http", "https", "socks5", "socks5h"} {
		if ValidateRSSProxy(core.RSSProxy{Mode: "proxy", URL: mode + "://proxy.example:1234"}) != nil {
			t.Fatal("valid proxy rejected")
		}
	}
}
