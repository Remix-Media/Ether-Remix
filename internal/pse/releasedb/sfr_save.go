package releasedb

import (
	"context"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

type sfrObservation struct {
	release Release
	row     sfrRow
	otherID string // The same hash and title in the other SFR series scope.
}

func (s *Store) sfrSaveObservations(ctx context.Context, batch []sfrObservation, now time.Time, packsOnly bool) (int, error) {
	if len(batch) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	saved := 0
	for _, observation := range batch {
		r := observation.release
		if packsOnly {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pse_releases WHERE id=?)`, r.ID).Scan(&exists); err != nil {
				return 0, err
			}
			if exists {
				continue // The historical sweep does not overwrite existing pack metadata.
			}
		}
		if observation.otherID != "" {
			// Move the existing row before the upsert so first_seen survives
			// the scope correction. Remove any older duplicate atomically.
			if _, err := tx.ExecContext(ctx, `UPDATE pse_releases SET id=? WHERE id=? AND NOT EXISTS (SELECT 1 FROM pse_releases WHERE id=?)`,
				r.ID, observation.otherID, r.ID); err != nil {
				return 0, err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM pse_releases WHERE id=?`, observation.otherID); err != nil {
				return 0, err
			}
			if r.Episode == 0 {
				key := core.EpisodeKey(r.TitleKey.TMDB(), r.Season, 1)
				if _, err := tx.ExecContext(ctx, `DELETE FROM pse_release_library WHERE title_key=? AND release_id=? AND source_id IN (?,?)`,
					int64(key), strings.ToLower(observation.row.Hash), sfrName, core.SFRSearchIndexerID); err != nil {
					return 0, err
				}
			}
		}
		if err := saveTx(ctx, tx, []Release{r}, now); err != nil {
			return 0, err
		}
		saved++
	}
	return saved, tx.Commit()
}
