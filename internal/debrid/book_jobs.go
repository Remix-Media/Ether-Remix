package debrid

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// BookJob is stored in the private request table. Never persist URLs or reuse
// remote identifiers after a provider account change.
type BookJob struct{ Account, ID, Protocol, SourceKey, InfoHash string }

// SubmitBook stores the account and source on the request before any POST.
// A concurrent confirmation reuses the remote ID or waits for reconciliation.
func (s *Service) SubmitBook(ctx context.Context, protocol string, size int64, data []byte, prepare func(*sql.Tx, BookJob) error) (BookJob, error) {
	var empty BookJob
	if s.db == nil || prepare == nil || s.Config().CachedOnly || pseenv.ProtectedWork(ctx) || (protocol != "torrent" && protocol != "nzb") || size <= 0 || len(data) == 0 {
		return empty, core.ErrDownloadRefused
	}
	var hash string
	if protocol == "torrent" {
		meta, err := newznab.ParseTorrent(data)
		if err != nil {
			return empty, errors.Join(core.ErrNotSubmitted, core.ErrWrongContent)
		}
		hash = meta.InfoHash
	}
	entries := s.libnupEntries(protocol)
	source := libnupSourceKey(protocol, hash, data, "")
	for _, candidate := range entries {
		if candidate.p.(*libnup).cfg.Libnup.AvailableOnly {
			continue
		}
		b := BookJob{Protocol: protocol, InfoHash: hash, SourceKey: source}
		// A storage check is read-only. Do not persist a pending request
		// or a provider reservation while it can still be interrupted.
		// Check for a reusable job first and repeat the lookup under the
		// same source lock after /user, in case another caller won the race.
		needStorage := errors.New("book storage check required")
		reserve := func(storageErr error) (*entry, string, error) {
			if !s.libnupMaintenance.TryLock() {
				return nil, "", core.ErrDownloadRefused
			}
			defer s.libnupMaintenance.Unlock()
			return s.reserveLibnup(ctx, entries, candidate, "", source, "", func(tx *sql.Tx, account string, existing bool) error {
				b.Account = account
				if !existing && storageErr != nil {
					return storageErr
				}
				return prepare(tx, b)
			})
		}
		e, id, err := reserve(needStorage)
		if err == needStorage {
			provider := candidate.p.(*libnup)
			u, checkErr := provider.user(egress.WithSourceProxy(ctx, provider.cfg.Proxy))
			spaceErr := checkErr
			if checkErr == nil {
				spaceErr = checkStorage(u.Storage.Total, u.Storage.Used, size, int64(provider.cfg.Libnup.FreeSpaceGB)*1000000000)
			} else if !errors.Is(checkErr, ErrStorageFull) {
				s.observe(candidate, checkErr)
				return empty, errors.Join(core.ErrNotSubmitted, checkErr)
			}
			// A 507 can race an accepted playback submission just like a
			// successful /user reply. Reconcile locally before applying its
			// account pause. No further Libnup call is made on this failure.
			e, id, err = reserve(spaceErr)
			if checkErr != nil {
				s.observe(candidate, checkErr)
			}
			if errors.Is(err, ErrStorageFull) {
				// The caller needs the validated hash and source to claim
				// the Hydranos fallback without an empty Libnup reservation.
				return b, errors.Join(core.ErrNotSubmitted, err)
			}
		}
		if err != nil {
			if errors.Is(err, core.ErrSubmissionUncertain) {
				return empty, err
			}
			return empty, errors.Join(core.ErrNotSubmitted, err)
		}
		if id != "" {
			b.ID = id
			return b, nil
		}
		release := func(err error) (BookJob, error) {
			return empty, errors.Join(core.ErrNotSubmitted, err, s.releaseLibnup(ctx, b.Account, "", b.SourceKey))
		}
		p := e.p.(*libnup)
		ctx = egress.WithSourceProxy(ctx, p.cfg.Proxy)
		job, err := p.add(ctx, protocol, data, "")
		if err != nil {
			// A bare ErrTooLarge is a local payload check, before the POST.
			if err != ErrTooLarge {
				s.observe(e, err)
			}
			if libnupRefused(err) {
				return release(err)
			}
			return empty, errors.Join(core.ErrSubmissionUncertain, err)
		}
		s.observe(e, nil)
		b.ID = job.ID
		save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return b, s.RecordBookID(save, b)
	}
	return empty, ErrNoProvider
}

// RecordBookID can safely replay a confirmed acknowledgement, never replace it.
func (s *Service) RecordBookID(ctx context.Context, b BookJob) error {
	if b.ID == "" || b.SourceKey == "" || b.Account == "" {
		return core.ErrWrongContent
	}
	res, err := s.db.ExecContext(ctx, `UPDATE libnup_submissions SET remote_id=? WHERE account=? AND source_key=? AND (remote_id='' OR remote_id=?)`, b.ID, b.Account, b.SourceKey, b.ID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return core.ErrSubmissionUncertain
	}
	return nil
}

// RecoverBook is read-only on the provider. Without a recorded NZB job ID
// there is no reliable lookup, so never guess using a filename or timestamp.
func (s *Service) RecoverBook(ctx context.Context, b BookJob) (BookJob, error) {
	if b.SourceKey == "" || b.Account == "" {
		return b, core.ErrWrongContent
	}
	if err := s.db.QueryRowContext(ctx, `SELECT remote_id FROM libnup_submissions WHERE account=? AND source_key=?`, b.Account, b.SourceKey).Scan(&b.ID); err != nil {
		return b, err
	}
	if b.ID != "" {
		return b, nil
	}
	if b.Protocol == "torrent" && normalizeBareHash(b.InfoHash) != "" {
		for _, e := range s.libnupEntries(b.Protocol) {
			p := e.p.(*libnup)
			if libnupAccount(p) != b.Account {
				continue
			}
			if err := e.blocked(s.now()); err != nil {
				return b, err
			}
			id, err := p.Find(egress.WithSourceProxy(ctx, p.cfg.Proxy), b.InfoHash)
			s.observe(e, err)
			if err != nil {
				return b, err
			}
			if id != "" {
				b.ID = id
				return b, s.RecordBookID(ctx, b)
			}
		}
	}
	return b, core.ErrSubmissionUncertain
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
		if b.SourceKey != "" && s.db != nil {
			var current string
			if err := s.db.QueryRowContext(ctx, `SELECT remote_id FROM libnup_submissions WHERE account=? AND source_key=?`, b.Account, b.SourceKey).Scan(&current); err != nil || current == "" {
				return nil, "", 0, core.ErrSubmissionUncertain
			}
			b.ID = current
		}
		if b.ID == "" {
			return nil, "", 0, core.ErrSubmissionUncertain
		}
		if err := e.blocked(s.now()); err != nil {
			return nil, "", 0, err
		}
		j, err := p.job(ctx, b.ID)
		s.observe(e, err)
		if err != nil {
			return nil, "", 0, errors.Join(core.ErrSubmissionUncertain, err)
		}
		if err := s.advanceLibnupID(ctx, p, b.ID, j.ID); err != nil {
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
		if err := e.blocked(s.now()); err != nil {
			return nil, "", 0, err
		}
		link, err := p.Link(ctx, Handle{FileID: file.ID})
		s.observe(e, err)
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
