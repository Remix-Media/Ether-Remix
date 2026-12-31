package stremio

import "github.com/braedonsaunders/ether/internal/frontend"

// PSECollectionCatalog donne le catalogue Stremio d'une collection, selon les
// règles du manifeste (readCollectionCatalogs). Voir docs/pse/FORK.fr.md.
func PSECollectionCatalog(col frontend.Collection) (typ, id string, ok bool) {
	if col.Key.Kind() != frontend.KindSmart || col.Key.IsEphemeral() || col.OwnerUserID != 0 {
		return "", "", false
	}
	typ = "movie"
	if col.Type == frontend.TypeShow {
		typ = "series"
	}
	return typ, collectionCatalogPrefix + col.Key.String(), true
}

// PSEThemeCatalogID est l'identifiant d'une rangée de bibliothèque Remix dans le
// manifeste.
func PSEThemeCatalogID(row string) string { return pseCatalogPrefix + row }
