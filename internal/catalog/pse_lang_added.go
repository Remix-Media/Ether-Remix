package catalog

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
)

// Ajout Remix — voir docs/pse/ALKODIQUES.fr.md.

// PSELangTitle est un titre montré grâce à « toutes langues ».
type PSELangTitle struct {
	Key   core.RatingKey `json:"-"`
	Title string         `json:"title"`
	Year  int            `json:"year"`
	// State : "found" (source connue), "searched" (cherché sans résultat)
	// ou "never" (jamais cherché).
	State string `json:"state"`
}

// PSELangAdded liste, page par page, les titres que le filtre with montre et
// que le filtre without masque, avec leur nombre total.
func (c *Catalog) PSELangAdded(ctx context.Context, with, without core.Filter, offset, limit int) ([]PSELangTitle, int, error) {
	var where [2]string
	var args []any
	for i, f := range []core.Filter{with, without} {
		f = c.viewerPaging(ctx, f)
		if err := c.ensureCatalogueSources(ctx, f); err != nil {
			return nil, 0, err
		}
		w, a, err := c.browseWhere(ctx, f)
		if err != nil {
			return nil, 0, err
		}
		where[i], args = w, append(args, a...)
	}
	cond := "(" + where[0] + ") AND NOT COALESCE((" + where[1] + "), 0)"
	var total int
	if err := c.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM catalog_titles t WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	out := []PSELangTitle{}
	if limit <= 0 {
		return out, total, nil
	}
	rows, err := c.db.QueryContext(ctx, `SELECT t.key, t.title, t.year, CASE
 WHEN EXISTS (SELECT 1 FROM pse_releases r WHERE r.title_key=t.key) THEN 'found'
 WHEN EXISTS (SELECT 1 FROM pse_index_titles i WHERE i.title_key=t.key AND i.last_indexed>0) THEN 'searched'
 ELSE 'never' END
 FROM catalog_titles t WHERE `+cond+` ORDER BY t.sort_title, t.key LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var t PSELangTitle
		var key int64
		if err := rows.Scan(&key, &t.Title, &t.Year, &t.State); err != nil {
			return nil, 0, err
		}
		t.Key = core.RatingKey(key)
		out = append(out, t)
	}
	return out, total, rows.Err()
}
