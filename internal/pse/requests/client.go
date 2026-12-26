// Package requests mirrors video requests independently of the Stremio integration.
package requests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

type Config struct {
	Notify, Enabled, Publish, Create, Approved, Keep, VOST, NG, Adopt bool
	Base, Key, Links, Hook                                            string
	Minutes, Minimum, Providers, Hours, Batch                         int
}

func Load() Config {
	read := pseenv.Reader()
	get := func(k string) string { return read("PSE_REQUESTS_" + k) }
	on := func(k string) bool { v := get(k); return v == "on" || v == "1" || v == "true" }
	n := func(k string, d, maxVal int) int {
		v, _ := strconv.Atoi(get(k))
		if v < 1 || v > maxVal {
			return d
		}
		return v
	}
	return Config{Notify: on("NOTIFY"), Enabled: on("ON"), Publish: on("PUBLISH"), Create: on("CREATE"), Approved: on("APPROVED"), Keep: on("KEEP"), VOST: on("VOST"), NG: on("NG"), Adopt: on("ADOPT"), Base: strings.TrimRight(get("URL"), "/"), Key: get("KEY"), Hook: get("HOOK"), Links: get("LINKS"), Minutes: n("MINUTES", 5, 1440), Minimum: n("MIN", 2, 100), Providers: n("PROVIDERS", 1, 100), Hours: n("HOURS", 24, 720), Batch: n("BATCH", 5, 50)}
}
func (c Config) scope() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s/%d/%d/%d", c.Base, c.Key, c.Minimum, c.Providers, c.Hours))))
}

type Link struct {
	Remote int64
	Key    string
}

func (c Config) link(id int64) (Link, bool) {
	var m map[string]Link
	if json.Unmarshal([]byte(c.Links), &m) != nil {
		return Link{}, false
	}
	l, ok := m[strconv.FormatInt(id, 10)]
	for k, v := range m {
		if v.Remote == l.Remote && k != strconv.FormatInt(id, 10) {
			return Link{}, false
		}
	}
	return l, ok && l.Remote > 0
}

type RequestedSeason struct {
	SeasonNumber   int
	Status         int
	EpisodeNumbers []int
}

type Request struct {
	ID, Status      int
	Type, CreatedAt string
	Is4k            bool
	RequestedBy     struct{ ID int64 }
	Media           struct {
		ID, TMDBID       int64
		MediaType        string
		Status, Status4k int
	}
	Seasons []RequestedSeason
}

func (r Request) remoteStatus() int {
	if r.Is4k {
		return r.Media.Status4k
	}
	return r.Media.Status
}
func (r Request) valid() bool {
	return r.ID > 0 && r.RequestedBy.ID > 0 && r.Media.ID > 0 && r.Media.TMDBID > 0 && r.Media.TMDBID < 1000000000 && r.Type == r.Media.MediaType && r.Status >= 1 && r.Status <= 5
}

type Client struct {
	Config
	HTTP   *http.Client
	Actor  int64
	lookup func(context.Context, string) ([]net.IPAddr, error)
}
type cancelPending struct{}
type Failure struct{ Code, Retry int }

func (f Failure) Error() string { return fmt.Sprintf("HTTP %d", f.Code) }

var invalid = errors.New("invalid response")
var unsafe = errors.New("invalid endpoint")

func (c Client) call(ctx context.Context, path string, body, out any) error {
	u, e := url.Parse(c.Base)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") || c.Key == "" || strings.ContainsAny(c.Key, "\r\n") {
		return unsafe
	}
	lookup := c.lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupIPAddr
	}
	ips, e := lookup(ctx, u.Hostname())
	if e != nil || len(ips) == 0 {
		return unsafe
	}
	for _, a := range ips {
		if u.Scheme == "http" && !a.IP.IsPrivate() || !a.IP.IsGlobalUnicast() || a.IP.IsLoopback() || a.IP.IsLinkLocalUnicast() || a.IP.Equal(net.ParseIP("100.100.100.200")) {
			return unsafe
		}
	}
	method := "GET"
	var data []byte
	if _, ok := body.(cancelPending); ok {
		method = "DELETE"
	} else if body != nil {
		method = "POST"
		data, e = json.Marshal(body)
		if e != nil {
			return invalid
		}
	}
	req, e := http.NewRequestWithContext(ctx, method, c.Base+"/api/v1/"+path, bytes.NewReader(data))
	if e != nil {
		return unsafe
	}
	req.Header.Set("X-Api-Key", c.Key)
	req.Header.Set("Content-Type", "application/json")
	if c.Actor > 0 {
		req.Header.Set("X-API-User", strconv.FormatInt(c.Actor, 10))
	}
	h := *c.HTTP
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if net.ParseIP(u.Hostname()) == nil {
		if err := pinEndpoint(&h, req, ips); err != nil {
			return unsafe
		}
		defer h.CloseIdleConnections()
	}
	resp, e := h.Do(req)
	if e != nil {
		return errors.New("connection failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		retry, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		if t, err := http.ParseTime(resp.Header.Get("Retry-After")); err == nil {
			retry = int(time.Until(t).Seconds()) + 1
		}
		return Failure{resp.StatusCode, min(max(0, retry), 86400)}
	}
	if method == "DELETE" && resp.StatusCode == 204 {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if e != nil || len(b) > 4<<20 || json.Unmarshal(b, out) != nil {
		return invalid
	}
	return nil
}

