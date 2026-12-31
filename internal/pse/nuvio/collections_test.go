package nuvio

import (
	"context"
	"encoding/json"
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
	mine["folders"] = append(mine["folders"].([]any), map[string]any{"id": "perso", "title": "Ajouté dans Nuvio",
		"catalogSources": []any{map[string]any{"addonId": addonID, "type": "movie", "catalogId": "perso1"}}})
	tile := mine["folders"].([]any)[0].(map[string]any)
	tile["sources"] = append(tile["sources"].([]any), map[string]any{"provider": "tmdb", "tmdbId": 5.0})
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

	tile = mine["folders"].([]any)[0].(map[string]any)
	if len(tile["sources"].([]any)) != 2 || len(tile["catalogSources"].([]any)) != 1 {
		t.Fatalf("source personnelle : %v", tile)
	}

	// Échec du second envoi : l'accueil retrouve son état d'origine.
	before, _ := json.Marshal(f.home)
	shelves = []Shelf{{Theme: "Genres", Tile: "Action", Type: "movie", CatalogID: "c9"}}
	f.failCollections = true
	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err == nil {
		t.Fatal("échec attendu")
	}
	f.failCollections = false
	if after, _ := json.Marshal(f.home); string(after) != string(before) {
		t.Fatalf("accueil non rétabli : %s", after)
	}
	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.home["items"].([]any)[1:] {
		m := v.(map[string]any)
		if m["enabled"] == (m["catalog_id"] == "c9") {
			t.Fatalf("après reprise : %v", f.home)
		}
	}
	// Le thème Services a disparu ; restent son dossier personnel et la tuile
	// Netflix avec la seule source ajoutée par l'utilisateur.
	kept := f.collections[1].(map[string]any)["folders"].([]any)
	if len(f.collections) != 3 || len(kept) != 2 {
		t.Fatalf("après reprise : %v", f.collections)
	}
	for _, v := range kept {
		m := v.(map[string]any)
		if m["id"] != "perso" && (len(m["sources"].([]any)) != 1 || len(m["catalogSources"].([]any)) != 0) {
			t.Fatalf("tuile conservée : %v", m)
		}
	}
}

// Un dossier à l'ancien format garde sa source personnelle là où les
// applications la lisent, que son thème soit encore présent ou non.
func TestMergeCollectionsConvertsLegacySources(t *testing.T) {
	shelf := Shelf{Theme: "Genres", Tile: "Action", Type: "movie", CatalogID: "c1"}
	for want, shelves := range map[int][]Shelf{2: {shelf}, 1: nil} {
		existing := []map[string]any{{"id": ownedPrefix + "genres", "folders": []any{map[string]any{
			"id": ownedPrefix + "genres/action",
			"catalogSources": []any{
				map[string]any{"addonId": addonID, "type": "movie", "catalogId": "c1"},
				map[string]any{"addonId": "autre", "type": "movie", "catalogId": "top"},
			},
		}}}}
		all, _, _ := mergeCollections(existing, shelves)
		sources := all[0]["folders"].([]any)[0].(map[string]any)["sources"].([]any)
		last := sources[len(sources)-1].(map[string]any)
		if len(sources) != want || last["addonId"] != "autre" || last["provider"] != "addon" {
			t.Fatalf("%d : %v", want, sources)
		}
	}
}
