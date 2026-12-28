package releasedb

import (
	"context"
	"encoding/json"

	"github.com/braedonsaunders/ether/internal/core"
)

// PruneSelection removes rejected locators in bounded batches. Selection errors
// abort without deleting that entry. A concurrently refreshed payload is kept.
// Raw, non-playable metadata remains available for diagnostics and fresh searches.
func (l Library) PruneSelection(ctx context.Context) (int64, error) {
	if l.Accept == nil {
		return 0, nil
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
