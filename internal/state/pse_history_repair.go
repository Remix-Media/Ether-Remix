package state

import (
	"context"
	"database/sql"
	"errors"

	"github.com/braedonsaunders/ether/internal/core"
)

// RepairImportedHistory serializes the backup and the correction with state
// writes. Never journal a manual repair as an outgoing Plex scrobble.
func (s *State) RepairImportedHistory(ctx context.Context, user int64, restore bool, edit func(*sql.Tx) ([]core.RatingKey, error)) error {
	if err := s.lockWrites(ctx); err != nil {
		return err
	}
	defer s.unlockWrites()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	keys, err := edit(tx)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if s.pending != nil && !s.pending.latestAt(progressKey{user, key}).IsZero() {
			return errors.New("state: playback pending")
		}
	}
	if err = clearListingTx(ctx, tx, user); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.gen.Add(1)
	now := s.now().UTC()
	for _, key := range keys {
		for _, ev := range remoteEvents(user, key, &restore, nil, now, now) {
			s.emit(ev)
		}
	}
	return nil
}

// Normal history deletion keeps lifetime counts. A false import must also
// leave those counts, including the series and season projections. Otherwise
// restoring the original history ID would collide with the retained events.
func RemoveFalseImport(ctx context.Context, tx *sql.Tx, user, id int64) error {
	rows, err := tx.QueryContext(ctx, "SELECT rating_key FROM state_lifetime_events WHERE history_id=? AND user_id=?", id, user)
	if err != nil {
		return err
	}
	var keys []int64
	for rows.Next() {
		var key int64
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, key)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM state_history WHERE id=? AND user_id=? AND imported=1", id, user)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.New("state: imported event changed")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM state_lifetime_events WHERE history_id=? AND user_id=?", id, user); err != nil {
		return err
	}
	for _, key := range keys {
		for _, uid := range []int64{user, 0} {
			if _, err = tx.ExecContext(ctx, `UPDATE state_history_rank SET lifetime_views=lifetime_views-1,
    last_lifetime=COALESCE((SELECT MAX(viewed_at) FROM state_lifetime_events WHERE rating_key=? AND (user_id=? OR CAST(? AS BIGINT)=0)),0)
    WHERE rating_key=? AND user_id=? AND lifetime_views>0`, key, uid, uid, key, uid); err != nil {
				return err
			}
		}
	}
	return nil
}
