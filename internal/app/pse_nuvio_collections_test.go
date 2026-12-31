package app

import (
	"encoding/json"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

func TestNuvioShelvesFrom(t *testing.T) {
	col := func(n int64, title, group, folder string, typ core.MediaType) core.Collection {
		return core.Collection{Key: core.SmartKey(n), Title: title, NavigationGroup: group, Folder: folder, Type: typ}
	}
	catalog := []core.CollectionSource{{Kind: "catalog"}}
	genre, popular := core.CollectionRule{Field: "genre", Op: "in"}, core.CollectionRule{Field: "popularity", Op: "gte"}
	notAnimation := []core.CollectionRule{{Field: "genre", Op: "in", Value: json.RawMessage(`["Animation"]`)}}
	genres := nuvioGenres([]core.CollectionSpec{
		{ID: "1", Sources: catalog, Rules: []core.CollectionRule{{Field: "released", Op: "within"}, popular}, Exclude: notAnimation},
		{ID: "4", Sources: catalog, Match: "all", Rules: []core.CollectionRule{genre, popular}, Exclude: notAnimation},
		{ID: "5", Sources: catalog, Rules: []core.CollectionRule{{Field: "genre", Op: "in", Value: json.RawMessage(`["Guerre","Histoire"]`)}, popular}},
		{ID: "6", Sources: catalog, Rules: []core.CollectionRule{genre, {Field: "language", Op: "in"}}},
	})
	if len(genres) != 2 {
		t.Fatalf("genres : %v", genres)
	}
	got, keys := nuvioShelvesFrom([]core.Collection{
		col(1, "Nouveaux films", "", "", core.TypeMovie),
		col(2, "Sagas", "", "Mes listes", core.TypeMovie),
		col(4, "Comédie - Films", "", "", core.TypeMovie),
		col(5, "Comédie - Séries", "", "", core.TypeShow),
		col(3, "Netflix · Séries", "services", "", core.TypeShow),
	}, genres, []frontend.View{
		{ID: "1", Name: "Films", Type: core.TypeMovie, Native: "movie", GeneratedCatalogue: true},
		{ID: "40", Name: "Dessins animés · Films", Type: core.TypeMovie, Native: "movie"},
		{ID: "41", Name: "Dessins animés · Séries", Type: core.TypeShow, Native: "series"},
		{ID: "50", Name: "Livres", Native: "books"},
	}, []frontend.PSEThemeCatalog{
		{ID: "remix-library-38", Type: "movie", Library: "Animés · Films"},
		{ID: "190", Type: "series", Library: "Animés · Séries", Row: "En cours", Key: core.SmartKey(190)},
	})
	want := []string{"Netflix series", "Comédie movie", "Comédie series", "Dessins animés movie", "Dessins animés series", "Tout movie", "En cours series", "Sagas movie"}
	if len(got) != len(want) || len(keys) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i, s := range got {
		if s.Tile+" "+s.Type != want[i] {
			t.Errorf("%d : %+v, attendu %s", i, s, want[i])
		}
	}
	if got[1].Theme != got[2].Theme || got[3].Theme != "Bibliothèques" || got[3].CatalogID != "ether-lib-40" ||
		got[5].Theme != "Animés" || got[6].Theme != "Animés" || got[7].Theme != "Mes listes" ||
		!got[0].Landscape || got[1].Landscape || keys[6] != core.SmartKey(190) || got[6].CatalogID != "ether-pse-190" {
		t.Fatalf("%+v %v", got, keys)
	}
}
