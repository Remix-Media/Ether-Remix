package releasedb

import (
	"context"
	"database/sql"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

// CheckSeriesIdentity checks the local catalogue before allowing yearless
// episode names. It never calls an addon or a debrid service. Missing catalogue
// facts and lookup failures leave the strict rule in place. The result is not
// serialized, cached on releases, or trusted from callers.
func CheckSeriesIdentity(ctx context.Context, db *sql.DB, req core.SearchRequest) core.SearchRequest {
	req.SeriesIdentityChecked = false
	if db == nil || (req.Type != core.TypeEpisode && req.Type != core.TypeShow) || req.Year == 0 || req.IDs.TMDB <= 0 {
		return req
	}
	key := core.ShowKey(req.IDs.TMDB)
	var year int
	var title, original, english string
	if err := db.QueryRowContext(ctx, `SELECT year,title,original_title,english_title FROM catalog_titles WHERE key=? AND type='show'`, key).Scan(&year, &title, &original, &english); err != nil || year != req.Year {
		return req
	}
	// Include the catalogue's own names even when a search omitted them.
	names := append([]string{req.Title, req.OriginalTitle, req.EnglishTitle, title, original, english}, req.AlternativeTitles...)
	rows, err := db.QueryContext(ctx, `SELECT title FROM catalog_alt_titles WHERE key=?`, key)
	if err != nil {
		return req
	}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			break
		}
		names = append(names, name)
	}
	scanErr := rows.Err()
	rows.Close()
	if err != nil || scanErr != nil {
		return req
	}
	variants := map[string]bool{}
	identities := []any{key}
	for _, name := range names {
		if normalized := releaseparse.AssociationTitleKey(name); normalized != "" {
			identities = append(identities, normalized)
		}
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		variants[name] = true
		base := name
		for _, article := range []string{"the ", "a ", "an "} {
			if strings.HasPrefix(base, article) {
				base = strings.TrimSpace(strings.TrimPrefix(base, article))
				break
			}
		}
		variants[base] = true
		for _, article := range []string{"the ", "a ", "an "} {
			variants[article+base] = true
		}
	}
	if len(identities) == 1 {
		return req
	}
	// The catalogue already indexes normalized display, original and English
	// names. Strip spaces as in AssociationTitleKey. The show key range matches
	// the partial index, excluding movies without visiting each catalogue row.
	var found int
	err = db.QueryRowContext(ctx, `SELECT 1 FROM catalog_release_names
		WHERE key>=2000000000000000 AND key<3000000000000000 AND key<>?
		AND REPLACE(name,' ','') IN (`+store.Placeholders(len(identities)-1)+`) LIMIT 1`, identities...).Scan(&found)
	if err != sql.ErrNoRows {
		return req
	}
	args := []any{key}
	for name := range variants {
		args = append(args, name)
	}
	placeholders := store.Placeholders(len(variants))
	// Keep the direct catalogue checks, including aliases and every year.
	for _, column := range []string{"title", "original_title"} {
		err = db.QueryRowContext(ctx, `SELECT 1 FROM catalog_titles WHERE type='show' AND key<>? AND LOWER(`+column+`) IN (`+placeholders+`) LIMIT 1`, args...).Scan(&found)
		if err != sql.ErrNoRows {
			return req
		}
	}
	err = db.QueryRowContext(ctx, `SELECT 1 FROM catalog_alt_titles a JOIN catalog_titles t ON t.key=a.key WHERE t.type='show' AND t.key<>? AND LOWER(a.title) IN (`+placeholders+`) LIMIT 1`, args...).Scan(&found)
	if err != sql.ErrNoRows {
		return req
	}
	req.SeriesIdentityChecked = true
	return req
}
