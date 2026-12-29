package releasedb

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_release_library", 1, `CREATE TABLE pse_release_library (
 title_key INTEGER NOT NULL, release_id TEXT NOT NULL, source_id TEXT NOT NULL, source_signature TEXT NOT NULL,
 payload TEXT NOT NULL, first_seen INTEGER NOT NULL, last_seen INTEGER NOT NULL,
 expires INTEGER NOT NULL, failed INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(title_key,source_id,release_id)); CREATE INDEX pse_release_library_expiry ON pse_release_library(expires);
 CREATE INDEX pse_release_library_retention ON pse_release_library(last_seen);`)
}

const StableReferenceExpiry int64 = 253402300799 // stable source descriptors do not expire by age

// LibraryEnabled remains for callers of the retained-reference API. References
// are now always collected and reused; PSE_INDEXER only controls background searches.
// The legacy PSE_RELEASE_LIBRARY setting is intentionally ignored.
func LibraryEnabled() bool { return true }

// Library keeps encrypted source descriptors, never resolved playback payloads.
// The complete Release preserves provider-specific routing (including verified files).
type Library struct {
	// AlkoChanged invalidates library views only after a search snapshot commits.
	AlkoChanged func()
	Accept      func(context.Context, core.RatingKey, core.Release) (bool, error)
	Store       *Store
	Seal        func(string) (string, error)
	Open        func(string) (string, error)
	Signature   string
	Now         func() time.Time
}

// libraryRetentionEvery espace deux purges des références périmées d'une base.
const libraryRetentionEvery = 10 * time.Minute

// libraryRetentionAt retient, par base, l'heure de la dernière purge.
var libraryRetentionAt sync.Map // *sql.DB -> *atomic.Int64 (secondes Unix)

// retentionDue dit si la purge est due, et la réserve à l'appelant : un seul
// des Save simultanés la fait.
func (l Library) retentionDue(now time.Time) bool {
	v, _ := libraryRetentionAt.LoadOrStore(l.Store.db, new(atomic.Int64))
	at := v.(*atomic.Int64)
	last, n := at.Load(), now.Unix()
	if last != 0 && n >= last && n-last < int64(libraryRetentionEvery/time.Second) {
		return false
	}
	return at.CompareAndSwap(last, n)
}

func (l Library) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}
func (l Library) Save(ctx context.Context, key core.RatingKey, rs []core.Release) error {
	if !LibraryEnabled() || key == 0 {
		return nil
	}
	if epoch, ok := ctx.Value(preselectedEpoch{}).(string); ok {
		// Only the publisher can reselect its original batch.
		return l.saveSelection(ctx, key, rs, &epoch)
	}
	if l.Accept == nil || len(rs) == 0 {
		return l.saveSelection(ctx, key, rs, nil)
	}
	for range 2 {
		epoch, err := selectionEpoch(ctx, l.Store.db)
		if err != nil {
			return err
		}
		if err := l.saveSelection(ctx, key, rs, &epoch); err != errSelectionChanged {
			return err
		}
		// The transaction rolled back. Retry once with the complete input.
	}
	return errSelectionChanged
}

func (l Library) saveSelection(ctx context.Context, key core.RatingKey, rs []core.Release, epoch *string) error {
	// Evaluate before opening a write transaction: selection can read the catalogue.
	selected := make([]core.Release, 0, len(rs))
	for _, r := range rs {
		if l.Accept != nil {
			ok, err := l.Accept(ctx, key, r)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
		}
		selected = append(selected, r)
	}
	rs = selected
	now := l.now()
	tx, err := l.Store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if epoch != nil {
		if err := checkSelectionEpoch(ctx, tx, store.DialectOf(l.Store.db), *epoch); err != nil {
			return err
		}
	}
	// Bound retention even when no maintenance worker is active (au plus une
	// fois par libraryRetentionEvery : le balayage lit toutes les références
	// expirées, il ne doit pas être refait à chaque titre d'une lecture complète).
	if l.retentionDue(now) {
		if _, err = tx.ExecContext(ctx, `DELETE FROM pse_release_library WHERE last_seen<? AND expires<=?`, now.Add(-60*24*time.Hour).Unix(), now.Unix()); err != nil {
			return err
		}
	}
	alkoChanged := false
	for _, r := range rs {
		if releaseparse.ReferenceReason(r) != "" {
			continue
		}
		raw, e := json.Marshal(r)
		if e != nil {
			return e
		}
		sealed, e := l.Seal(string(raw))
		if e != nil {
			return e
		}
		ttl := 24 * time.Hour
		if r.Protocol == core.ProtocolHTTP && r.StreamDebrid == "" {
			ttl = time.Hour
		}
		expires := now.Add(ttl).Unix()
		if releaseparse.StableReference(r) {
			expires = StableReferenceExpiry
		}
		source := r.IndexerID
		if source == "" {
			source = r.Indexer
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO pse_release_library(title_key,release_id,source_id,source_signature,payload,first_seen,last_seen,expires,browse) VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(title_key,source_id,release_id) DO UPDATE SET source_signature=excluded.source_signature,payload=excluded.payload,last_seen=excluded.last_seen,expires=excluded.expires,failed=0,browse=excluded.browse`, int64(key), r.ID, source, l.Signature, sealed, now.Unix(), now.Unix(), expires, browseRelease(r))
		if err != nil {
			return err
		}
		// API imports publish their complete snapshot through AlkoPublisher.Finalize.
		if source != AlkoSourceID && strings.HasPrefix(r.ID, core.VerifiedFileIDPrefix) {
			alkoChanged = true
		}
	}
	if alkoChanged {
		if err := refreshAlkoTitle(ctx, tx, key); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if alkoChanged && l.AlkoChanged != nil {
		l.AlkoChanged()
	}
	return nil
}

