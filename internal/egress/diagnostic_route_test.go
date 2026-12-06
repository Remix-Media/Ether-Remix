package egress

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
)

func TestDiagnosticRetainsAPIBypassAndPolicySnapshot(t *testing.T) {
	previous := Current()
	t.Cleanup(func() { Set(previous) })
	proxy, _ := url.Parse("http://proxy.invalid:8888")
	for _, bypassAPI := range []bool{false, true} {
		bypass := []string{"probe.invalid"}
		if bypassAPI {
			bypass = []string{"api.alldebrid.com"}
		}
		Set(Policy{Enabled: true, Proxy: proxy, Debrid: true, Bypass: bypass})
		ctx := ProbeRoute(SnapshotRoute(context.Background()), "https://api.alldebrid.com/v4/user")
		Set(Policy{})
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://probe.invalid", nil)
		got, err := ProxyFunc(CapDebrid)(req)
		if err != nil || (got == nil) != bypassAPI {
			t.Fatalf("API bypass=%v got %v %v", bypassAPI, got, err)
		}
	}
}

func TestDiagnosticMediaFlowSnapshotAndAccountPriority(t *testing.T) {
	previous := Current()
	t.Cleanup(func() { Set(previous) })
	for _, account := range []bool{false, true} {
		relayHits, proxyHits := 0, 0
		relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			relayHits++
			data := decodeMediaFlow(t, r.URL.Query().Get("token"), "test-password")
			if data["d"] != "http://probe.invalid" {
				t.Error("probe destination lost")
			}
			if r.Header.Get("Authorization") != "" {
				t.Error("API auth leaked")
			}
			io.WriteString(w, "203.0.113.42")
		}))
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { proxyHits++; io.WriteString(w, "203.0.113.43") }))
		Set(Policy{MediaFlow: config.MediaFlow{Enabled: true, URL: relay.URL, Password: "test-password"}})
		ctx := ProbeRoute(WithAllDebrid(SnapshotRoute(context.Background())), "https://api.alldebrid.com")
		c := SourceClient(Client(CapDebrid, time.Second), config.SourceProxy{Enabled: account, URL: proxy.URL})
		Set(Policy{})
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://probe.invalid", nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		c.CloseIdleConnections()
		if account && (proxyHits != 1 || relayHits != 0) || !account && (relayHits != 1 || proxyHits != 0) {
			t.Fatalf("account=%v relay=%d proxy=%d", account, relayHits, proxyHits)
		}
		proxy.Close()
		relay.Close()
	}
}
