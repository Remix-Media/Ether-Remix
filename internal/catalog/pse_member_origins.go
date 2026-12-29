package catalog

import (
	"context"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
	"github.com/braedonsaunders/ether/internal/store"
)

// pseLocalOriginsPredicate retire des comptes de collection les membres dont
// toutes les provenances sont des dossiers locaux refusés au spectateur : la
// provenance se lit dans collections_members.origins_json (alias cm).
func pseLocalOriginsPredicate(c *Catalog, ctx context.Context) string {
	dialect := store.DialectOf(c.db)
	viewer := core.CatalogViewerID(ctx)
	visible := `o.value='' OR (o.value LIKE 'local:%' AND ` + mediaaccess.Predicate("o.value", viewer) + `)`
	// Comme le décodage Go en []*string, ignorer null mais rejeter tout
	// le tableau si un autre type est présent. Un seul parcours SQLite.
	origins := `(SELECT MIN(o.type IN ('text','null')) AND MAX(` + visible + `)
		FROM json_each(CASE WHEN json_valid(cm.origins_json) THEN
			CASE WHEN json_type(cm.origins_json)='array' THEN cm.origins_json END END) o)`
	if dialect == store.Postgres {
		// PostgreSQL 14 ne propose pas IS JSON. Le moteur de collections
		// écrit des chaînes vides ou "local:" suivi de l'identifiant du
		// dossier. Vérifier la forme avant le cast pour isoler les lignes
		// illisibles sans faire échouer le compte de toutes les collections.
		const ws = `[ \t\r\n]*`
		const item = `(null|"[[:alnum:]:._-]*")`
		const array = "^" + ws + `\[` + ws + item + "(" + ws + "," + ws + item + ")*" + ws + `\]` + ws + "$"
		origins = `EXISTS (SELECT 1 FROM jsonb_array_elements_text(CASE WHEN cm.origins_json ~ '` + array + `'
			THEN cm.origins_json::jsonb ELSE '[]'::jsonb END) o(value) WHERE ` + visible + `)`
	}
	// Toutes les sources non locales écrivent une chaîne vide, y compris
	// quand elles ajoutent un titre déjà fourni par un dossier privé.
	return ` AND (cm.origins_json='[""]' OR
		(cm.origins_json IN ('null','[]') AND ` + pseLegacyOriginsAllowed(dialect, viewer) + `) OR
		` + origins + `)`
}

// Comme authorizedMembers, une ancienne ligne sans provenance ne peut
// être comptée que si aucun dossier de la collection n'est refusé.
func pseLegacyOriginsAllowed(dialect store.Dialect, viewer int64) string {
	sources := `json_each(cs.spec_json,'$.sources') s`
	if dialect == store.Postgres {
		sources = `jsonb_array_elements(COALESCE(NULLIF(cs.spec_json::jsonb->'sources','null'::jsonb),'[]'::jsonb)) s(value)`
	}
	kind := store.JSONText(dialect, "s.value", "kind")
	root := "'local:' || " + store.JSONText(dialect, "s.value", "label")
	return `EXISTS (SELECT 1 FROM collections_specs cs WHERE cs.id=cm.spec_id AND NOT EXISTS (
		SELECT 1 FROM ` + sources + ` WHERE ` + kind + `='localFiles' AND NOT (` + mediaaccess.Predicate(root, viewer) + `)))`
}
