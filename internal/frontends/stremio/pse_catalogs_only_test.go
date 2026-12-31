package stremio

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/frontend"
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
