package debrid

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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
