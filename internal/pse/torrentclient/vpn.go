package torrentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/braedonsaunders/ether/internal/core"
)

func supportsEngine(v string) bool {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return false
	}
	major, e1 := strconv.ParseUint(parts[0], 10, 16)
	minor, e2 := strconv.ParseUint(parts[1], 10, 16)
	_, e3 := strconv.ParseUint(parts[2], 10, 16)
	return e1 == nil && e2 == nil && e3 == nil && (major > 4 || major == 4 && minor >= 10)
}

func (q *QBittorrent) hydranosGet(ctx context.Context, route string, v any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimSuffix(q.base.String(), "/")+route, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", q.key)
	res, err := q.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return core.ErrDownloadRefused
	}
	const limit = 1 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(body) > limit {
		return core.ErrDownloadRefused
	}
	return json.Unmarshal(body, v)
}

// Verify both the category and its single bound engine before uploading.
// Hydranos can otherwise silently use its direct default engine.
func (q *QBittorrent) VerifyTarget(ctx context.Context, category, engine string) error {
	if !q.hydranos || q.key == "" || category == "" || engine == "" {
		return core.ErrDownloadRefused
	}
	// Older shims silently ignore the engine field, leaving the category
	// free to redirect the upload after the preflight check.
	var status struct{ Version string }
	if q.hydranosGet(ctx, "/api/status", &status) != nil || !supportsEngine(status.Version) {
		return core.ErrDownloadRefused
	}
	var cats []struct {
		Name    string
		Targets []string
	}
	var engines []struct {
		ID        string
		Interface string `json:"bind_interface"`
		Listening bool
	}
	if q.hydranosGet(ctx, "/api/categories", &cats) != nil || q.hydranosGet(ctx, "/api/engines", &engines) != nil {
		return core.ErrDownloadRefused
	}
	for _, c := range cats {
		if c.Name != category || len(c.Targets) != 1 || c.Targets[0] != engine {
			continue
		}
		for _, e := range engines {
			if e.ID == engine && e.Listening && engine == "VPN1" && e.Interface == "hgvpn1" {
				return nil
			}
		}
	}
	return core.ErrDownloadRefused
}

// VerifyTransfer checks the current routing rules and the actual transfer.
// The qBittorrent view can hide a second copy on another engine.
func (q *QBittorrent) VerifyTransfer(ctx context.Context, t Torrent, category, engine string) error {
	if err := q.VerifyTarget(ctx, category, engine); err != nil {
		return err
	}
	return q.verifyCopy(ctx, t, category, engine)
}

func (q *QBittorrent) verifyCopy(ctx context.Context, t Torrent, category, engine string) error {
	hash := normHash(t.Hash)
	if !validHash(hash) || t.Category != category {
		return core.ErrDownloadRefused
	}
	// Hydranos exposes all local copies on the native limits endpoint.
	// An engine filter would hide a direct copy with the same hash.
	var result struct {
		Hash   string `json:"info_hash"`
		Copies []struct{ Engine string }
	}
	if q.hydranosGet(ctx, "/api/torrents/"+hash+"/limits", &result) != nil ||
		!strings.EqualFold(result.Hash, hash) || len(result.Copies) != 1 || result.Copies[0].Engine != engine {
		return core.ErrDownloadRefused
	}
	return nil
}

// An "Ok." may also mean that another client added this hash in the
// meantime. Keep the receipt if the chosen copy cannot yet be confirmed.
func (q *QBittorrent) confirmGuardedAdd(ctx context.Context, hash, category, engine string) error {
	t, err := q.Get(ctx, hash)
	if err != nil || t == nil || q.verifyCopy(ctx, *t, category, engine) != nil {
		return core.ErrSubmissionUncertain
	}
	return nil
}

func (q *QBittorrent) AddBook(ctx context.Context, data []byte, category, engine, hash string) error {
	if !validHash(normHash(hash)) {
		return core.ErrDownloadRefused
	}
	if err := q.VerifyTarget(ctx, category, engine); err != nil {
		return err
	}
	t, err := q.Get(ctx, hash)
	if err != nil {
		return errors.Join(core.ErrNotSubmitted, err)
	}
	if t != nil {
		return q.verifyCopy(ctx, *t, category, engine)
	}
	if err := q.addGuarded(ctx, url.Values{"category": {category}, "engine": {engine}}, data); err != nil {
		return err
	}
	return q.confirmGuardedAdd(ctx, hash, category, engine)
}

// Hydranos 4.10 requires multipart even for a magnet. Both forms carry
// the explicit engine in the same request as the category and payload.
func (q *QBittorrent) addGuarded(ctx context.Context, form url.Values, data []byte) error {
	if !q.hydranos || form.Get("engine") != "VPN1" || form.Get("category") == "" || (len(data) == 0) == (form.Get("urls") == "") {
		return core.ErrDownloadRefused
	}
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	for k := range form {
		if err := m.WriteField(k, form.Get(k)); err != nil {
			return err
		}
	}
	if len(data) > 0 {
		part, err := m.CreateFormFile("torrents", "book.torrent")
		if err != nil {
			return err
		}
		if _, err = part.Write(data); err != nil {
			return err
		}
	}
	if err := m.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", q.endpoint("torrents/add"), &buf)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", q.key)
	req.Header.Set("Content-Type", m.FormDataContentType())
	q.origin(req)
	// A cancelled dial cannot have sent the multipart body. Once a connection
	// was obtained (including a redirect), keep the receipt on every error.
	// An uninstrumented transport gives us no proof either way.
	var dialing, connected atomic.Bool
	trace := &httptrace.ClientTrace{
		GetConn: func(string) { dialing.Store(true) },
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	}
	req = req.WithContext(httptrace.WithClientTrace(ctx, trace))
	if err := ctx.Err(); err != nil {
		return errors.Join(core.ErrNotSubmitted, err)
	}
	res, err := q.hc.Do(req)
	if err != nil {
		if dialing.Load() && !connected.Load() && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
			return errors.Join(core.ErrNotSubmitted, err)
		}
		return core.ErrSubmissionUncertain
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 256))
	if res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != http.StatusRequestTimeout {
		return core.ErrDownloadRefused
	}
	if err != nil || res.StatusCode != 200 || !strings.EqualFold(strings.TrimSpace(string(b)), "Ok.") {
		return core.ErrSubmissionUncertain
	}
	return nil
}
