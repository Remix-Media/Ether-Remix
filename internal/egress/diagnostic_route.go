package egress

import (
	"context"
	"net/http"
	"net/url"
)

type diagnosticPolicyKey struct{}
type diagnosticTargetKey struct{}

// SnapshotRoute keeps an API request and its subsequent diagnostic on the same
// policy even if the owner edits routing while the request is in flight.
func SnapshotRoute(ctx context.Context) context.Context {
	return context.WithValue(ctx, diagnosticPolicyKey{}, Current())
}

func requestPolicy(req *http.Request) Policy {
	if req != nil {
		if p, ok := req.Context().Value(diagnosticPolicyKey{}).(Policy); ok {
			return p
		}
	}
	return Current()
}

// ProbeRoute evaluates bypass rules against the failed API destination, not
// the diagnostic service. The actual probe URL is never changed.
func ProbeRoute(ctx context.Context, target string) context.Context {
	return context.WithValue(ctx, diagnosticTargetKey{}, target)
}

func routingRequest(req *http.Request) *http.Request {
	if req == nil {
		return req
	}
	target, _ := req.Context().Value(diagnosticTargetKey{}).(string)
	if target == "" {
		return req
	}
	u, err := url.Parse(target)
	if err != nil {
		return req
	}
	copy := req.Clone(req.Context())
	copy.URL = u
	return copy
}

// DiagnosticRouteName returns a label, never a proxy address or credentials.
func DiagnosticRouteName(c *http.Client, ctx context.Context, target string) string {
	if _, ok := c.Transport.(*sourceTransport); ok {
		return "proxy du compte"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "indéterminée"
	}
	p := requestPolicy(req)
	if p.MediaFlow.Enabled {
		return "MediaFlow"
	}
	proxy, err := p.selectProxy(req, CapDebrid)
	if err != nil {
		return "proxy indisponible"
	}
	if proxy == nil {
		return "directe"
	}
	if p.Enabled {
		return "proxy global"
	}
	return "proxy d’environnement"
}

// DiagnosticPolicy returns the immutable routing snapshot used by an API call.
func DiagnosticPolicy(ctx context.Context) Policy {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.alldebrid.com", nil)
	return requestPolicy(req)
}
