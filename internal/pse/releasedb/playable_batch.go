package releasedb

import (
	"context"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/store"
)

// RefreshPlayableBatch shares reads and commits across small groups. Expensive
// parsing stays outside the SQLite writer; interrupted groups can safely retry.
func (s *Store) RefreshPlayableBatch(ctx context.Context, keys []core.RatingKey, p PlayableSettings) error {
	for batch := range store.Chunks(keys, 32) {
		if err := s.refreshPlayableBatch(ctx, batch, p); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) refreshPlayableBatch(ctx context.Context, keys []core.RatingKey, p PlayableSettings) error {
	unlock, err := s.lockPlayable(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	f := p.Filter
	if quality.Active(s.db) {
		f = Filter{}
	}
	f.Languages = nil
	releases, err := s.releasesForKeys(ctx, keys, f)
	if err != nil {
		return err
	}
	counts := make([]playableCount, 0, len(keys))
	for _, key := range keys {
		count, err := s.countPlayableReleases(ctx, key, p, releases[key])
		if err != nil {
			return err
		}
		counts = append(counts, count)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO pse_playable(title_key,releases,any_lang) VALUES(?,?,?) ON CONFLICT(title_key) DO UPDATE SET releases=excluded.releases,any_lang=excluded.any_lang`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, c := range counts {
		if _, err = stmt.ExecContext(ctx, int64(c.key), c.releases, c.anyLang); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if v, ok := playableBuilds.Load(s.db); ok {
		build := v.(*playableBuild)
		if p.signature()+quality.Signature(s.db) != build.signature {
			build.invalidated = true
		}
		for _, c := range counts {
			build.updated[c.key] = c
		}
	}
	return nil
}
