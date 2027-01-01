package stremio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontend/frontendtest"
)

// Le lien « catalogues seuls » publie les catalogues du lien complet, sous le
// même id, sans flux ni signalement de lecture.
func TestCatalogsOnlyLink(t *testing.T) {
	h := mountThemes(t, themeExperience{catalogs: []frontend.PSEThemeCatalog{{ID: "row1", Name: "x", Type: "movie"}}})
	read := func(path string) (m map[string]json.RawMessage) {
		rec := get(h, path)
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil || rec.Code != 200 {
			t.Fatalf("%s : %d %v", path, rec.Code, err)
		}
		return m
	}
	full, only := read("/stremio/valid/manifest.json"), read("/stremio/valid/catalogues/manifest.json")
	for _, field := range []string{"id", "catalogs", "idPrefixes"} {
		if string(full[field]) != string(only[field]) {
			t.Errorf("%s : %s, attendu %s", field, only[field], full[field])
		}
	}
	if string(only["resources"]) != `["catalog","meta"]` || !strings.Contains(string(full["resources"]), `"stream"`) {
		t.Fatalf("ressources : %s", only["resources"])
	}
	files := read("/stremio/valid/fichiers/manifest.json")
	if string(files["types"]) != string(full["types"]) {
		t.Fatalf("types sans lecture : %s", files["types"])
	}
	if string(files["idPrefixes"]) == "" || !strings.Contains(string(files["idPrefixes"]), catalogKeyPrefix) {
		t.Fatalf("titres d'Ether illisibles : %s", files["idPrefixes"])
	}
	for path, want := range map[string]int{
		"/stremio/invalid/catalogues/manifest.json":                   http.StatusUnauthorized,
		"/stremio/invalid/catalogues/catalog/movie/ether-movies.json": http.StatusUnauthorized,
		"/stremio/invalid/catalogues/meta/movie/tt1.json":             http.StatusUnauthorized,
		"/stremio/valid/catalogues/stream/movie/tt1.json":             http.StatusNotFound,
		"/stremio/valid/catalogues/player/movie/tt1.json":             http.StatusNotFound,
	} {
		if rec := get(h, path); rec.Code != want {
			t.Errorf("%s : %d, attendu %d", path, rec.Code, want)
		}
	}
}

// Pagination, genre et recherche passent par tous les liens avec catalogues.
func TestCatalogExtrasOnEveryLink(t *testing.T) {
	var got frontend.ItemQuery
	inst, err := (Frontend{}).Mount(context.Background(), frontend.Host{
		Identity: frontendtest.Identity{ResolveFunc: func(context.Context, string) (*frontend.Viewer, error) { return &frontend.Viewer{ID: 7}, nil }},
		Sessions: frontendtest.Sessions{},
		Experience: frontendtest.Experience{
			ViewsFunc: func(context.Context, *frontend.Viewer) ([]frontend.View, error) {
				return []frontend.View{{ID: "movies", Name: "Films", Type: "movie"}}, nil
			},
			LibraryItemsFunc: func(_ context.Context, _ *frontend.Viewer, _ frontend.Device, _ string, q frontend.ItemQuery) (frontend.Page, error) {
				got = q
				return frontend.Page{}, nil
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for n, prefix := range []string{"", "/catalogues", "/o/compact-3"} {
		skip := 100 * (n + 1)
		base := "/stremio/valid" + prefix + "/catalog/movie/" + libraryCatalogID("movies")
		rec := get(inst.Handler(), fmt.Sprintf("%s/skip=%d&genre=A%%2FB.json", base, skip))
		if rec.Code != 200 || got.Offset != skip || len(got.Filter.Genres) != 1 || got.Filter.Genres[0] != "A/B" {
			t.Errorf("%q : %d %+v", prefix, rec.Code, got)
		}
		if rec := get(inst.Handler(), base+"/skip=1/x.json"); rec.Code != http.StatusNotFound {
			t.Errorf("%q : segment en trop accepté (%d)", prefix, rec.Code)
		}
	}
}
