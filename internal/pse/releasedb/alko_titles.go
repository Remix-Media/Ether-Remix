package releasedb

import (
	"context"
	"database/sql"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_release_library", 4, `CREATE TABLE pse_alko_titles(title_key INTEGER PRIMARY KEY,episodes INTEGER NOT NULL DEFAULT 0); CREATE INDEX pse_release_library_source_title ON pse_release_library(source_id,title_key);`)
}

// RebuildAlkoTitles publishes only retained references accepted by Remix. The
// snapshot is atomic; readers keep the preceding successful sync on failure.
// SFR owns link verification. No network request is performed here.
func RebuildAlkoTitles(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM pse_alko_titles`); err != nil {
		return err
	}
	// The same decimal rating-key layout is used by library_browse.go. Group
	// accepted episode references by their parent, counting each episode once.
	// Force the covering primary-key index: the planner can otherwise choose
	// the media-date index and read every encrypted payload row.
	hint := " INDEXED BY sqlite_autoindex_pse_release_library_1"
	if store.DialectOf(db) == store.Postgres {
		hint = ""
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO pse_alko_titles(title_key,episodes)
SELECT CASE WHEN title_key/1000000000000000=4 THEN 2000000000000000+(title_key%1000000000000000)/10000000 ELSE title_key END,
COUNT(DISTINCT CASE WHEN title_key/1000000000000000=4 THEN title_key END)
FROM pse_release_library`+hint+` WHERE release_id LIKE ? AND title_key/1000000000000000 IN (1,4) GROUP BY 1`, core.VerifiedFileIDPrefix+"%")
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (p *AlkoPublisher) Finalize(ctx context.Context) error {
	if err := RebuildAlkoTitles(ctx, p.DB); err != nil {
		return err
	}
	if p.Changed != nil {
		p.Changed()
	}
	return nil
}

// refreshAlkoTitle updates only the affected title in the reference transaction.
// The primary-key range avoids rebuilding the whole snapshot on each search.
func refreshAlkoTitle(ctx context.Context, tx *sql.Tx, key core.RatingKey) error {
	if key.Allocated() {
		return nil
	}
	switch key.Kind() {
	case core.KindMovie:
		_, err := tx.ExecContext(ctx, `INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,0) ON CONFLICT(title_key) DO NOTHING`, int64(key))
		return err
	case core.KindEpisode:
		first := core.EpisodeKey(key.TMDB(), 0, 0)
		next := core.EpisodeKey(key.TMDB()+1, 0, 0)
		_, err := tx.ExecContext(ctx, `INSERT INTO pse_alko_titles(title_key,episodes)
SELECT ?,COUNT(DISTINCT title_key) FROM pse_release_library WHERE title_key>=? AND title_key<? AND release_id LIKE ?
ON CONFLICT(title_key) DO UPDATE SET episodes=excluded.episodes`, int64(core.ShowKey(key.TMDB())), int64(first), int64(next), core.VerifiedFileIDPrefix+"%")
		return err
	}
	return nil
}
