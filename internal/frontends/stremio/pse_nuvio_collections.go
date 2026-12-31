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

// PSELibraryCatalog donne le catalogue Stremio d'une bibliothèque créée par le
// propriétaire. Les catalogues complets Films et Séries en sont exclus.
func PSELibraryCatalog(view frontend.View) (typ, id string, ok bool) {
	typ = stremioLibraryType(view)
	if view.GeneratedCatalogue || (typ != "movie" && typ != "series") {
		return "", "", false
	}
	return typ, libraryCatalogID(view.ID), true
}

// PSEThemeCatalogID est l'identifiant d'une rangée de bibliothèque Remix dans le
// manifeste.
func PSEThemeCatalogID(row string) string { return pseCatalogPrefix + row }
