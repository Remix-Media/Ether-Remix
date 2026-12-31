package stremio

import (
	"context"
	"net/http"
)

// Lien « catalogues seuls » : même jeton, chemin /catalogues/. L'addon publie
// les catalogues et les fiches du lien complet, sous le même id, sans aucun flux
// ni signalement de lecture : installé à côté du lien « fichiers seuls », il ne
// crée pas de doublon. Voir docs/pse/FORK.fr.md.

const pseCatalogsSegment = "catalogues"

type pseCatalogsOnlyKey struct{}

func (i *instance) registerPSECatalogsOnlyRoutes() error {
	base := "/{credential}/" + pseCatalogsSegment
	for _, rt := range []struct {
		pattern string
		handler http.HandlerFunc
	}{
		{base + "/manifest.json", func(w http.ResponseWriter, r *http.Request) {
			i.manifest(w, r.WithContext(context.WithValue(r.Context(), pseCatalogsOnlyKey{}, true)))
		}},
		{base + "/catalog/{type}/{id}", i.catalog},
		{base + "/catalog/{type}/{id}/{extra...}", i.catalog},
		{base + "/meta/{type}/{id}", i.meta},
	} {
		if err := i.router.Handle(http.MethodGet, rt.pattern, rt.handler); err != nil {
			return err
		}
	}
	return nil
}

// pseFullResources donne les ressources du manifeste avec catalogues.
func pseFullResources(r *http.Request) []any {
	if r.Context().Value(pseCatalogsOnlyKey{}) != nil {
		return []any{"catalog", "meta"}
	}
	return pseManifestResources([]string{"catalog", "meta", "stream"})
}
