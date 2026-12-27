package torrentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/braedonsaunders/ether/internal/core"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
)

// Verify both the category and its single bound engine before uploading.
// Hydranos can otherwise silently use its direct default engine.
func (q *QBittorrent) VerifyTarget(ctx context.Context, category, engine string) error {
	if !q.hydranos || q.key == "" || category == "" || engine == "" {
		return core.ErrDownloadRefused
	}
	get := func(route string, v any) error {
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
		return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(v)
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
	if get("/api/categories", &cats) != nil || get("/api/engines", &engines) != nil {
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
func (q *QBittorrent) AddBook(ctx context.Context, data []byte, category, engine, hash string) error {
	if err := q.VerifyTarget(ctx, category, engine); err != nil {
		return err
	}
	t, err := q.Get(ctx, hash)
	if err != nil {
		return err
	}
	if t != nil {
		if t.Category == category {
			return nil
		}
		return core.ErrDownloadRefused
	}
	var buf bytes.Buffer
	m := multipart.NewWriter(&buf)
	if err := m.WriteField("category", category); err != nil {
		return err
	}
	part, err := m.CreateFormFile("torrents", "book.torrent")
	if err != nil {
		return err
	}
	if _, err = part.Write(data); err != nil {
		return err
	}
	if err = m.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", q.endpoint("torrents/add"), &buf)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", q.key)
	req.Header.Set("Content-Type", m.FormDataContentType())
	q.origin(req)
	res, err := q.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 256))
	if err != nil || res.StatusCode != 200 || !strings.EqualFold(strings.TrimSpace(string(b)), "Ok.") {
		return core.ErrDownloadRefused
	}
	return nil
}
