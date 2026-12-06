package debrid

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/egress"
)

func TestAllDebridRefusalRecordsRouteIPWithoutCredentials(t *testing.T) {
	previous := egress.Current()
	t.Cleanup(func() { egress.Set(previous) })
	egress.Set(egress.Policy{})
	probes := 0
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"status":"error","error":{"code":"NO_SERVER","message":"Servers are not allowed to use this feature"}}`
		if r.URL.Host == "api64.ipify.org" {
			probes++
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
				t.Fatal("credential forwarded to IP probe")
			}
			body = "203.0.113.42"
		} else if r.Header.Get("Authorization") != "Bearer fake-secret" {
			t.Fatal("missing API authorization")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	p := newAllDebrid("fake-secret", ProviderOptions{HTTPClient: hc})
	_, err := p.Account(context.Background())
	if !errors.Is(err, ErrTransport) || !strings.Contains(err.Error(), "IP de sortie mesurée 203.0.113.42") || !strings.Contains(err.Error(), "route directe") || strings.Contains(err.Error(), "fake-secret") {
		t.Fatalf("diagnostic: %v", err)
	}
	_, err = p.Account(context.Background())
	if probes != 1 || !strings.Contains(err.Error(), "IP de sortie non mesurée") {
		t.Fatalf("throttle reused old address or probed again: %d %v", probes, err)
	}
}

func TestAllDebridIPProbeRejectsUnsafeOrUnknownResponses(t *testing.T) {
	for _, body := range []string{"", "127.0.0.1", "192.168.1.1", "fe80::1%eth0", "private-secret", strings.Repeat("a", 513), `{"ip":"not-an-ip"}`} {
		c := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}
		if ip := probeAllDebridIP(context.Background(), c, "https://api.alldebrid.com", allDebridIPProbe); ip != "" {
			t.Fatalf("accepted %q", body)
		}
	}
	c := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ip":"2001:db8::42"}`)), Header: make(http.Header)}, nil
	})}
	if ip := probeAllDebridIP(context.Background(), c, "https://api.alldebrid.com", allDebridIPProbe); ip != "2001:db8::42" {
		t.Fatalf("IPv6 missing: %s", ip)
	}
}

func TestAllDebridIPProbeDoesNotFollowRedirect(t *testing.T) {
	calls := 0
	c := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"http://unexpected.invalid"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}
	if ip := probeAllDebridIP(context.Background(), c, "https://api.alldebrid.com", allDebridIPProbe); ip != "" || calls != 1 {
		t.Fatalf("redirect followed: %s %d", ip, calls)
	}
}
