package themes

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/alko"
	"github.com/braedonsaunders/ether/internal/store"
)

const (
	ContentCollections    = "collections"
	ContentAlko           = "alko"
	ContentSeerrWatchlist = "seerrWatchlist"
)

func init() {
	store.Register("pse_themes", 7, `ALTER TABLE pse_theme_libraries ADD COLUMN content_mode TEXT NOT NULL DEFAULT 'collections';`)
}

func validContentMode(mode string) bool {
	return mode == "" || mode == ContentCollections || mode == ContentAlko || mode == ContentSeerrWatchlist
}

func alkoVisibility(p *VisibilityPolicy) *VisibilityPolicy {
	p = cloneVisibility(p)
	if p == nil {
		p = &VisibilityPolicy{Default: "show"}
	}
	p.Availability = "alko"
	return p
}

// AlkoKeys reads every locally recognized title from the accepted snapshot.
// No collection cap, metadata fetch, source search or download occurs here.
// Missing catalogue metadata is excluded until it is locally available.
func (s *Service) AlkoKeys(ctx context.Context, typ string) ([]core.RatingKey, error) {
	if !alko.LoadSettings().Enabled {
		return []core.RatingKey{}, nil
	}
	query := `SELECT a.title_key FROM pse_alko_titles a JOIN catalog_titles t ON t.key=a.title_key WHERE t.type IN ('movie','show')`
	var args []any
	if typ != TypeMixed {
		query += ` AND t.type=?`
		args = append(args, typ)
	}
	query += ` ORDER BY a.title_key`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []core.RatingKey{}
	for rows.Next() {
		var key core.RatingKey
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return keys, nil
}
