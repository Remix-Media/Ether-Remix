package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"reflect"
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
	policy := egress.DiagnosticPolicy(ctx)
	// Share a completed observation, with its original timestamp, between refusals.
	// The lock also coalesces concurrent failures instead of discarding their IP.
	p.diagnosticMu.Lock()
	defer p.diagnosticMu.Unlock()
	if time.Now().Before(p.diagnosticAfter) && reflect.DeepEqual(policy, p.diagnosticPolicy) {
		return p.diagnosticResult + " [diagnostic précédent]"
	}
	p.diagnosticPolicy = policy
	// Preserve routing values but give diagnostics their own bounded budget: the
	// failed playback may already have cancelled its request context.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	reasons := make([]string, 0, 2)
	for _, endpoint := range []string{strings.TrimRight(p.opts.BaseURL, "/") + "/cdn-cgi/trace", allDebridIPProbe} {
		probeCtx, stop := context.WithTimeout(ctx, 2*time.Second)
		ip, reason := measureAllDebridIP(probeCtx, p.opts.HTTPClient, p.opts.BaseURL, endpoint)
		stop()
		if ip != "" {
			p.diagnosticAfter = time.Now().Add(time.Minute)
			label := "IP de sortie mesurée"
			if strings.HasSuffix(endpoint, "/cdn-cgi/trace") {
				label = "IP vue par le domaine API AllDebrid"
			}
			p.diagnosticResult = fmt.Sprintf("%s %s (route %s, sonde %s)", label, ip, route, time.Now().UTC().Format(time.RFC3339))
			return p.diagnosticResult
		}
		reasons = append(reasons, reason)
	}
	// Failed probes must not suppress all subsequent attempts for a whole minute.
	p.diagnosticAfter = time.Now().Add(5 * time.Second)
	p.diagnosticResult = unknown + " : " + strings.Join(reasons, "; ")
	return p.diagnosticResult
}

func probeAllDebridIP(ctx context.Context, client *http.Client, target, endpoint string) string {
	ip, _ := measureAllDebridIP(ctx, client, target, endpoint)
	return ip
}

func measureAllDebridIP(ctx context.Context, client *http.Client, target, endpoint string) (string, string) {
	ctx = egress.ProbeRoute(egress.WithAllDebrid(ctx), target)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "réponse IP invalide"
	}
	// New request: never forward the AllDebrid key, cookies or source URL.
	req.Header.Set("Accept", "text/plain, application/json")
	c := *client
	c.Jar = nil
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := c.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", "délai de sonde dépassé"
		}
		if errors.Is(err, context.Canceled) {
			return "", "sonde annulée"
		}
		return "", "connexion à la sonde impossible"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Sprintf("sonde HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 513))
	if err != nil || len(body) > 512 {
		return "", "réponse IP invalide"
	}
	raw := strings.TrimSpace(string(body))
	if strings.HasSuffix(req.URL.Path, "/cdn-cgi/trace") {
		raw = ""
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "ip=") {
				raw = strings.TrimSpace(strings.TrimPrefix(line, "ip="))
				break
			}
		}
	}
	if strings.HasPrefix(raw, "{") {
		var value struct {
			IP string `json:"ip"`
		}
		if json.Unmarshal(body, &value) != nil {
			return "", "réponse IP invalide"
		}
		raw = value.IP
	}
	ip, err := netip.ParseAddr(raw)
	if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return "", "réponse IP invalide"
	}
	return ip.Unmap().String(), ""
}
