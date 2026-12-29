package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/safefetch"
)

const libnupBase = "https://api.libnup.com/v1"

type libnup struct {
	cfg     config.DebridProvider
	opts    ProviderOptions
	mu      sync.Mutex
	retryAt time.Time
}
type LibnupJob struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Name     string   `json:"name"`
	Size     int64    `json:"size"`
	Status   string   `json:"status"`
	Progress *float64 `json:"progress"`
	Speed    *int64   `json:"speed"`
	ETA      *int64   `json:"eta"`
	Error    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	CreatedAt string       `json:"created_at"`
	Files     []libnupFile `json:"files,omitempty"`
}
type libnupFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	MIME string `json:"mime_type"`
}
type LibnupUser struct {
	Plan struct {
		ID      string `json:"id"`
		Expires string `json:"expires_at"`
	} `json:"plan"`
	Storage struct {
		Used  int64 `json:"used"`
		Total int64 `json:"total"`
	} `json:"storage"`
	Quotas map[string]struct {
		Unlimited bool   `json:"unlimited"`
		Limit     *int64 `json:"limit"`
		Used      int64  `json:"used"`
		Remaining *int64 `json:"remaining"`
		ResetsAt  string `json:"resets_at"`
	} `json:"quotas"`
	Key struct {
		Scope string `json:"scope"`
	} `json:"key"`
}

func newLibnup(cfg config.DebridProvider, opts ProviderOptions) *libnup {
	return &libnup{cfg: cfg, opts: opts.withDefaults(libnupBase)}
}
func (p *libnup) Kind() string { return config.DebridLibnup }

// No redirects for authenticated API requests: keys never follow another origin.
// Mutations are never retried automatically: an interrupted add is ambiguous.
func (p *libnup) request(ctx context.Context, method, endpoint, ctype string, body []byte, out any) error {
	p.mu.Lock()
	wait := p.retryAt.Sub(p.opts.Now())
	p.mu.Unlock()
	if wait > 0 {
		return &rateLimitError{retryAfter: wait}
	}
	target := p.opts.BaseURL + endpoint
	ctx = safefetch.WithTrustedOriginFor(ctx, p.opts.BaseURL, target)
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return ErrTransport
	}
	req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	hc := *p.opts.HTTPClient
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return ErrTransport
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ErrTransport
	}
	if resp.StatusCode == 429 {
		var envelope struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &envelope)
		seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		d := time.Duration(max(1, seconds)) * time.Second
		if at, e := http.ParseTime(resp.Header.Get("Retry-After")); e == nil {
			d = max(time.Second, at.Sub(p.opts.Now()))
		}
		p.mu.Lock()
		p.retryAt = p.opts.Now().Add(d)
		p.mu.Unlock()
		limited := &rateLimitError{retryAfter: d}
		if envelope.Error.Code == "QUOTA_EXCEEDED" {
			return errors.Join(limited, ErrQuotaExceeded)
		}
		if envelope.Error.Code == "QUEUE_FULL" {
			return errors.Join(limited, ErrDownloadLimit)
		}
		return limited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var envelope struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &envelope)
		// Only stable codes are reported, never upstream messages/URLs or raw bodies.
		code := envelope.Error.Code
		if len(code) > 64 || providerCredentialEcho(p.cfg.APIKey, code) || strings.IndexFunc(code, func(r rune) bool { return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') }) >= 0 {
			code = "API_ERROR"
		}
		cause := ErrTransient
		switch resp.StatusCode {
		case 401, 403:
			cause = ErrAuth
		case 404, 410:
			cause = ErrGone
		case 413:
			cause = ErrTooLarge
		case 507:
			cause = ErrQuotaExceeded
		}
		if code == "STORAGE_FULL" && resp.StatusCode == http.StatusInsufficientStorage {
			cause = errors.Join(ErrQuotaExceeded, ErrStorageFull)
		}
		if code == "QUOTA_EXCEEDED" {
			cause = ErrQuotaExceeded
		}
		if code == "QUEUE_FULL" {
			cause = ErrDownloadLimit
		}
		return fmt.Errorf("libnup: %s (HTTP %d): %w", code, resp.StatusCode, cause)
	}
	if out == nil {
		return nil
	}
	if providerCredentialEcho(p.cfg.APIKey, string(raw)) {
		return errProviderCredentialEcho
	}
	if err = json.Unmarshal(raw, out); err != nil {
		return errors.New("libnup: invalid API response")
	}
	return nil
}
func (p *libnup) user(ctx context.Context) (LibnupUser, error) {
	var u LibnupUser
	err := p.request(ctx, "GET", "/user", "", nil, &u)
	return u, err
}
func (p *libnup) Account(ctx context.Context) (Account, error) {
	u, err := p.user(ctx)
	if err != nil {
		return Account{}, err
	}
	expires, _ := time.Parse(time.RFC3339, u.Plan.Expires)
	a := Account{Premium: u.Plan.ID != "" && expires.After(p.opts.Now()), Expires: expires}
	if u.Key.Scope != "full" {
		a.Warning = "Libnup: read-only key; remote downloads require full access"
	}
	return a, nil
}
func (p *libnup) check(ctx context.Context, hashes []string) ([]LibnupJob, error) {
	body, _ := json.Marshal(map[string]any{"hashes": hashes})
	var v struct {
		Results []struct {
			Found bool       `json:"found"`
			Job   *LibnupJob `json:"job"`
		} `json:"results"`
	}
	if err := p.request(ctx, "POST", "/check", "application/json", body, &v); err != nil {
		return nil, err
	}
	out := make([]LibnupJob, len(hashes))
	for i, r := range v.Results {
		if i < len(out) && r.Found && r.Job != nil {
			out[i] = *r.Job
		}
	}
	return out, nil
}

