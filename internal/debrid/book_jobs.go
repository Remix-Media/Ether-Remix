package debrid

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// BookJob is stored in the private request table. Never persist URLs or reuse
// remote identifiers after a provider account change.
type BookJob struct{ Account, ID, Protocol string }

func (s *Service) SubmitBook(ctx context.Context, protocol string, size int64, data []byte) (BookJob, error) {
	var empty BookJob
	if s.Config().CachedOnly || pseenv.ProtectedWork(ctx) || (protocol != "torrent" && protocol != "nzb") || size <= 0 || len(data) == 0 {
		return empty, core.ErrDownloadRefused
	}
	for _, e := range s.libnupEntries(protocol) {
		p := e.p.(*libnup)
		if p.cfg.Libnup.AvailableOnly {
			continue
		}
		ctx = egress.WithSourceProxy(ctx, p.cfg.Proxy)
		u, err := p.user(ctx)
		if err != nil {
			return empty, errors.Join(core.ErrNotSubmitted, err)
		}
		if err = checkStorage(u.Storage.Total, u.Storage.Used, size, int64(p.cfg.Libnup.FreeSpaceGB)*1000000000); err != nil {
			return empty, err
		}
		job, err := p.add(ctx, protocol, data, "")
		if err != nil {
			return empty, err
		}
		return BookJob{libnupAccount(p), job.ID, protocol}, nil
	}
	return empty, ErrNoProvider
}

// A single unambiguous file only. Archives and multi-part editions require
// manual review rather than silently reading a sample or the first chapter.
func BookFile(name string, audio bool) bool {
	ext := strings.ToLower(path.Ext(name))
	if !audio {
		return ext == ".epub"
	}
	return ext == ".mp3" || ext == ".m4b" || ext == ".m4a" || ext == ".flac"
}
func (s *Service) OpenBook(ctx context.Context, b BookJob, audio bool) (io.ReadCloser, string, int64, error) {
	for _, e := range s.libnupEntries(b.Protocol) {
		p := e.p.(*libnup)
		if libnupAccount(p) != b.Account {
			continue
		}
		ctx = egress.WithSourceProxy(ctx, p.cfg.Proxy)
		j, err := p.job(ctx, b.ID)
		if err != nil {
			return nil, "", 0, err
		}
		if j.Status == "failed" {
			return nil, "", 0, core.ErrDownloadRefused
		}
		if j.Status != "completed" {
			return nil, "", 0, core.ErrDownloadQueued
		}
		var file libnupFile
		for _, f := range j.Files {
			if BookFile(f.Name, audio) {
				if file.ID != "" {
					return nil, "", 0, core.ErrWrongContent
				}
				file = f
			}
		}
		if file.ID == "" || file.Size <= 0 {
			return nil, "", 0, core.ErrWrongContent
		}
		link, err := p.Link(ctx, Handle{FileID: file.ID})
		if err != nil {
			return nil, "", 0, err
		}
		req, err := http.NewRequestWithContext(ctx, "GET", link.URL, nil)
		if err != nil {
			return nil, "", 0, ErrGone
		}
		hc := *p.opts.HTTPClient
		// Metadata requests keep their short deadline. Only this bounded
		// transfer may run for the duration of a complete audiobook.
		hc.Timeout = 2 * time.Hour
		hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		res, err := hc.Do(req)
		if err != nil {
			return nil, "", 0, ErrTransport
		}
		if res.StatusCode != http.StatusOK || res.ContentLength >= 0 && res.ContentLength != file.Size {
			res.Body.Close()
			return nil, "", 0, ErrGone
		}
		return res.Body, file.Name, file.Size, nil
	}
	return nil, "", 0, ErrNoProvider
}
