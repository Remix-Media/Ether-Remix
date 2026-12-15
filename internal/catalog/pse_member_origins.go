package catalog

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
	"github.com/braedonsaunders/ether/internal/store"
)

// pseLocalOriginsPredicate retire des comptes de collection les membres dont
// toutes les provenances sont des dossiers locaux refusés au spectateur : la
// provenance se lit dans collections_members.origins_json (alias cm). Les
// membres sans dossier local ne sont pas touchés. Sans JSON SQL (hors SQLite),
// aucun filtre n'est ajouté.
func pseLocalOriginsPredicate(c *Catalog, ctx context.Context) string {
	if store.DialectOf(c.db) != store.SQLite {
		return ""
	}
	return ` AND (cm.origins_json NOT LIKE '%"local:%' OR EXISTS (SELECT 1 FROM json_each(cm.origins_json) o WHERE o.value NOT LIKE 'local:%' OR ` +
		mediaaccess.Predicate("o.value", core.CatalogViewerID(ctx)) + `))`
}