// Availability belongs to this account. Never publish a global cache verdict.
func (p *libnup) CheckCached(context.Context, []string) (map[string]bool, error) {
	return nil, ErrUnsupported
}
func (p *libnup) Find(ctx context.Context, hash string) (string, error) {
	if normalizeBareHash(hash) == "" {
		return "", nil
	}
	jobs, err := p.check(ctx, []string{hash})
	if err != nil {
		return "", err
	}
	return jobs[0].ID, nil
}
func (p *libnup) job(ctx context.Context, id string) (LibnupJob, error) {
	var envelope struct {
		Job LibnupJob `json:"job"`
	}
	err := p.request(ctx, "GET", "/jobs/"+url.PathEscape(id), "", nil, &envelope)
	if err == nil && (envelope.Job.ID == "" || envelope.Job.Status == "") {
		err = errors.New("libnup: job response is missing required fields")
	}
	return envelope.Job, err
}

func validLibnupLink(link string) bool { return len(link) > 0 && len(link) <= 4096 }

func (p *libnup) add(ctx context.Context, protocol string, payload []byte, link string) (LibnupJob, error) {
	var out struct {
		Job LibnupJob `json:"job"`
	}
	endpoint := "/add"
	ctype := "application/json"
	var body []byte
	if len(payload) > 0 {
		limit := 2 << 20
		ext := "torrent"
		ctype = "application/x-bittorrent"
		if protocol == "nzb" {
			limit = 32 << 20
			ext = "nzb"
			ctype = "application/x-nzb"
		}
		if len(payload) > limit {
			return LibnupJob{}, ErrTooLarge
		}
		body = payload
		endpoint += "?filename=release." + ext + "&type=" + protocol
	} else {
		if !validLibnupLink(link) {
			return LibnupJob{}, core.ErrReleaseRejected
		}
		body, _ = json.Marshal(map[string]string{"link": link, "type": protocol})
	}
	err := p.request(ctx, "POST", endpoint, ctype, body, &out)
	if err == nil && out.Job.ID == "" {
		err = errors.New("libnup: add returned no job id")
	}
	return out.Job, err
}
func (p *libnup) acquired(ctx context.Context, id string, choose func([]File) (File, error)) (*Acquired, error) {
	j, err := p.job(ctx, id)
	if err != nil {
		return nil, err
	}
	return p.fromJob(j, choose)
}
func (p *libnup) fromJob(j LibnupJob, choose func([]File) (File, error)) (*Acquired, error) {
	if j.Status == "failed" {
		return nil, core.ErrReleaseRejected
	}
	if j.Status != "completed" {
		return nil, pending(j.ID, core.ErrNotCached)
	}
	files := make([]File, 0, len(j.Files))
	for _, f := range j.Files {
		files = append(files, File{ID: f.ID, Path: f.Path, Size: f.Size, MIMEType: f.MIME})
	}
	if len(files) == 0 {
		return nil, pending(j.ID, core.ErrNotCached)
	}
	f, err := choose(files)
	if err != nil {
		return nil, err
	}
	return &Acquired{TorrentID: j.ID, File: f, Files: files}, nil
}
func (p *libnup) Acquire(ctx context.Context, r AcquireRequest) (*Acquired, error) {
	if !p.cfg.Libnup.Torrent {
		return nil, ErrUnsupported
	}
	id := r.TorrentID
	if id == "" {
		var err error
		id, err = p.Find(ctx, r.InfoHash)
		if err != nil {
			return nil, err
		}
	}
	// Submission with persistence is exclusively through the native source path.
	if id == "" {
		return nil, core.ErrNotCached
	}
	return p.acquired(ctx, id, r.Choose)
}
func (p *libnup) Link(ctx context.Context, h Handle) (DirectLink, error) {
	if h.FileID == "" {
		return DirectLink{}, ErrGone
	}
	var out struct {
		URL     string `json:"url"`
		Size    int64  `json:"size"`
		Expires string `json:"expires_at"`
	}
	// /dl preserves original bytes; /stream can return a prepared representation.
	if err := p.request(ctx, "GET", "/dl/"+url.PathEscape(h.FileID), "", nil, &out); err != nil {
		return DirectLink{}, err
	}
	u, err := url.Parse(out.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return DirectLink{}, ErrGone
	}
	expires, err := time.Parse(time.RFC3339, out.Expires)
	if err != nil || !expires.After(p.opts.Now()) {
		return DirectLink{}, ErrGone
	}
	return DirectLink{URL: out.URL, Size: out.Size, Expires: expires}, nil
}

// Generic uncached-cleanup paths must never delete Libnup account content.
func (p *libnup) Remove(context.Context, string) error { return ErrUnsupported }

// Snapshot the entire account before adding. A reused ID that predates Remix
// remains unowned and can never be removed by its retention policies.
func (p *libnup) jobInventory(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	offset := 0
	for pages := 0; pages < 1000; pages++ {
		var v struct {
			Jobs []LibnupJob `json:"jobs"`
			More bool        `json:"has_more"`
			Next *int        `json:"next_offset"`
		}
		if err := p.request(ctx, "GET", fmt.Sprintf("/jobs?limit=100&offset=%d", offset), "", nil, &v); err != nil {
			return nil, err
		}
		for _, j := range v.Jobs {
			out[j.ID] = true
		}
		if !v.More {
			return out, nil
		}
		if v.Next == nil || *v.Next <= offset {
			return nil, errors.New("libnup: incomplete account inventory")
		}
		offset = *v.Next
	}
	return nil, errors.New("libnup: account inventory exceeds safety limit")
}
