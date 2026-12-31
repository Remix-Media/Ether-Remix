package clientnet

import (
	"net/http"
	"net/netip"
)

// realIPNamesProxy reports whether X-Real-IP only names the trusted proxy in
// front of the last one, as Traefik does behind Cloudflare. It then says
// nothing about the client. Cloudflare itself has to confirm the client found
// so far, and a private client still needs every header to agree.
func realIPNamesProxy(r *http.Request, client, realIP netip.Addr, trusted []netip.Prefix) bool {
	confirmed := forwardingHops("CF-Connecting-IP", r.Header.Values("CF-Connecting-IP"))
	return len(confirmed) == 1 && confirmed[0] == client && !LAN(client) && isTrustedAddr(realIP, trusted)
}