type LibraryEntry struct {
	Release                      core.Release
	FirstSeen, LastSeen, Expires int64
	Failed                       bool
	Current                      bool
}

func (l Library) Entries(ctx context.Context, key core.RatingKey) ([]LibraryEntry, error) {
	return l.entries(ctx, key, false)
}

func (l Library) entries(ctx context.Context, key core.RatingKey, rssOnly bool) ([]LibraryEntry, error) {
	query := `SELECT payload,first_seen,last_seen,expires,failed,source_signature FROM pse_release_library WHERE title_key=?`
	if rssOnly {
		query += ` AND source_id LIKE 'rss:%'`
	}
	rows, err := l.Store.db.QueryContext(ctx, query+" ORDER BY last_seen DESC", int64(key))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LibraryEntry{}
	for rows.Next() {
		var e LibraryEntry
		var payload, sig string
		if err = rows.Scan(&payload, &e.FirstSeen, &e.LastSeen, &e.Expires, &e.Failed, &sig); err != nil {
			return nil, err
		}
		raw, x := l.Open(payload)
		if x != nil {
			continue
		}
		if json.Unmarshal([]byte(raw), &e.Release) != nil {
			continue
		}
		e.Current = sig == l.Signature
		out = append(out, e)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if l.Accept != nil {
		filtered := out[:0]
		for _, e := range out {
			ok, err := l.Accept(ctx, key, e.Release)
			if err != nil {
				return nil, err
			}
			if ok {
				filtered = append(filtered, e)
			}
		}
		out = filtered
	}
	return out, nil
}
func (l Library) Candidates(ctx context.Context, key core.RatingKey) []core.Release {
	return l.candidates(ctx, key, false)
}

// RSSCandidates applies the same source, policy and expiry checks as playback
// without opening unrelated encrypted descriptors during staged indexing.
func (l Library) RSSCandidates(ctx context.Context, key core.RatingKey) []core.Release {
	return l.candidates(ctx, key, true)
}

func (l Library) candidates(ctx context.Context, key core.RatingKey, rssOnly bool) []core.Release {
	if !LibraryEnabled() {
		return nil
	}
	entries, err := l.entries(ctx, key, rssOnly)
	if err != nil {
		if rssOnly {
			core.NoteSearchIncomplete(ctx)
		}
		return nil
	}
	now := l.now()
	var out []core.Release
	for _, e := range entries {
		if rssOnly && (!strings.HasPrefix(e.Release.IndexerID, "rss:") || e.LastSeen < now.Add(-MaxAge).Unix()) {
			continue
		}
		if e.Current && !e.Failed && e.Expires > now.Unix() {
			out = append(out, e.Release)
		}
	}
	return out
}
func (l Library) Invalidate(ctx context.Context, id string) {
	_, _ = l.Store.db.ExecContext(ctx, `UPDATE pse_release_library SET failed=1 WHERE release_id=?`, id)
}
