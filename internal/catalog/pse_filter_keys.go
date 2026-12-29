package catalog

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
)

// Ajout Remix — voir docs/pse/ALKODIQUES.fr.md.

// PSEFilterKeys renvoie, en une requête et sans lire les fiches, au plus max
// clés des titres du filtre ; alko garde ceux qui ont un fichier Alkodiques.
func (c *Catalog) PSEFilterKeys(ctx context.Context, f core.Filter, alko bool, max int) ([]core.RatingKey, error) {
	f = c.viewerPaging(ctx, f)
	if err := c.ensureCatalogueSources(ctx, f); err != nil {
		return nil, err
	}
	where, args, err := c.browseWhere(ctx, f)
	if err != nil {
		return nil, err
	}
	if alko {
		where = "(" + where + ") AND " + alkoonly.Member("t.key")
	}
	rows, err := c.db.QueryContext(ctx, "SELECT t.key FROM catalog_titles t WHERE "+where+" LIMIT ?", append(args, max)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []core.RatingKey{}
	for rows.Next() {
		var k int64
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, core.RatingKey(k))
	}
	return out, rows.Err()
}
