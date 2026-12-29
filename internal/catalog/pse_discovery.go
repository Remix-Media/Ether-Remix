package catalog

import (
	"context"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

// Les rangées de l'accueil, les collections et les titres similaires ne
// passent pas par les requêtes de Browse : sans ce filtre, ils montreraient
// des titres que les pages Films et Séries masquent (pas encore sortis en
// France, sans VF, pas lisibles). Voir docs/pse/FORK.fr.md.

const pseDiscoveryBatch = 400

// pseDiscoveryAllowed renvoie les clés qui respectent pseCatalogWhere.
// active est faux quand aucune règle Remix n'est activée.
func (c *Catalog) pseDiscoveryAllowed(ctx context.Context, keys []core.RatingKey) (allowed map[core.RatingKey]bool, active bool, err error) {
	conds, condArgs := c.pseCatalogWhere(nil, nil, core.Filter{CatalogViewerID: core.CatalogViewerID(ctx), PSELangFree: core.PSELangFree(ctx), PSEThemed: core.PSEThemed(ctx), PSESources: core.PSESources(ctx)}, c.now().Unix())
	if c.localMedia.Load() {
		conds = append(conds, localMediaWhere(core.CatalogViewerID(ctx)))
	}
	if len(conds) == 0 {
		return nil, false, nil
	}
	where := strings.Join(conds, " AND ")
	allowed = make(map[core.RatingKey]bool, len(keys))
	for start := 0; start < len(keys); start += pseDiscoveryBatch {
		batch := keys[start:min(start+pseDiscoveryBatch, len(keys))]
		args := make([]any, 0, len(batch)+len(condArgs))
		for _, k := range batch {
			args = append(args, int64(k))
		}
		args = append(args, condArgs...)
		rows, err := c.db.QueryContext(ctx, "SELECT t.key FROM catalog_titles t WHERE t.key IN ("+placeholders(len(batch))+") AND "+where, args...)
		if err != nil {
			return nil, true, err
		}
		for rows.Next() {
			var k int64
			if err = rows.Scan(&k); err != nil {
				rows.Close()
				return nil, true, err
			}
			allowed[core.RatingKey(k)] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, true, err
		}
	}
	return allowed, true, nil
}

// PSEDiscoveryKeys garde, dans l'ordre, les titres d'une collection que les
// pages Films et Séries afficheraient. Les titres ajoutés à la main par le
// propriétaire restent visibles.
func (c *Catalog) PSEDiscoveryKeys(ctx context.Context, keys []core.RatingKey) ([]core.RatingKey, error) {
	if len(keys) == 0 {
		return keys, nil
	}
	allowed, active, err := c.pseDiscoveryAllowed(ctx, keys)
	if err != nil || !active {
		return keys, err
	}
	hidden, err := c.pseAlkoHidden(ctx, keys)
	if err != nil {
		return keys, err
	}
	out := make([]core.RatingKey, 0, len(keys))
	for _, k := range keys {
		if hidden[k] {
			continue
		}
		if (!localmedia.IsKey(k) || allowed[k]) && (allowed[k] || c.isOwnerIncluded(k)) {
			out = append(out, k)
		}
	}
	return out, nil
}

// PSEDiscovery applique la même règle à une liste de titres. Seuls les films
// et les séries sont jugés. Les films à venir restent visibles quand le
// propriétaire a choisi de les afficher. En cas d'erreur, rien n'est montré,
// comme FilterVisibility.
func (c *Catalog) PSEDiscovery(ctx context.Context, items []core.Title) []core.Title {
	if len(items) == 0 {
		return items
	}
	keys := make([]core.RatingKey, 0, len(items))
	for i := range items {
		if items[i].Type == core.TypeMovie || items[i].Type == core.TypeShow {
			keys = append(keys, items[i].Key)
		}
	}
	allowed, active, err := c.pseDiscoveryAllowed(ctx, keys)
	if err != nil {
		return nil
	}
	if !active {
		return items
	}
	hidden, err := c.pseAlkoHidden(ctx, keys)
	if err != nil {
		return nil
	}
	out := make([]core.Title, 0, len(items))
	for i := range items {
		t := &items[i]
		if hidden[t.Key] {
			continue
		}
		if localmedia.IsKey(t.Key) && !allowed[t.Key] {
			continue
		}
		if (t.Type != core.TypeMovie && t.Type != core.TypeShow) || allowed[t.Key] || c.upcomingMovie(t) || c.isTitleOrShowOwnerIncluded(t) {
			out = append(out, *t)
		}
	}
	return out
}

// pseAlkoHidden désigne les films et séries retirés par « uniquement les
// Alkodiques » : ni un ajout du propriétaire ni une sortie à venir ne les
// ramène. Vide dans une bibliothèque Remix ; le choix d’une bibliothèque Ether
// (core.PSESources) l’emporte sur le réglage global.
func (c *Catalog) pseAlkoHidden(ctx context.Context, keys []core.RatingKey) (map[core.RatingKey]bool, error) {
	hidden := map[core.RatingKey]bool{}
	sources := core.PSESources(ctx)
	if core.PSEThemed(ctx) || sources == libopts.All {
		return hidden, nil
	}
	var check []core.RatingKey
	for _, k := range keys {
		if kind := k.Kind(); !localmedia.IsKey(k) && (kind == core.KindMovie && (sources == libopts.Alko || alkoonly.Active(core.TypeMovie)) || kind == core.KindShow && (sources == libopts.Alko || alkoonly.Active(core.TypeShow))) {
			check = append(check, k)
		}
	}
	for start := 0; start < len(check); start += pseDiscoveryBatch {
		batch := check[start:min(start+pseDiscoveryBatch, len(check))]
		args := make([]any, len(batch))
		for i, k := range batch {
			args[i] = int64(k)
			hidden[k] = true
		}
		// Un titre dont le spectateur a le fichier en local reste visible,
		// comme dans les listes.
		rows, err := c.db.QueryContext(ctx, "SELECT t.key FROM catalog_titles t WHERE t.key IN ("+placeholders(len(batch))+") AND ("+alkoonly.Member("t.key")+" OR "+localmedia.KnownSQL("t.key", core.CatalogViewerID(ctx))+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var k int64
			if err = rows.Scan(&k); err != nil {
				rows.Close()
				return nil, err
			}
			delete(hidden, core.RatingKey(k))
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return hidden, nil
}
