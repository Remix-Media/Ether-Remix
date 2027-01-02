package catalog

import (
	"context"
	"fmt"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
	"github.com/braedonsaunders/ether/internal/pse/frenchcat"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/store"
)

// pseCatalogWhere ajoute les conditions de catalogue de PSE : « lisible
// uniquement » (PSE_PLAYABLE=on) et catalogue en français (PSE_FRENCH=on).
// Voir docs/pse/FORK.fr.md.
//
// Les listes demandées par clé (IncludeKeys : watchlist, reprise de lecture)
// et l'explorateur de règles du propriétaire ne sont pas filtrés, sauf les
// bibliothèques à thème (PSEThemed). Les exceptions de langue (VOSTFR,
// concerts, versions de secours de SeerrCatalog) ne comptent que dans une
// bibliothèque ou une collection « toutes langues » (PSELangFree), jamais
// dans Films, Séries ou l'accueil. Les rangées de l'accueil, les
// collections et les titres similaires appliquent ces mêmes conditions dans
// pse_discovery.go.
func (c *Catalog) pseCatalogWhere(conds []string, args []any, f core.Filter, nowTS int64) ([]string, []any) {
	if (f.IncludeKeys != nil && !f.PSEThemed) || f.RuleVisibility != "" {
		return conds, args
	}
	col, typeCol := "t.key", "t.type"
	if f.Type == core.TypeEpisode || f.Type == core.TypeSeason {
		col, typeCol = "t.show_key", ""
	}
	// L'indexeur parcourt aussi les titres pas encore lisibles ni connus en
	// français : sans quoi ces filtres, fondés sur les releases indexées, ne
	// se rempliraient jamais (une série étrangère doublée ne serait jamais
	// cherchée).
	if f.PSEUnplayable {
		return conds, args
	}
	// « Uniquement les Alkodiques » : hors bibliothèques à thème. Une
	// bibliothèque Ether peut l'imposer ou s'en affranchir (PSESources).
	if !f.PSEThemed && f.PSESources != libopts.All {
		clause := alkoonly.Restriction(col, typeCol, f.Type)
		if f.PSESources == libopts.Alko {
			clause = alkoonly.Member(col)
		}
		if clause != "" {
			conds = append(conds, "("+clause+" OR "+localmedia.KnownSQL(col, f.CatalogViewerID)+")")
		}
	}
	if clause, values := releasedb.Playable().PlayableSQL(c.db, col, f.PSELangFree); clause != "" {
		conds, args = append(conds, "("+clause+" OR "+localmedia.KnownSQL(col, f.CatalogViewerID)+")"), append(args, values...)
	}
	if clause, values := frenchcat.Current().SQL(store.DialectOf(c.db), col, typeCol, f.Type, nowTS, f.PSELangFree); clause != "" {
		conds, args = append(conds, "("+clause+" OR "+localmedia.KnownSQL(col, f.CatalogViewerID)+")"), append(args, values...)
	}
	return conds, args
}

// pseAlkoVisible renvoie la condition qui remplace « t.browsable=1 » quand
// « uniquement les Alkodiques » s'applique à ce filtre (mêmes exemptions que
// pseCatalogWhere).
func pseAlkoVisible(f core.Filter) (string, bool) {
	if f.PSEThemed || f.IncludeKeys != nil || f.RuleVisibility != "" || f.PSEUnplayable || f.PSESources == libopts.All {
		return "", false
	}
	col := "t.key"
	if f.Type == core.TypeEpisode || f.Type == core.TypeSeason {
		col = "t.show_key"
	}
	return alkoonly.Visible(col, f.Type)
}

// pseAlkoBrowsable est la condition de visibilité d'une requête qui ne passe
// pas par pseCatalogWhere : « browsable=1 », ou les titres Alkodiques seuls
// quand le type est filtré.
func pseAlkoBrowsable(table string, typ core.MediaType) string {
	if !alkoonly.Active(typ) {
		return table + ".browsable=1"
	}
	return table + ".browsable IN (0,1) AND (" + alkoonly.Member(table+".key") + " OR " + localmedia.KnownSQL(table+".key", 0) + ")"
}

// pseFiltersCatalog indique si pseCatalogWhere restreint ce filtre : le
// décompte précalculé d'Ether (browse_tally.go) ignore ces conditions et
// doit alors céder la place au COUNT(*) complet.
func (c *Catalog) pseFiltersCatalog(f core.Filter) bool {
	conds, _ := c.pseCatalogWhere(nil, nil, f, 0)
	return len(conds) > 0
}

// pseNeedsHomeReleases demande la récupération des dates de sortie
// numériques pour le catalogue en français et pour l'option qui masque les
// films doublés seulement en VFQ.
func pseNeedsHomeReleases() bool {
	p := releasedb.Playable()
	return frenchcat.Current().NeedsHomeReleases() || p.Enabled && p.HideQuebec
}

// pseHomeReleasesLoop récupère les sorties en France dont dépend l'option qui
// masque les films doublés seulement en VFQ : RunFeatureWorkers, que lance
// l'application, ne passe pas par la récupération de Run.
func (c *Catalog) pseHomeReleasesLoop(ctx context.Context) {
	for sleepCtx(ctx, 90*time.Second) {
		if p := releasedb.Playable(); p.Enabled && p.HideQuebec && !c.syncing.Load() {
			if _, err := c.BackfillHomeReleases(ctx, 140); err != nil && ctx.Err() == nil {
				c.log.Warn("catalog: French home release dates", "err", err)
			}
		}
	}
}

// PSEListsChanged périme les listes et décomptes mis en cache quand un filtre
// Remix change.
func (c *Catalog) PSEListsChanged() { c.writeGen.Add(1) }

// LocalMediaChanged invalidates browse caches after a local scan or removal.
func (c *Catalog) LocalMediaChanged() { c.localMedia.Store(true); c.writeGen.Add(1) }
func localMediaWhere(viewer int64) string {
	return fmt.Sprintf("(t.key<%d OR t.key>=%d OR %s)", core.LocalKey(localmedia.VideoBase), core.LocalKey(localmedia.VideoBase+localmedia.Span), localmedia.KnownSQL("t.key", viewer))
}
func (c *Catalog) loadLocalMedia(ctx context.Context) {
	// Les vidéos associées à des clés TMDB n’ont pas forcément de clé
	// locale. Leurs exceptions PSE dépendent aussi du spectateur dès le
	// démarrage, avant le premier scan. En cas d’erreur, isoler les caches.
	var present bool
	err := c.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM catalog_titles WHERE key>=? AND key<?)
		OR EXISTS (SELECT 1 FROM pse_local_files WHERE kind='video')`,
		core.LocalKey(localmedia.VideoBase), core.LocalKey(localmedia.VideoBase+localmedia.Span)).Scan(&present)
	c.localMedia.Store(err != nil || present)
}
