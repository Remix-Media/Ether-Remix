package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/egress"
)

func TestAllDebridUnlockUsesLiveGlobalProxy(t *testing.T) {
	previous := egress.Current()
	t.Cleanup(func() { egress.Set(previous) })
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Host != "api.alldebrid.invalid" || r.URL.Path != "/v4/link/unlock" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer fake-test-key" {
			t.Error("missing provider authorization")
		}
		io.WriteString(w, `{"status":"success","data":{"link":"https://cdn.invalid/video"}}`)
	}))
	defer proxy.Close()
	// Existing provider clients must adopt the setting without a restart.
	p := newAllDebrid("fake-test-key", ProviderOptions{BaseURL: "http://api.alldebrid.invalid"})
	egress.Use(config.Outbound{Enabled: true, URL: proxy.URL, Debrid: true}, nil)
	_, err := p.request(context.Background(), apiRequest{method: http.MethodPost, path: "/v4/link/unlock", form: url.Values{"link": {"https://host.invalid/file"}}})
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("global proxy hits=%d, want 1", hits.Load())
	}
}

func TestAllDebridRefusalAndIPUseSameProxy(t *testing.T) {
	previous := egress.Current()
	t.Cleanup(func() { egress.Set(previous) })
	for _, dedicated := range []bool{false, true} {
		t.Run(map[bool]string{false: "global", true: "account"}[dedicated], func(t *testing.T) {
			var hits atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				if r.URL.Host != "api.alldebrid.invalid" {
					t.Errorf("wrong destination: %s", r.URL.Host)
				}
				if r.URL.Path == "/cdn-cgi/trace" {
					if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
						t.Error("secret on trace request")
					}
					io.WriteString(w, "h=api.alldebrid.invalid\nip=203.0.113.72\n")
					return
				}
				w.WriteHeader(502)
				io.WriteString(w, `{"status":"error","error":{"code":"NO_SERVER","message":"Servers are not allowed"}}`)
			}))
			defer proxy.Close()
			egress.Use(config.Outbound{Enabled: true, URL: proxy.URL, Debrid: true}, nil)
			hc := egress.SourceClient(egress.Client(egress.CapDebrid, 0), config.SourceProxy{Enabled: dedicated, URL: proxy.URL})
			defer hc.CloseIdleConnections()
			p := newAllDebrid("test-key", ProviderOptions{BaseURL: "http://api.alldebrid.invalid", HTTPClient: hc})
			_, err := p.request(context.Background(), apiRequest{method: http.MethodGet, path: "/v4/user"})
			if err == nil || !strings.Contains(err.Error(), "IP vue par le domaine API AllDebrid 203.0.113.72") || hits.Load() != 2 {
				t.Fatalf("hits=%d error=%v", hits.Load(), err)
			}
		})
	}
}
