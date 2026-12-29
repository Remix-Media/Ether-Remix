package debrid

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("debrid", 12, `
CREATE TABLE debrid_storage_fallbacks (
 title_key TEXT PRIMARY KEY, info_hash TEXT NOT NULL UNIQUE, source_key TEXT NOT NULL UNIQUE,
 destination TEXT NOT NULL, attempt TEXT NOT NULL UNIQUE, confirmed_until INTEGER NOT NULL
);`)
}

// A positive storage refusal authorizes only this title and torrent. Never
// store the magnet, a tracker URL or the client's credentials in the receipt.
type fallbackAttempt struct {
	s         *Service
	key, hash string
}

func fallbackTitle(key string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(key))) }

// SubmitStorageFallback reserves the title and hash after checking the VPN
// target and before the network call. An unknown outcome has no expiry.
func SubmitStorageFallback(ctx context.Context, hash, destination string, add func() error) error {
	a, ok := ctx.Value(storageFallback{}).(fallbackAttempt)
	if !ok || a.s.db == nil || hash != a.hash || destination == "" {
		return core.ErrDownloadRefused
	}
	db := a.s.db
	id := rand.Text()
	if err := a.reserve(ctx, destination, id); err != nil {
		return err
	}
	err := add()
	if errors.Is(err, core.ErrSubmissionUncertain) {
		return err
	}
	// A refused POST may try the next slot only when this reservation is
	// gone. Never remove a later attempt for the same title.
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err == nil {
		a.s.confirmFallback(save, id)
		return nil
	}
	removed, clearErr := db.ExecContext(save, "DELETE FROM debrid_storage_fallbacks WHERE attempt=? AND confirmed_until=0", id)
	if clearErr != nil {
		return core.ErrSubmissionUncertain
	}
	if n, clearErr := removed.RowsAffected(); clearErr != nil || n != 1 {
		return core.ErrSubmissionUncertain
	}
	return err
}

// Use the same source lock as Libnup. Another node can win the source
// between a storage refusal and the final VPN check.
func (a fallbackAttempt) reserve(ctx context.Context, destination, id string) error {
	tx, err := a.s.db.BeginTx(ctx, nil)
	if err != nil {
		return errors.Join(core.ErrNotSubmitted, err)
	}
	defer tx.Rollback()
	source := libnupSourceKey("torrent", a.hash, nil, "")
	if err := a.s.lockTransferSource(ctx, tx, source); err != nil {
		return errors.Join(core.ErrNotSubmitted, err)
	}
	title := fallbackTitle(a.key)
	if err := a.s.lockTransferTitle(ctx, tx, title); err != nil {
		if errors.Is(err, errTransferClaimed) {
			return err
		}
		return errors.Join(core.ErrNotSubmitted, err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM debrid_storage_fallbacks WHERE confirmed_until>0 AND confirmed_until<=?", a.s.now().Unix()); err != nil {
		return errors.Join(core.ErrNotSubmitted, err)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO debrid_storage_fallbacks(title_key,info_hash,source_key,destination,attempt,confirmed_until)
		SELECT ?,?,?,?,?,0 WHERE NOT EXISTS (SELECT 1 FROM libnup_submissions WHERE source_key=?)
		ON CONFLICT DO NOTHING`, title, a.hash, source, destination, id, source)
	if err != nil {
		return errors.Join(core.ErrNotSubmitted, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return errors.Join(core.ErrNotSubmitted, err)
	}
	// A conflict can mean another node already submitted. A failed commit
	// can leave a durable reservation. Neither permits a blind retry.
	if n != 1 {
		return core.ErrSubmissionUncertain
	}
	if err := tx.Commit(); err != nil {
		return errors.Join(core.ErrSubmissionUncertain, err)
	}
	return nil
}

func (s *Service) confirmFallback(ctx context.Context, id string) {
	// If this write fails the next playback must reconcile again.
	_, _ = s.db.ExecContext(ctx, "UPDATE debrid_storage_fallbacks SET confirmed_until=? WHERE attempt=? AND confirmed_until=0", s.now().Add(queuedTTL).Unix(), id)
}

// Check the persisted fallback before allowing another submission,
// including a different release or protocol for the same title.
func (s *Service) recoverFallback(ctx context.Context, key, hash string, rel core.Release) ([]byte, error, bool) {
	// A legacy native retry may still use the base32 form of a stored hex hash.
	if len(hash) == 32 {
		if h := normalizeBareHash(hash); h != "" {
			hash, rel.InfoHash = h, h
		}
	}
	var saved, destination, id string
	var until int64
	err := s.db.QueryRowContext(ctx, `SELECT info_hash,destination,attempt,confirmed_until FROM debrid_storage_fallbacks
		WHERE (title_key=? OR info_hash=?) AND (confirmed_until=0 OR confirmed_until>?)
		ORDER BY CASE WHEN info_hash=? THEN 0 ELSE 1 END LIMIT 1`, fallbackTitle(key), hash, s.now().Unix(), hash).Scan(&saved, &destination, &id, &until)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false
	}
	if err != nil {
		return nil, core.ErrSubmissionUncertain, true
	}
	if rel.Protocol == core.ProtocolUsenet {
		// Allow the later torrent stage to follow its own receipt.
		return nil, core.ErrNotSubmitted, true
	}
	for _, e := range s.active() {
		p, ok := e.p.(interface {
			FindStorageFallback(context.Context, string, string) (bool, error)
		})
		if !ok || e.config().Kind != "plugin:remix-torrent" || e.blocked(s.now()) != nil || s.checkMediaPaused(e.config().ID, "") != nil {
			continue
		}
		lookup, cancel := context.WithTimeout(ctx, providerOpTimeout)
		if e.acquire(lookup) != nil {
			cancel()
			break
		}
		found, err := p.FindStorageFallback(lookup, saved, destination)
		e.release()
		cancel()
		if err != nil {
			break
		}
		if !found {
			continue
		}
		if until == 0 {
			s.confirmFallback(ctx, id)
		}
		if !strings.EqualFold(saved, hash) {
			return nil, queuedDownloadError(rel.Name, displayName(e.config()), nil), true
		}
		// Restrict recovery to a native lookup, even on the legacy route.
		if core.QuickSource(ctx) != "torrent" {
			ctx = core.WithQuickSource(ctx, "torrent", nil)
		}
		data, err := s.Acquire(ctx, rel)
		return data, err, true
	}
	if until > 0 {
		return nil, core.ErrDownloadQueued, true
	}
	return nil, core.ErrSubmissionUncertain, true
}
