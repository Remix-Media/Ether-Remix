package app

import (
	"context"
	"errors"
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

// nuvioShelves liste les catalogues de collections du spectateur, tels que son
// manifeste Stremio les publie, qui ont un thème.
func (a *App) nuvioShelves(ctx context.Context, user int64, addon *url.URL) ([]nuvio.Shelf, error) {
	surface := pseRuntimeOf(a).stremio.Load()
	if surface == nil {
		return nil, errors.New("application Stremio inactive")
	}
	viewer, err := a.users.PolicyUser(ctx, user)
	if err != nil {
		return nil, err
	}
	page, err := surface.exp.Collections(ctx, viewer, frontend.Device{}, frontend.CollectionQuery{AuthoredOnly: true, ServerOnly: true, All: true})
	if err != nil {
		return nil, err
	}
	return nuvioShelvesFrom(page.Items, a.nuvioCovers(ctx, surface.images, page.Items, addon)), nil
}

// nuvioCovers donne les visuels des collections à thème par les liens signés de
// l'addon, sans jeton ni adresse d'origine. Sans visuel, Nuvio affiche le titre.
func (a *App) nuvioCovers(ctx context.Context, images frontend.ImageGrantBatch, cols []core.Collection, addon *url.URL) map[core.RatingKey]string {
	out := map[core.RatingKey]string{}
	base, credential, ok := nuvioAddonBase(addon)
	if !ok || images == nil {
		return out
	}
	var keys []core.RatingKey
	for _, col := range cols {
		if _, _, ok := stremio.PSECollectionCatalog(col); ok && (col.NavigationGroup != "" || col.Folder != "") {
			keys = append(keys, col.Key)
		}
	}
	for part := range slices.Chunk(keys, 50) {
		rows, err := images.IssueBatch(ctx, frontend.ImageBatchRequest{Credential: credential, Items: part, Kinds: []string{frontend.ImagePoster}})
		if err != nil {
			a.log.Warn("nuvio: visuels des collections indisponibles", "err", err)
			return out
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

// nuvioShelvesFrom range d'abord les cartes (Studios, Services, Genres, dans
// l'ordre des applications), puis les dossiers du propriétaire.
func nuvioShelvesFrom(cols []core.Collection, covers map[core.RatingKey]string) []nuvio.Shelf {
	rank := map[string]int{}
	names := map[string]string{}
	for n, index := range frontend.NavigationGroupOrder() {
		g := frontend.NavigationGroups[index]
		rank[g.ID], names[g.ID] = n, g.Name
	}
	cols = slices.Clone(cols)
	slices.SortStableFunc(cols, func(a, b core.Collection) int {
		ra, rb := len(rank), len(rank)
		if n, ok := rank[a.NavigationGroup]; ok {
			ra = n
		}
		if n, ok := rank[b.NavigationGroup]; ok {
			rb = n
		}
		if ra != rb {
			return ra - rb
		}
		if ra == len(rank) {
			return strings.Compare(strings.ToLower(a.Folder), strings.ToLower(b.Folder))
		}
		return a.NavigationOrder - b.NavigationOrder
	})
	var out []nuvio.Shelf
	for _, col := range cols {
		theme, tile, card := col.Folder, col.Title, false
		if name, ok := names[col.NavigationGroup]; ok {
			// « Netflix · Films » et « Netflix · Séries » : une seule tuile.
			theme, card = name, true
			tile = strings.TrimSuffix(strings.TrimSuffix(tile, " · Films"), " · Séries")
		}
		typ, id, ok := stremio.PSECollectionCatalog(col)
		if !ok || theme == "" {
			continue
		}
		out = append(out, nuvio.Shelf{Theme: theme, Tile: tile, Type: typ, CatalogID: id, Cover: covers[col.Key], Landscape: card})
	}
	return out
}
