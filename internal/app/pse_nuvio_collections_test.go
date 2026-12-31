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
	genres := nuvioGenres([]core.CollectionSpec{
		{ID: "1", Sources: catalog, Rules: []core.CollectionRule{popular}},
		{ID: "4", Sources: catalog, Rules: []core.CollectionRule{genre, popular}},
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
	}, genres, []frontend.PSEThemeCatalog{
		{ID: "remix-library-38", Type: "movie", Library: "Animés · Films"},
		{ID: "190", Type: "series", Library: "Animés · Séries", Row: "En cours", Key: core.SmartKey(190)},
	})
	want := []string{"Netflix series", "Comédie movie", "Comédie series", "Tout movie", "En cours series", "Sagas movie"}
	if len(got) != len(want) || len(keys) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i, s := range got {
		if s.Tile+" "+s.Type != want[i] {
			t.Errorf("%d : %+v, attendu %s", i, s, want[i])
		}
	}
	if got[1].Theme != got[2].Theme || got[3].Theme != "Animés" || got[4].Theme != "Animés" || got[5].Theme != "Mes listes" ||
		!got[0].Landscape || got[1].Landscape || keys[4] != core.SmartKey(190) || got[4].CatalogID != "ether-pse-190" {
		t.Fatalf("%+v %v", got, keys)
	}
}
