package newznab

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/safefetch"
)

var errRSSProxy = errors.New("RSS proxy unavailable or invalid; direct fallback is disabled")

// ValidateRSSProxy never includes addresses or credentials in its errors.
func ValidateRSSProxy(p core.RSSProxy) error {
	switch p.Mode {
	case "", "direct":
		return nil
	case "proxy", "mediaflow":
	default:
		return errRSSProxy
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errRSSProxy
	}
	if p.Mode == "mediaflow" {
		if (u.Scheme != "http" && u.Scheme != "https") || p.Auth == "" {
			return errRSSProxy
		}
	} else {
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return errRSSProxy
		}
		if u.Path != "" && u.Path != "/" {
			return errRSSProxy
		}
	}
	return nil
}

func rssProxyClient(p core.RSSProxy) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	if p.Mode == "proxy" {
		u, _ := url.Parse(p.URL)
		if p.Auth != "" {
			user, pass, _ := strings.Cut(p.Auth, ":")
			u.User = url.UserPassword(user, pass)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	// Feed clients are short-lived; don't leave an idle pool per refresh.
	tr.DisableKeepAlives = true
	return &http.Client{Transport: tr, Timeout: 30 * time.Second}
}

func (c *Client) send(client *http.Client, req *http.Request, id config.Identity, kind string) (*http.Response, bool, error) {
	if c.rssProxyErr != nil {
		return nil, false, errRSSProxy
	}
	if c.rssProxy.Mode == "mediaflow" {
		// The explicitly configured relay is trusted; feed destinations must be public.
		// Relay redirects never escape onto the caller's direct connection.
		if (&safefetch.Guard{}).ValidatePublicURL(req.Context(), req.URL.String()) != nil {
			return nil, false, errRSSProxy
		}
		routed, err := egress.MediaFlowRequest(req, c.rssProxy.URL, c.rssProxy.Auth)
		if err != nil {
			return nil, false, errRSSProxy
		}
		relay := egress.MediaFlowRelayClient(client.Timeout)
		defer relay.CloseIdleConnections()
		resp, sent, err := c.budgetedDo(relay, routed, kind)
		if err != nil {
			return nil, sent, errRSSProxy
		}
		return resp, sent, nil
	}
	resp, sent, err := c.sendWithIdentity(client, req, id, kind)
	if err != nil && c.rssProxy.Mode != "" {
		return nil, sent, errRSSProxy
	}
	return resp, sent, err
}
