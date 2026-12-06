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
		if r.URL.Path == "/cdn-cgi/trace" {
			probes++
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
				t.Fatal("credential forwarded to IP probe")
			}
			body = "h=api.alldebrid.com\nip=203.0.113.42\n"
		} else if r.Header.Get("Authorization") != "Bearer fake-secret" {
			t.Fatal("missing API authorization")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	p := newAllDebrid("fake-secret", ProviderOptions{HTTPClient: hc})
	_, err := p.Account(context.Background())
	if !errors.Is(err, ErrTransport) || !strings.Contains(err.Error(), "IP vue par le domaine API AllDebrid 203.0.113.42") || !strings.Contains(err.Error(), "route directe") || strings.Contains(err.Error(), "fake-secret") {
		t.Fatalf("diagnostic: %v", err)
	}
	_, err = p.Account(context.Background())
	if probes != 1 || !strings.Contains(err.Error(), "IP vue par le domaine API AllDebrid 203.0.113.42") || !strings.Contains(err.Error(), "diagnostic précédent") {
		t.Fatalf("throttle lost timestamped observation or probed again: %d %v", probes, err)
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

func TestAllDebridDiagnosticFallbackAfterCancelledPlayback(t *testing.T) {
	calls := 0
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Context().Err() != nil {
			t.Fatal("probe inherited cancelled playback")
		}
		if r.Header.Get("Authorization") != "" {
			t.Fatal("API secret on probe")
		}
		if r.URL.Path == "/cdn-cgi/trace" {
			return nil, errors.New("private proxy password must not appear")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("203.0.113.9")), Header: make(http.Header)}, nil
	})}
	p := newAllDebrid("fake-secret", ProviderOptions{HTTPClient: hc})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := p.refusedIPDiagnostic(ctx)
	if calls != 2 || !strings.Contains(got, "203.0.113.9") {
		t.Fatalf("fallback: %d %s", calls, got)
	}
}

func TestAllDebridDiagnosticFailureReportsSafeCause(t *testing.T) {
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("http://user:private-password@proxy.invalid")
	})}
	p := newAllDebrid("fake-secret", ProviderOptions{HTTPClient: hc})
	got := p.refusedIPDiagnostic(context.Background())
	if !strings.Contains(got, "connexion à la sonde impossible") || strings.Contains(got, "private-password") {
		t.Fatal(got)
	}
}

func TestAllDebridDiagnosticInvalidatesCachedRoute(t *testing.T) {
	previous := egress.Current()
	t.Cleanup(func() { egress.Set(previous) })
	calls := 0
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ip=203.0.113.8\n")), Header: make(http.Header)}, nil
	})}
	p := newAllDebrid("fake-secret", ProviderOptions{HTTPClient: hc})
	egress.Set(egress.Policy{})
	p.refusedIPDiagnostic(egress.SnapshotRoute(context.Background()))
	egress.Set(egress.Policy{Enabled: true, Debrid: true})
	p.refusedIPDiagnostic(egress.SnapshotRoute(context.Background()))
	if calls != 2 {
		t.Fatalf("route change reused IP: %d calls", calls)
	}
}
