package stremio

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontend/frontendtest"
)

// PSECatalogs doit donner exactement les catalogues du manifeste : un catalogue
// oublié ne pourrait pas être rangé dans Nuvio.
func TestPSECatalogsMatchManifest(t *testing.T) {
	exp := themeExperience{catalogs: []frontend.PSEThemeCatalog{{ID: "row1", Name: "Animés · Récents", Type: "series"}}}
	exp.Experience = frontendtest.Experience{
		ViewsFunc: func(context.Context, *frontend.Viewer) ([]frontend.View, error) {
			return []frontend.View{
				{ID: "1", Name: "Films", Type: core.TypeMovie, Native: "movie", GeneratedCatalogue: true},
				{ID: "41", Name: "Dessins animés", Type: core.TypeShow, Native: "series"},
				{ID: "50", Name: "Chaînes", Native: "tv", PluginID: "x"},
				{ID: "60", Name: "Livres", Native: "books"},
			}, nil
		},
		CollectionsFunc: func(context.Context, *frontend.Viewer, frontend.Device, frontend.CollectionQuery) (frontend.CollectionPage, error) {
			return frontend.CollectionPage{Items: []frontend.Collection{
				{Key: core.SmartKey(3), Title: "Comédie", Type: core.TypeMovie},
				{Key: core.SmartKey(4), Title: "Drame", Type: core.TypeShow},
				{Key: core.SmartKey(5), Title: "Privée", Type: core.TypeShow, OwnerUserID: 9},
			}}, nil
		},
	}
	var manifest struct {
		Catalogs []struct{ Type, ID, Name string }
	}
	rec := get(mountThemes(t, exp), "/stremio/valid/manifest.json")
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil || rec.Code != 200 {
		t.Fatalf("%d %v %s", rec.Code, err, rec.Body)
	}
	got, err := PSECatalogs(context.Background(), exp, &frontend.Viewer{ID: 7})
	if err != nil || len(got) != len(manifest.Catalogs) || len(got) != 14 {
		t.Fatalf("%d catalogues, manifeste %d : %v", len(got), len(manifest.Catalogs), err)
	}
	for i, c := range manifest.Catalogs {
		if got[i].Type != c.Type || got[i].ID != c.ID || got[i].Name != c.Name {
			t.Errorf("%d : %+v, manifeste %+v", i, got[i], c)
		}
	}
}
