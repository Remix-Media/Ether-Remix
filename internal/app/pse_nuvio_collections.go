package app

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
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

// nuvioShelves liste les catalogues du spectateur, tels que son manifeste
// Stremio les publie, qui ont un thème.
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
	views, err := surface.exp.Views(ctx, viewer)
	if err != nil {
		return nil, err
	}
	specs, err := a.collections.ListSpecs(ctx)
	if err != nil {
		return nil, err
	}
	var rows []frontend.PSEThemeCatalog
	if themes, ok := surface.exp.(interface {
		PSEThemeCatalogs(context.Context, *frontend.Viewer) ([]frontend.PSEThemeCatalog, error)
	}); ok {
		if rows, err = themes.PSEThemeCatalogs(ctx, viewer); err != nil {
			return nil, err
		}
	}
	shelves, keys := nuvioShelvesFrom(page.Items, nuvioGenres(specs), views, rows)
	covers := a.nuvioCovers(ctx, surface.images, keys, addon)
	for i, key := range keys {
		shelves[i].Cover = covers[key]
	}
	return shelves, nil
}

// nuvioGenres repère les collections définies seulement par leur genre, ou par
// des genres voisins (« Guerre & Histoire ») ; un seuil de popularité et des
// exclusions (« sauf Animation ») sont admis.
func nuvioGenres(specs []core.CollectionSpec) map[core.RatingKey]bool {
	out := map[core.RatingKey]bool{}
	for _, sp := range specs {
		id, err := strconv.ParseInt(sp.ID, 10, 64)
		if err != nil || len(sp.Sources) != 1 || sp.Sources[0].Kind != "catalog" || sp.Match == "any" {
			continue
		}
		genres, others := 0, 0
		for _, rule := range sp.Rules {
			switch {
			case rule.Field == "genre" && (rule.Op == "is" || rule.Op == "in"):
				genres++
			case rule.Field != "popularity":
				others++
			}
		}
		if genres == 1 && others == 0 {
			out[core.SmartKey(id)] = true
		}
	}
	return out
}

// nuvioCovers donne les visuels de collections par les liens signés de l'addon,
// sans jeton ni adresse d'origine. Sans visuel, Nuvio affiche le titre.
func (a *App) nuvioCovers(ctx context.Context, images frontend.ImageGrantBatch, cols []core.RatingKey, addon *url.URL) map[core.RatingKey]string {
	out := map[core.RatingKey]string{}
	base, credential, ok := nuvioAddonBase(addon)
	if !ok || images == nil {
		return out
	}
	keys := slices.DeleteFunc(slices.Clone(cols), func(key core.RatingKey) bool { return key == 0 })
	for part := range slices.Chunk(keys, 50) {
		rows, err := images.IssueBatch(ctx, frontend.ImageBatchRequest{Credential: credential, Items: part, Kinds: []string{frontend.ImagePoster}})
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

// nuvioShelvesFrom range d'abord les cartes (Studios, Services, Genres, dans
// l'ordre des applications) et les collections de genre, puis les bibliothèques
// du propriétaire, celles de Remix, puis les dossiers du propriétaire. keys donne, pour chaque catalogue,
// la collection dont il prend le visuel.
func nuvioShelvesFrom(cols []core.Collection, genres map[core.RatingKey]bool, views []frontend.View, rows []frontend.PSEThemeCatalog) (shelves []nuvio.Shelf, keys []core.RatingKey) {
	type entry struct {
		shelf       nuvio.Shelf
		key         core.RatingKey
		rank, order int
	}
	rank := map[string]int{}
	names := map[string]string{}
	for n, index := range frontend.NavigationGroupOrder() {
		g := frontend.NavigationGroups[index]
		rank[g.ID], names[g.ID] = n, g.Name
	}
	libraries, folders := len(rank), len(rank)+2
	var list []entry
	for _, col := range cols {
		typ, id, ok := stremio.PSECollectionCatalog(col)
		if !ok {
			continue
		}
		e := entry{key: col.Key, order: col.NavigationOrder, shelf: nuvio.Shelf{Tile: col.Title, Type: typ, CatalogID: id}}
		group := col.NavigationGroup
		if group == "" && col.Folder == "" && genres[col.Key] {
			group = "genres"
		}
		if name, ok := names[group]; ok {
			// « Netflix · Films » et « Netflix · Séries » : une seule tuile.
			e.rank, e.shelf.Theme, e.shelf.Tile = rank[group], name, nuvioWithoutKind(col.Title)
			e.shelf.Landscape = col.NavigationGroup != ""
		} else if col.Folder != "" {
			e.rank, e.shelf.Theme = folders, col.Folder
		} else {
			continue
		}
		list = append(list, e)
	}
	for _, view := range views {
		if typ, id, ok := stremio.PSELibraryCatalog(view); ok {
			list = append(list, entry{rank: libraries, shelf: nuvio.Shelf{
				Theme: "Bibliothèques", Tile: nuvioWithoutKind(view.Name), Type: typ, CatalogID: id,
			}})
		}
	}
	for _, row := range rows {
		if row.Library == "" {
			continue
		}
		tile := row.Row
		if tile == "" {
			tile = "Tout"
		}
		list = append(list, entry{key: row.Key, rank: libraries + 1, shelf: nuvio.Shelf{
			Theme: nuvioWithoutKind(row.Library), Tile: tile, Type: row.Type, CatalogID: stremio.PSEThemeCatalogID(row.ID),
		}})
	}
	slices.SortStableFunc(list, func(a, b entry) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		if a.rank == folders {
			return strings.Compare(strings.ToLower(a.shelf.Theme), strings.ToLower(b.shelf.Theme))
		}
		return a.order - b.order
	})
	for _, e := range list {
		shelves, keys = append(shelves, e.shelf), append(keys, e.key)
	}
	return shelves, keys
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
