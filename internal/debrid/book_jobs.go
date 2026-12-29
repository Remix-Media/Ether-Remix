package debrid

import (
	"context"
	"crypto/rand"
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
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("debrid", 11, `ALTER TABLE libnup_submissions ADD COLUMN book_token TEXT NOT NULL DEFAULT '';`)
}

var errBookAccountPaused = errors.New("book provider paused without an existing reservation")

// BookJob is stored in the private request table. Never persist URLs or reuse
// remote identifiers after a provider account change.
type BookJob struct {
	Account, ID, Protocol, SourceKey, InfoHash string
	Token                                      string `json:",omitempty"`
	Refused                                    bool   `json:",omitempty"`
}

type bookReserve func(context.Context, []*entry, *entry, string, libnupPlayback, func(*sql.Tx, string, bool) (string, error)) (*entry, string, error)

// SubmitBook stores the account and source on the request before any POST.
// A concurrent confirmation reuses the remote ID or waits for reconciliation.
// If the POST was never attempted or was explicitly refused, persist Refused
// on the existing request with a nil transaction before releasing its claim.
func (s *Service) SubmitBook(ctx context.Context, protocol string, size int64, data []byte, prepare func(*sql.Tx, BookJob) error) (BookJob, error) {
	return s.submitBook(ctx, protocol, size, data, prepare, s.reserveLibnup)
}

func (s *Service) submitBook(ctx context.Context, protocol string, size int64, data []byte, prepare func(*sql.Tx, BookJob) error, reserveClaim bookReserve) (BookJob, error) {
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
	var unavailable, full error
	var fullJob BookJob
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
		reserve := func(hasSpace bool) (*entry, string, error) {
			if !s.libnupMaintenance.TryLock() {
				return nil, "", core.ErrDownloadRefused
			}
			defer s.libnupMaintenance.Unlock()
			return reserveClaim(ctx, entries, candidate, source, libnupPlayback{}, func(tx *sql.Tx, account string, existing bool) (string, error) {
				b.Account = account
				if !existing && !hasSpace {
					return "", needStorage
				}
				if existing {
					// Keep cleanup from deleting a reused claim between reading
					// its identity and testing the unique key in reserveLibnup.
					var remoteID string
					query := `SELECT book_token,remote_id FROM libnup_submissions WHERE account=? AND source_key=?` + store.ForUpdate(store.DialectOf(s.db))
					if err := tx.QueryRowContext(ctx, query, account, source).Scan(&b.Token, &remoteID); err != nil {
						return "", errors.Join(core.ErrSubmissionUncertain, err)
					}
					// Persist the pin with the receipt. Older versions only know
					// about video retention and respect any nonzero protection.
					if remoteID != "" {
						if _, err := tx.ExecContext(ctx, `UPDATE libnup_jobs SET protected=?
							WHERE account=? AND remote_id=? AND owned=1 AND protected=0`, libnupBookProtection, account, remoteID); err != nil {
							return "", err
						}
					}
				} else {
					b.Token = rand.Text()
				}
				return b.Token, prepare(tx, b)
			})
		}
		e, id, err := reserve(false)
		if err == needStorage {
			provider := candidate.p.(*libnup)
			u, checkErr := provider.user(egress.WithSourceProxy(ctx, provider.cfg.Proxy))
			spaceErr := checkErr
			if checkErr == nil {
				spaceErr = checkStorage(u.Storage.Total, u.Storage.Used, size, int64(provider.cfg.Libnup.FreeSpaceGB)*1000000000)
			}
			// Even a failed /user can race an accepted playback submission.
			// Check the ledger again before pausing this account or trying
			// the next one. Only a successful preflight permits a new add.
			e, id, err = reserve(spaceErr == nil)
			if checkErr != nil {
				s.observe(candidate, checkErr)
			}
			if err == needStorage {
				if errors.Is(spaceErr, ErrStorageFull) {
					fullJob, full = b, spaceErr
				} else {
					unavailable = errors.Join(unavailable, spaceErr)
				}
				continue
			}
		}
		if err != nil && e != nil {
			// The COMMIT reply was lost. An existing job must only be
			// reconciled, never released. A fresh reservation cannot have
			// reached /add yet, so record cleanup against this exact token.
			if id != "" || b.Token == "" {
				return b, errors.Join(core.ErrSubmissionUncertain, err)
			}
			return s.cleanupUnsubmittedBook(ctx, b, prepare, err)
		}
		if errors.Is(err, errBookAccountPaused) {
			unavailable = errors.Join(unavailable, err)
			continue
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
		p := e.p.(*libnup)
		job, err := p.add(egress.WithSourceProxy(ctx, p.cfg.Proxy), protocol, data, "")
		if err != nil {
			// A bare ErrTooLarge is a local payload check, before the POST.
			if err != ErrTooLarge {
				s.observe(e, err)
			}
			if libnupRefused(err) {
				cleaned, cleanupErr := s.cleanupUnsubmittedBook(ctx, b, prepare, err)
				if !errors.Is(err, ErrStorageFull) || errors.Is(cleanupErr, core.ErrSubmissionUncertain) {
					return cleaned, cleanupErr
				}
				// Capacity can change between /user and /add. Only an explicit
				// storage refusal and confirmed cleanup allow another account.
				fullJob, full = BookJob{Protocol: protocol, InfoHash: hash, SourceKey: source}, err
				continue
			}
			return empty, errors.Join(core.ErrSubmissionUncertain, err)
		}
		s.observe(e, nil)
		b.ID = job.ID
		save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return b, s.RecordBookID(save, b)
	}
	// A timeout, pause or invalid reply is not proof of saturation. Never
	// expose ErrStorageFull to the Hydranos handoff in that case.
	if unavailable != nil {
		return empty, errors.Join(core.ErrNotSubmitted, unavailable)
	}
	if full != nil {
		return fullJob, errors.Join(core.ErrNotSubmitted, full)
	}
	return empty, ErrNoProvider
}

