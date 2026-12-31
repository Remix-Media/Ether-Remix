package app

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/stremio"
	"github.com/braedonsaunders/ether/internal/pse/nuvio"
)

// nuvioShelves liste les catalogues de collections du spectateur, tels que son
// manifeste Stremio les publie, qui ont un thème.
func (a *App) nuvioShelves(ctx context.Context, user int64) ([]nuvio.Shelf, error) {
	viewer, err := a.users.PolicyUser(ctx, user)
	if err != nil {
		return nil, err
	}
	exp, err := a.newSurfaceExperience("stremio")
	if err != nil {
		return nil, err
	}
	page, err := exp.Collections(ctx, viewer, frontend.Device{}, frontend.CollectionQuery{AuthoredOnly: true, ServerOnly: true, All: true})
	if err != nil {
		return nil, err
	}
	return nuvioShelvesFrom(page.Items), nil
}

// nuvioShelvesFrom range d'abord les cartes (Studios, Services, Genres, dans
// l'ordre des applications), puis les dossiers du propriétaire.
func nuvioShelvesFrom(cols []core.Collection) []nuvio.Shelf {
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
		out = append(out, nuvio.Shelf{Theme: theme, Tile: tile, Type: typ, CatalogID: id, Cover: nuvioCover(col), Landscape: card})
	}
	return out
}

// nuvioCover : une image publique et durable seulement (les liens d'images
// d'Ether expirent) ; sans image, Nuvio affiche le titre.
func nuvioCover(col core.Collection) string {
	if u, err := url.Parse(col.PosterPath); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == "" {
		return col.PosterPath
	}
	if strings.HasPrefix(col.LogoPath, "/") && !strings.HasPrefix(col.LogoPath, "//") && strings.Count(col.LogoPath, "/") == 1 {
		return "https://image.tmdb.org/t/p/w500" + col.LogoPath
	}
	return ""
}
