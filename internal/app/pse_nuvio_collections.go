package app

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/stremio"
	"github.com/braedonsaunders/ether/internal/pse/nuvio"
)

// pseStremioSurface garde ce qui sert l'addon Stremio.
type pseStremioSurface struct {
	exp    frontend.Experience
	images frontend.ImageGrantBatch
}

func (a *App) pseKeepStremio(id core.Protocol, exp frontend.Experience, images frontend.ImageGrantBatch) {
	if id == "stremio" && exp != nil {
		pseRuntimeOf(a).stremio.Store(&pseStremioSurface{exp: exp, images: images})
	}
}

// nuvioRows liste tous les catalogues que l'addon publie pour le spectateur,
// chacun avec la collection proposée par défaut (vide : rangée de l'accueil).
func (a *App) nuvioRows(ctx context.Context, user int64) ([]nuvio.Row, error) {
	surface := pseRuntimeOf(a).stremio.Load()
	if surface == nil {
		return nil, nuvio.ErrStremioOff
	}
	viewer, err := a.users.PolicyUser(ctx, user)
	if err != nil {
		return nil, err
	}
	catalogs, err := stremio.PSECatalogs(ctx, surface.exp, viewer)
	if err != nil {
		return nil, err
	}
	specs, err := a.collections.ListSpecsLight(ctx)
	if err != nil {
		return nil, err
	}
	return nuvioRowsFrom(catalogs, nuvioGenres(specs)), nil
}

// nuvioGenres repère les collections dont une règle porte sur le genre. Ce n'est
// qu'une proposition de rangement : le propriétaire la change dans le panneau.
func nuvioGenres(specs []core.CollectionSpec) map[string]bool {
	out := map[string]bool{}
	for _, sp := range specs {
		if slices.ContainsFunc(sp.Rules, func(r core.CollectionRule) bool { return r.Field == "genre" }) {
			out[sp.RatingKey] = true
		}
	}
	return out
}

// nuvioCovers donne les visuels de collections par les liens signés de l'addon,
// sans jeton ni adresse d'origine. Sans visuel, Nuvio affiche le titre.
func (a *App) nuvioCovers(ctx context.Context, addon *url.URL, keys []core.RatingKey) map[core.RatingKey]string {
	out := map[core.RatingKey]string{}
	surface := pseRuntimeOf(a).stremio.Load()
	base, credential, ok := nuvioAddonBase(addon)
	if !ok || surface == nil || surface.images == nil {
		return out
	}
	for part := range slices.Chunk(keys, 50) {
		rows, err := surface.images.IssueBatch(ctx, frontend.ImageBatchRequest{Credential: credential, Items: part, Kinds: []string{frontend.ImagePoster}})
		if err != nil {
			a.log.Warn("nuvio: visuels des collections indisponibles", "err", err)
			continue
		}
		for _, row := range rows {
			if len(row.Images) > 0 && row.Images[0].Secret != "" {
				out[row.Item] = base + "/image/" + row.Images[0].Secret
			}
		}
	}
	return out
}

// nuvioAddonBase sépare « https://hôte/…/stremio » et le jeton d'un lien déjà
// contrôlé par nuvioVerify.
func nuvioAddonBase(u *url.URL) (base, credential string, ok bool) {
	if u == nil {
		return "", "", false
	}
	seg := strings.Split(u.Path, "/")
	for i := 1; i < len(seg); i++ {
		if seg[i-1] == "stremio" && core.IsGrantCredential(seg[i]) {
			return u.Scheme + "://" + u.Host + strings.Join(seg[:i], "/"), seg[i], true
		}
	}
	return "", "", false
}

// nuvioRowsFrom propose une collection par catalogue : la carte (Studios,
// Services, Genres) ou le dossier de la collection, « Genres » pour une règle de
// genre, la bibliothèque sinon. Un catalogue sans proposition reste une rangée.
func nuvioRowsFrom(catalogs []stremio.PSECatalog, genres map[string]bool) []nuvio.Row {
	names, rank := map[string]string{}, map[string]int{}
	for n, index := range frontend.NavigationGroupOrder() {
		g := frontend.NavigationGroups[index]
		names[g.ID], rank[g.ID] = g.Name, n
	}
	type place struct{ rank, order int }
	places := map[string]place{}
	rows := make([]nuvio.Row, 0, len(catalogs))
	for _, c := range catalogs {
		row := nuvio.Row{Type: c.Type, ID: c.ID, Name: c.Name, Tile: nuvioWithoutKind(c.Name)}
		at := place{rank: len(rank)}
		switch {
		case c.Collection != nil:
			col := c.Collection
			row.Key, row.Collection = col.Key, col.Folder
			if name, ok := names[col.NavigationGroup]; ok {
				row.Collection, row.Landscape = name, true
				at = place{rank[col.NavigationGroup], col.NavigationOrder}
			} else if row.Collection == "" && genres[col.Key.String()] {
				row.Collection = names["genres"]
			}
		case c.Remix != nil:
			row.Key, row.Collection = c.Remix.Key, nuvioWithoutKind(c.Remix.Library)
			if c.Remix.Row != "" {
				row.Tile = c.Remix.Row
			}
		case c.Library != nil && !c.Library.GeneratedCatalogue:
			row.Collection = "Bibliothèques"
		}
		places[row.Type+"/"+row.ID] = at
		rows = append(rows, row)
	}
	// Les cartes d'abord, dans l'ordre des applications ; le reste suit l'ordre
	// du manifeste.
	slices.SortStableFunc(rows, func(a, b nuvio.Row) int {
		x, y := places[a.Type+"/"+a.ID], places[b.Type+"/"+b.ID]
		return cmp.Or(cmp.Compare(x.rank, y.rank), cmp.Compare(x.order, y.order))
	})
	return rows
}

// nuvioWithoutKind retire « · Films », « - Séries »… de la fin d'un titre.
func nuvioWithoutKind(title string) string {
	for _, sep := range []string{" · ", " - "} {
		for _, kind := range []string{"Films", "Séries"} {
			if short, ok := strings.CutSuffix(title, sep+kind); ok && short != "" {
				return short
			}
		}
	}
	return title
}