// The request may return to review or switch to Hydranos only after cleanup.
// Persist the marker first, so an interrupted cleanup is safe to replay.
func (s *Service) cleanupUnsubmittedBook(ctx context.Context, b BookJob, prepare func(*sql.Tx, BookJob) error, cause error) (BookJob, error) {
	b.Refused = true
	if err := prepare(nil, b); err != nil {
		return b, errors.Join(core.ErrSubmissionUncertain, cause, err)
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.ReleaseRefusedBook(cleanup, b); err != nil {
		return b, errors.Join(core.ErrSubmissionUncertain, cause, err)
	}
	return BookJob{}, errors.Join(core.ErrNotSubmitted, cause)
}

// ReleaseRefusedBook can retry local cleanup after a confirmed non-add. The
// token is unique to this attempt, including across a lost commit response.
func (s *Service) ReleaseRefusedBook(ctx context.Context, b BookJob) error {
	if !b.Refused || b.ID != "" || b.Account == "" || b.SourceKey == "" || b.Token == "" {
		return core.ErrSubmissionUncertain
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM libnup_submissions WHERE account=? AND source_key=? AND book_token=? AND remote_id=''`, b.Account, b.SourceKey, b.Token)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 1 {
		return nil
	}
	var exists int
	err = s.db.QueryRowContext(ctx, `SELECT 1 FROM libnup_submissions WHERE account=? AND source_key=? AND book_token=?`, b.Account, b.SourceKey, b.Token).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return errors.Join(core.ErrSubmissionUncertain, err)
}

// RecordBookID can safely replay a confirmed acknowledgement, never replace it.
func (s *Service) RecordBookID(ctx context.Context, b BookJob) error {
	if b.Refused || b.ID == "" || b.SourceKey == "" || b.Account == "" {
		return core.ErrWrongContent
	}
	res, err := s.db.ExecContext(ctx, `UPDATE libnup_submissions SET remote_id=? WHERE account=? AND source_key=? AND book_token=? AND (remote_id='' OR remote_id=?)`, b.ID, b.Account, b.SourceKey, b.Token, b.ID)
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
	if b.Refused || b.SourceKey == "" || b.Account == "" {
		return b, core.ErrWrongContent
	}
	if err := s.db.QueryRowContext(ctx, `SELECT remote_id FROM libnup_submissions WHERE account=? AND source_key=? AND book_token=?`, b.Account, b.SourceKey, b.Token).Scan(&b.ID); err != nil {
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
			if err := s.db.QueryRowContext(ctx, `SELECT remote_id FROM libnup_submissions WHERE account=? AND source_key=? AND book_token=?`, b.Account, b.SourceKey, b.Token).Scan(&current); err != nil || current == "" {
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
		var file *libnupFile
		for i := range j.Files {
			f := &j.Files[i]
			if BookFile(f.Name, audio) {
				if file != nil {
					return nil, "", 0, core.ErrWrongContent
				}
				file = f
			}
		}
		if file == nil || file.ID == "" || file.Size <= 0 {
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

// Serialize the three writers (Libnup, native fallback and book fallback).
// A check outside this transaction would leave a race after a storage refusal.
func (s *Service) lockTransferSource(ctx context.Context, tx *sql.Tx, source string) error {
	if err := store.LockKey(ctx, store.DialectOf(s.db), tx, "libnup/"+source); err != nil {
		return err
	}
	if s.opts.HydranosBookInUse != nil {
		busy, err := s.opts.HydranosBookInUse(ctx, tx, source)
		if err != nil {
			return err
		}
		if busy {
			return core.ErrDownloadQueued
		}
	}
	return nil
}

// ReserveBookFallback commits the request's source claim before AddBook.
// No remote call runs under the lock. A lost reply leaves that claim intact.
func (s *Service) ReserveBookFallback(ctx context.Context, hash string, prepare func(*sql.Tx, string) error) error {
	if s.db == nil || s.opts.HydranosBookInUse == nil || prepare == nil || normalizeBareHash(hash) == "" {
		return core.ErrDownloadRefused
	}
	source := libnupSourceKey("torrent", hash, nil, "")
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockTransferSource(ctx, tx, source); err != nil {
		return err
	}
	var busy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM libnup_submissions WHERE source_key=?)
		OR EXISTS (SELECT 1 FROM debrid_storage_fallbacks WHERE source_key=? AND (confirmed_until=0 OR confirmed_until>?))`,
		source, source, s.now().Unix()).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return core.ErrDownloadQueued
	}
	if err := prepare(tx, source); err != nil {
		return err
	}
	return tx.Commit()
}
