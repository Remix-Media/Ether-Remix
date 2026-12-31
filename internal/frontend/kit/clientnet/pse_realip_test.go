package clientnet

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestRealIPNamingTrustedProxy(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16"), netip.MustParsePrefix("172.64.0.0/13")}
	const client, edge = "203.0.113.7", "172.71.232.42"
	for _, tc := range []struct {
		name, xff, realIP, cf, want string
	}{
		{"Cloudflare then Traefik", client + ", " + edge, edge, client, client},
		{"forged prefix", "192.168.1.5, " + client + ", " + edge, edge, client, client},
		{"other public client", client, "198.51.100.9", "", ""},
		{"Cloudflare names another client", client + ", " + edge, edge, "198.51.100.9", ""},
		{"not confirmed by Cloudflare", client, edge, "", ""},
		{"forged home address", "192.168.1.5", edge, "192.168.1.5", ""},
		{"forged home address, public client", "192.168.1.5", client, "", ""},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "172.18.0.5:1"
		r.Header.Set("X-Forwarded-For", tc.xff)
		r.Header.Set("X-Real-IP", tc.realIP)
		if tc.cf != "" {
			r.Header.Set("CF-Connecting-IP", tc.cf)
		}
		for reader, read := range map[string]func(*http.Request, ...netip.Prefix) (netip.Addr, bool){"ClientNet": ClientNet, "LocalClientNet": LocalClientNet} {
			ip, local := read(r, trusted...)
			if got := ip.IsValid(); got != (tc.want != "") || got && ip.String() != tc.want {
				t.Errorf("%s, %s: client %v, want %q", tc.name, reader, ip, tc.want)
			}
			if local {
				t.Errorf("%s, %s: counted as local", tc.name, reader)
			}
		}
	}
}
