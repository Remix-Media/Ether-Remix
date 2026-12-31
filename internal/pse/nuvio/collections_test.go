package nuvio

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestPublishCollectionsKeepsOthersAndHidesRows(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	ctx := context.Background()
	shelves := []Shelf{
		{Theme: "Services", Tile: "Netflix", Type: "movie", CatalogID: "c1", Landscape: true},
		{Theme: "Services", Tile: "Netflix", Type: "series", CatalogID: "c2", Landscape: true},
	}
	s.Shelves = func(context.Context, int64, *url.URL) ([]Shelf, error) { return shelves, nil }

	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err == nil || !isUserError(err) {
		t.Fatalf("sans addon : %v", err)
	}
	if f.count("sync_push_collections") != 0 {
		t.Fatal("envoi sans addon")
	}
	f.addons = []map[string]any{{"url": "https://ether.example/stremio/grant7/manifest.json", "enabled": true}}
	f.collections = []any{map[string]any{"id": "perso", "title": "Mes films", "custom": "x"}}
	f.home = map[string]any{"show_catalog_type": false, "items": []any{map[string]any{"addon_id": "autre", "type": "movie", "catalog_id": "top", "enabled": true, "order": 0.0}}}

	res, err := s.PublishCollections(ctx, 7, "console.lan")
	if err != nil || res != (Published{Collections: 1, Folders: 1}) {
		t.Fatalf("%+v %v", res, err)
	}
	if len(f.collections) != 2 || f.collections[0].(map[string]any)["custom"] != "x" {
		t.Fatalf("collections : %v", f.collections)
	}
	items := f.home["items"].([]any)
	if f.home["show_catalog_type"] != false || len(items) != 3 || items[0].(map[string]any)["enabled"] != true {
		t.Fatalf("accueil : %v", f.home)
	}
	for _, v := range items[1:] {
		if v.(map[string]any)["enabled"] != false {
			t.Fatalf("rangée visible : %v", v)
		}
	}

	// Un catalogue retiré des collections revient sur l'accueil ; pas de doublon.
	mine := f.collections[1].(map[string]any)
	mine["pinToTop"], mine["focusGlowEnabled"] = true, false
	mine["folders"] = append(mine["folders"].([]any), map[string]any{"id": "perso", "title": "Ajouté dans Nuvio"})
	shelves = shelves[:1]
	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err != nil {
		t.Fatal(err)
	}
	items = f.home["items"].([]any)
	mine = f.collections[1].(map[string]any)
	if len(f.collections) != 2 || mine["pinToTop"] != true || mine["focusGlowEnabled"] != false || len(mine["folders"].([]any)) != 2 || len(items) != 3 {
		t.Fatalf("second envoi : %v %v", f.collections, items)
	}
	for _, v := range items[1:] {
		m := v.(map[string]any)
		if m["enabled"] != strings.HasSuffix(m["catalog_id"].(string), "2") {
			t.Fatalf("rangées : %v", items)
		}
	}

	// Échec du second envoi : la liste des rangées à réafficher n'est pas perdue.
	shelves = []Shelf{{Theme: "Genres", Tile: "Action", Type: "movie", CatalogID: "c9"}}
	f.failCollections = true
	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err == nil {
		t.Fatal("échec attendu")
	}
	f.failCollections = false
	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.home["items"].([]any)[1:] {
		m := v.(map[string]any)
		if m["enabled"] == (m["catalog_id"] == "c9") {
			t.Fatalf("après reprise : %v", f.home)
		}
	}
	// Le thème Services a disparu ; son dossier personnel reste.
	if len(f.collections) != 3 || len(f.collections[1].(map[string]any)["folders"].([]any)) != 1 {
		t.Fatalf("après reprise : %v", f.collections)
	}
}
