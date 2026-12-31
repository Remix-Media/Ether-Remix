package stremio

import (
	"context"

	"github.com/braedonsaunders/ether/internal/frontend"
)

// PSECatalog est un catalogue du manifeste, avec ce dont il provient : une
// bibliothèque, une collection ou une rangée de bibliothèque Remix (aucune des
// trois pour les catalogues généraux d'Ether). Voir docs/pse/FORK.fr.md.
type PSECatalog struct {
	Type, ID, Name string

	Library    *frontend.View
	Collection *frontend.Collection
	Remix      *frontend.PSEThemeCatalog
}

// PSECatalogs liste tous les catalogues que le manifeste (manifest) publie pour
// ce spectateur, sans en écarter aucun.
func PSECatalogs(ctx context.Context, exp frontend.Experience, viewer *frontend.Viewer) ([]PSECatalog, error) {
	views, err := exp.Views(ctx, viewer)
	if err != nil {
		return nil, err
	}
	var out []PSECatalog
	for _, d := range catalogDescriptors(views) {
		c := PSECatalog{Type: d.typ, ID: d.id, Name: d.name}
		for i := range views {
			if d.libraryID != "" && views[i].ID == d.libraryID {
				c.Library = &views[i]
			}
		}
		out = append(out, c)
	}
	page, err := exp.Collections(ctx, viewer, frontend.Device{}, frontend.CollectionQuery{AuthoredOnly: true, ServerOnly: true, All: true, NamesOnly: true})
	if err != nil {
		return nil, err
	}
	for i := range page.Items {
		col := &page.Items[i]
		if col.Key.Kind() != frontend.KindSmart || col.Key.IsEphemeral() || col.OwnerUserID != 0 {
			continue
		}
		typ := "movie"
		if col.Type == frontend.TypeShow {
			typ = "series"
		}
		out = append(out, PSECatalog{Type: typ, ID: collectionCatalogPrefix + col.Key.String(), Name: col.Title, Collection: col})
	}
	if rows, ok := exp.(pseThemeRows); ok {
		list, err := rows.PSEThemeCatalogs(ctx, viewer)
		if err != nil {
			return nil, err
		}
		for i := range list {
			out = append(out, PSECatalog{Type: list[i].Type, ID: pseCatalogPrefix + list[i].ID, Name: list[i].Name, Remix: &list[i]})
		}
	}
	return out, nil
}
