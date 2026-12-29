package releasedb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

type preselectedEpoch struct{}

var errSelectionChanged = errors.New("release library: selection changed during validation")

// Capture the pruning epoch before calling the selection callbacks. The row
// must exist even before the first prune so a PostgreSQL writer can lock it.
func selectionEpoch(ctx context.Context, db *sql.DB) (string, error) {
	const read = `SELECT v FROM pse_state WHERE k='reference_selection_epoch'`
	var epoch string
	err := db.QueryRowContext(ctx, read).Scan(&epoch)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := db.ExecContext(ctx, `INSERT INTO pse_state(k,v) VALUES('reference_selection_epoch','0') ON CONFLICT(k) DO NOTHING`); err != nil {
			return "", err
		}
		// A concurrent prune may have initialized the row first.
		err = db.QueryRowContext(ctx, read).Scan(&epoch)
	}
	return epoch, err
}

// Hold the epoch through commit, never while selection reads the catalogue.
// SQLite's write transaction already excludes the prune's first write.
func checkSelectionEpoch(ctx context.Context, tx *sql.Tx, dialect store.Dialect, expected string) error {
	query := `SELECT v FROM pse_state WHERE k='reference_selection_epoch'`
	if dialect == store.Postgres {
		query += " FOR SHARE"
	}
	var current string
	if err := tx.QueryRowContext(ctx, query).Scan(&current); err != nil {
		return err
	}
	if current != expected {
		return errSelectionChanged
	}
	return nil
}

// PruneSelection removes rejected locators in bounded batches. Selection errors
// abort without deleting that entry. A concurrently refreshed payload is kept.
// Raw, non-playable metadata remains available for diagnostics and fresh searches.
func (l Library) PruneSelection(ctx context.Context) (int64, error) {
	if l.Accept == nil {
		return 0, nil
	}
	// A save selected under the old filter must either commit before our
	// first page or recheck its selection, even for keys behind the cursor.
	if _, err := l.Store.db.ExecContext(ctx, `INSERT INTO pse_state(k,v) VALUES('reference_selection_epoch',?)
ON CONFLICT(k) DO UPDATE SET v=excluded.v`, rand.Text()); err != nil {
		return 0, err
	}
	var removed int64
	var cursor []any
	for {
		// A release can be shared by several titles and sources. Page by the
		// whole primary key so that a group can straddle two batches.
		query := `SELECT title_key,source_id,release_id,payload,last_seen FROM pse_release_library`
		if cursor != nil {
			query += ` WHERE (title_key,source_id,release_id)>(?,?,?)`
		}
		rows, err := l.Store.db.QueryContext(ctx, query+` ORDER BY title_key,source_id,release_id LIMIT 256`, cursor...)
		if err != nil {
			return removed, err
		}
		type entry struct {
			key     core.RatingKey
			source  string
			release string
			payload string
			seen    int64
		}
		batch := []entry{}
		for rows.Next() {
			var e entry
			if err = rows.Scan(&e.key, &e.source, &e.release, &e.payload, &e.seen); err != nil {
				break
			}
			batch = append(batch, e)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return removed, err
		}
		if len(batch) == 0 {
			return removed, RebuildAlkoTitles(ctx, l.Store.db)
		}
		last := batch[len(batch)-1]
		cursor = []any{int64(last.key), last.source, last.release}
		for _, e := range batch {
			raw, err := l.Open(e.payload)
			if err != nil {
				return removed, err
			}
			var r core.Release
			if err = json.Unmarshal([]byte(raw), &r); err != nil {
				return removed, err
			}
			allowed, err := l.Accept(ctx, e.key, r)
			if err != nil {
				return removed, err
			}
			if allowed {
				continue
			}
			result, err := l.Store.db.ExecContext(ctx, `DELETE FROM pse_release_library
WHERE title_key=? AND source_id=? AND release_id=? AND payload=? AND last_seen=?`, int64(e.key), e.source, e.release, e.payload, e.seen)
			if err != nil {
				return removed, err
			}
			n, _ := result.RowsAffected()
			removed += n
		}
	}
}