// Select the configured route using the original hostname, then connect
// only to validated addresses. Never bypass a proxy to enforce pinning.
func pinEndpoint(h *http.Client, req *http.Request, ips []net.IPAddr) error {
	transport := h.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	base, ok := transport.(*http.Transport)
	if !ok {
		return unsafe
	}
	tr := base.Clone()
	h.Transport = tr
	if tr.Proxy != nil {
		proxy, err := tr.Proxy(req)
		if err != nil {
			return err
		}
		tr.Proxy = nil
		if proxy != nil {
			// HTTP forward proxies can resolve Host independently. Require
			// CONNECT for names and address the tunnel by IP, retaining SNI.
			if req.URL.Scheme != "https" {
				return unsafe
			}
			tr.Proxy = http.ProxyURL(proxy)
			if tr.TLSClientConfig == nil {
				tr.TLSClientConfig = &tls.Config{}
			}
			// HTTPS proxies have their own certificate, distinct from the
			// origin certificate checked after CONNECT.
			if proxy.Scheme == "https" && tr.DialTLSContext == nil && tr.DialTLS == nil {
				outer := tr.TLSClientConfig.Clone()
				outer.ServerName = proxy.Hostname()
				outer.NextProtos = []string{"http/1.1"}
				dial := tr.DialContext
				if dial == nil {
					dial = (&net.Dialer{}).DialContext
				}
				tr.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
					raw, err := dial(ctx, network, addr)
					if err != nil {
						return nil, err
					}
					return tls.Client(raw, outer), nil
				}
			}
			tr.TLSClientConfig.ServerName = req.URL.Hostname()
			port := req.URL.Port()
			if port == "" {
				port = "443"
			}
			req.URL.Host = net.JoinHostPort(ips[0].IP.String(), port)
			return nil
		}
	}
	dial := tr.DialContext
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	tr.DialTLS = nil
	tr.DialTLSContext = nil
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		for i, ip := range ips {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// A stalled address must not consume the whole connection budget.
			attempt := ctx
			var cancel context.CancelFunc
			if left := len(ips) - i; left > 1 {
				budget := 2 * time.Second
				if deadline, ok := ctx.Deadline(); ok {
					budget = min(budget, time.Until(deadline)/time.Duration(left))
				}
				attempt, cancel = context.WithTimeout(ctx, budget)
			}
			var conn net.Conn
			conn, err = dial(attempt, network, net.JoinHostPort(ip.IP.String(), port))
			if cancel != nil {
				cancel()
			}
			if err == nil {
				return conn, nil
			}
		}
		return nil, err
	}
	return nil
}

type Account struct {
	DisplayName string
	ID          int64
	Permissions int64
	Disabled    bool
}

func (c Client) me(ctx context.Context) (Account, error) {
	var a Account
	e := c.call(ctx, "auth/me", nil, &a)
	if e == nil && (a.ID <= 0 || a.Disabled) {
		e = invalid
	}
	return a, e
}

type Info struct {
	Server, Version string
	Users           []int64
}

var version = regexp.MustCompile("^[a-zA-Z0-9._+-]{1,64}$")

func (c Client) probe(ctx context.Context) (Info, error) {
	var i Info
	if e := c.call(ctx, "status?checkUpdateAvailable=false", nil, &i); e != nil {
		return Info{}, e
	}
	if !version.MatchString(i.Version) {
		return Info{}, invalid
	}
	i.Users = nil
	a, e := c.me(ctx)
	if e != nil {
		return Info{}, e
	}
	test := c
	test.Actor = a.ID
	if actor, err := test.me(ctx); err == nil && actor.ID == a.ID {
		i.Server = "Seerr"
	} else if f, ok := err.(Failure); ok && f.Code == 400 {
		i.Server = "SeerrNG"
	} else {
		return Info{}, invalid
	}
	users, err := c.requesters(ctx)
	if err != nil {
		return Info{}, err
	}
	for _, u := range users {
		i.Users = append(i.Users, u.ID)
	}
	return i, nil
}
func (c Client) requesters(ctx context.Context) ([]requesterOption, error) {
	out := []requesterOption{}
	for skip := 0; skip < 10000; {
		var p struct {
			Results  []Account
			PageInfo struct{ Results int }
		}
		if e := c.call(ctx, fmt.Sprintf("user?take=50&skip=%d", skip), nil, &p); e != nil {
			return nil, e
		}
		for _, u := range p.Results {
			if !u.Disabled && u.ID > 0 {
				out = append(out, requesterOption{Requester{u.ID, c.Config.dispatchScope()}, displayName(u.DisplayName)})
			}
		}
		skip += len(p.Results)
		if skip >= p.PageInfo.Results {
			break
		}
		if len(p.Results) == 0 {
			return nil, invalid
		}
	}
	return out, nil
}
func (c Client) list(ctx context.Context) ([]Request, error) {
	seen := map[int]bool{}
	var rows []Request
	total := -1
	for {
		var page struct {
			PageInfo *struct{ Results *int }
			Results  []Request
		}
		if e := c.call(ctx, fmt.Sprintf("request?take=50&skip=%d", len(seen)), nil, &page); e != nil {
			return nil, e
		}
		if page.PageInfo == nil || page.PageInfo.Results == nil || page.Results == nil {
			return nil, invalid
		}
		n := *page.PageInfo.Results
		if (total >= 0 && n != total) || n > 50000 || n < 0 || len(page.Results) > 50 {
			return nil, invalid
		}
		total = n
		for _, r := range page.Results {
			if r.ID < 1 || seen[r.ID] {
				return nil, invalid
			}
			seen[r.ID] = true
			if r.Type != "movie" && r.Type != "tv" {
				if r.Type == "" {
					return nil, invalid
				}
				continue
			}
			if !r.valid() {
				return nil, invalid
			}
			rows = append(rows, r)
		}
		if len(seen) == total {
			return rows, nil
		}
		if len(seen) > total || len(page.Results) == 0 {
			return nil, invalid
		}
	}
}
