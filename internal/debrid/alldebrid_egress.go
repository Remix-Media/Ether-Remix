package debrid

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/egress"
)

// This is an observation of the API route, not proof of the address seen by
// AllDebrid (destination-dependent routing and rotating VPNs can differ).
const allDebridIPProbe = "https://api64.ipify.org"

func (p *allDebrid) refusedIPDiagnostic(ctx context.Context) string {
	route := egress.DiagnosticRouteName(p.opts.HTTPClient, ctx, p.opts.BaseURL)
	unknown := "IP de sortie non mesurée (route " + route + ")"
	// Bound diagnostics during refusal storms; never reuse an old IP as current.
	if !p.diagnosticMu.TryLock() {
		return unknown
	}
	defer p.diagnosticMu.Unlock()
	if time.Now().Before(p.diagnosticAfter) {
		return unknown
	}
	p.diagnosticAfter = time.Now().Add(time.Minute)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ip := probeAllDebridIP(ctx, p.opts.HTTPClient, p.opts.BaseURL, allDebridIPProbe)
	if ip == "" {
		return unknown
	}
	return fmt.Sprintf("IP de sortie mesurée %s (route %s, sonde %s)", ip, route, time.Now().UTC().Format(time.RFC3339))
}

func probeAllDebridIP(ctx context.Context, client *http.Client, target, endpoint string) string {
	ctx = egress.ProbeRoute(egress.WithAllDebrid(ctx), target)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	// New request: never forward the AllDebrid key, cookies or source URL.
	req.Header.Set("Accept", "text/plain, application/json")
	c := *client
	c.Jar = nil
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 513))
	if err != nil || len(body) > 512 {
		return ""
	}
	raw := strings.TrimSpace(string(body))
	if strings.HasPrefix(raw, "{") {
		var value struct {
			IP string `json:"ip"`
		}
		if json.Unmarshal(body, &value) != nil {
			return ""
		}
		raw = value.IP
	}
	ip, err := netip.ParseAddr(raw)
	if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return ""
	}
	return ip.Unmap().String()
}
