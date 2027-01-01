package nuvio

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestPublishCollectionsKeepsOthersAndHidesRows(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	ctx := context.Background()
	rows := []Row{
		{Collection: "Services", Tile: "Netflix", Type: "movie", ID: "c1", Landscape: true},
		{Collection: "Services", Tile: "Netflix", Type: "series", ID: "c2", Landscape: true},
	}
	s.Rows = func(context.Context, int64) ([]Row, error) { return slices.Clone(rows), nil }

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
	rows = rows[:1]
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
	rows = []Row{{Collection: "Genres", Tile: "Action", Type: "movie", ID: "c9"}}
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
	row := Row{Collection: "Genres", Tile: "Action", Type: "movie", ID: "c1"}
	for want, rows := range map[int][]Row{2: {row}, 1: nil} {
		existing := []map[string]any{{"id": ownedPrefix + "genres", "folders": []any{map[string]any{
			"id": ownedPrefix + "genres/action",
			"catalogSources": []any{
				map[string]any{"addonId": addonID, "type": "movie", "catalogId": "c1"},
				map[string]any{"addonId": "autre", "type": "movie", "catalogId": "top"},
			},
		}}}}
		all, _, _ := mergeCollections(existing, rows)
		sources := all[0]["folders"].([]any)[0].(map[string]any)["sources"].([]any)
		last := sources[len(sources)-1].(map[string]any)
		if len(sources) != want || last["addonId"] != "autre" || last["provider"] != "addon" {
			t.Fatalf("%d : %v", want, sources)
		}
	}
}

// Les choix du propriétaire priment sur la proposition d'Ether, pour n'importe
// quel catalogue ; un catalogue nouveau suit la proposition.
func TestLayoutFollowsOwnerChoices(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	ctx := context.Background()
	rows := []Row{
		{Type: "movie", ID: "a", Name: "Comédie", Tile: "Comédie", Collection: "Genres"},
		{Type: "movie", ID: "b", Name: "Hommage", Tile: "Hommage"},
		{Type: "series", ID: "ether-continue", Name: "Continue Watching", Tile: "Continue Watching"},
	}
	s.Rows = func(context.Context, int64) ([]Row, error) { return slices.Clone(rows), nil }
	if err := s.SaveLayout(ctx, 7, []Row{
		{Type: "movie", ID: "a"},
		{Type: "movie", ID: "b", Collection: "  Mes   films "},
		{Type: "series", ID: "ether-continue", Collection: "Mes films"},
		{Type: "movie", ID: "inconnu", Collection: "X"},
	}); err != nil {
		t.Fatal(err)
	}
	rows = append(rows, Row{Type: "movie", ID: "c", Name: "Drame", Tile: "Drame", Collection: "Genres"})
	got, err := s.Layout(ctx, 7)
	if err != nil || got[0].Collection != "" || got[1].Collection != "Mes films" || got[2].Collection != "Mes films" || got[3].Collection != "Genres" {
		t.Fatalf("%+v %v", got, err)
	}
	if saved, _ := s.Store.Layout(ctx, 7); len(saved) != 3 {
		t.Fatalf("choix retenus : %v", saved)
	}
	f.addons = []map[string]any{{"url": "https://ether.example/stremio/grant7/manifest.json", "enabled": true}}
	if res, err := s.PublishCollections(ctx, 7, "console.lan"); err != nil || res != (Published{Collections: 2, Folders: 3}) {
		t.Fatalf("%+v %v", res, err)
	}
	if err := s.SaveLayout(ctx, 7, []Row{{Type: "movie", ID: "a", Collection: strings.Repeat("x", 61)}}); !isUserError(err) {
		t.Fatalf("nom trop long : %v", err)
	}
}

// Tout laisser en rangées n'est pas une erreur et ne touche pas à Nuvio.
func TestPublishWithOnlyRowsChangesNothing(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	f.addons = []map[string]any{{"url": "https://ether.example/stremio/grant7/manifest.json", "enabled": true}}
	s.Rows = func(context.Context, int64) ([]Row, error) { return []Row{{Type: "movie", ID: "a", Name: "A"}}, nil }
	res, err := s.PublishCollections(context.Background(), 7, "console.lan")
	if err != nil || res != (Published{}) || f.count("sync_push_collections")+f.count("sync_push_home_catalog_settings") != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}

// Une rangée masquée dans Nuvio revient si le propriétaire la choisit dans
// Ether, même si c'était déjà la proposition ; une rangée non touchée reste
// masquée.
func TestChosenRowIsShownAgain(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	ctx := context.Background()
	f.addons = []map[string]any{{"url": "https://ether.example/stremio/grant7/manifest.json", "enabled": true}}
	hidden := func(id string) map[string]any {
		return map[string]any{"addon_id": addonID, "type": "movie", "catalog_id": id, "enabled": false, "order": 0.0}
	}
	f.home = map[string]any{"items": []any{hidden("a"), hidden("b"), hidden("c")}}
	s.Rows = func(context.Context, int64) ([]Row, error) {
		return []Row{{Type: "movie", ID: "a", Tile: "A", Collection: "Genres"}, {Type: "movie", ID: "b", Tile: "B"}, {Type: "movie", ID: "c", Tile: "C"}}, nil
	}
	if err := s.SaveLayout(ctx, 7, []Row{{Type: "movie", ID: "a"}, {Type: "movie", ID: "b"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err != nil {
		t.Fatal(err)
	}
	items := f.home["items"].([]any)
	if items[0].(map[string]any)["enabled"] != true || items[1].(map[string]any)["enabled"] != true || items[2].(map[string]any)["enabled"] != false {
		t.Fatalf("%v", items)
	}
}

// Nuvio TV enregistre l'adresse sans « /manifest.json » : l'addon est reconnu,
// et le lien « fichiers » n'est jamais pris pour celui des catalogues.
func TestInstalledAddonForms(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	s.Rows = func(context.Context, int64) ([]Row, error) {
		return []Row{{Type: "movie", ID: "a", Tile: "A", Collection: "Genres"}}, nil
	}
	const base = "https://ether.example/stremio/"
	entry := func(tail string, on bool) map[string]any { return map[string]any{"url": base + tail, "enabled": on} }
	for name, c := range map[string]struct {
		addons []map[string]any
		want   string // extrait de l'erreur, vide : envoi réussi
	}{
		"adresse complète":      {[]map[string]any{entry("grant7/manifest.json", true)}, ""},
		"Nuvio TV":              {[]map[string]any{entry("grant7", true)}, ""},
		"options, Nuvio TV":     {[]map[string]any{entry("grant7/o/compact-3", true)}, ""},
		"catalogues seuls":      {[]map[string]any{entry("grant7/catalogues", true)}, ""},
		"les deux liens":        {[]map[string]any{entry("grant7/fichiers", true), entry("grant7", true)}, ""},
		"fichiers":              {[]map[string]any{entry("grant7/fichiers/manifest.json", true)}, "Catalogues"},
		"fichiers, Nuvio TV":    {[]map[string]any{entry("grant7/fichiers", true)}, "Catalogues"},
		"désactivé":             {[]map[string]any{entry("grant7", false)}, "Catalogues"},
		"d'un autre spectateur": {[]map[string]any{entry("grant8", true)}, "Catalogues"},
		"aucun":                 {nil, "Catalogues"},
	} {
		f.addons = c.addons
		_, err := s.PublishCollections(context.Background(), 7, "console.lan")
		if c.want == "" && err != nil || c.want != "" && (!isUserError(err) || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s : %v", name, err)
		}
	}
}
