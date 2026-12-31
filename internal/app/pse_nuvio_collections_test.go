package app

import (
	"net/url"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/stremio"
)

// Aucun catalogue n'est écarté, quelles que soient ses règles ou son origine ;
// seule la collection proposée change.
func TestNuvioRowsKeepEveryCatalog(t *testing.T) {
	spec := func(n int64, sp core.CollectionSpec) core.CollectionSpec {
		sp.RatingKey = core.SmartKey(n).String()
		return sp
	}
	genre := core.CollectionRule{Field: "genre", Op: "in"}
	genres := nuvioGenres([]core.CollectionSpec{
		spec(1, core.CollectionSpec{Rules: []core.CollectionRule{{Field: "released"}}, Exclude: []core.CollectionRule{genre}}),
		spec(2, core.CollectionSpec{Match: "any", Rules: []core.CollectionRule{genre, {Field: "language"}}, Exclude: []core.CollectionRule{genre}}),
	})
	col := func(n int64, title, group, folder string) stremio.PSECatalog {
		c := &core.Collection{Key: core.SmartKey(n), Title: title, NavigationGroup: group, Folder: folder}
		return stremio.PSECatalog{Type: "movie", ID: title, Name: title, Collection: c}
	}
	rows := nuvioRowsFrom([]stremio.PSECatalog{
		{Type: "movie", ID: "ether-movies", Name: "Ether Movies"},
		{Type: "movie", ID: "ether-lib-1", Name: "Films", Library: &frontend.View{ID: "1", GeneratedCatalogue: true}},
		{Type: "series", ID: "ether-lib-41", Name: "Dessins animés · Séries", Library: &frontend.View{ID: "41"}},
		{Type: "tv", ID: "ether-lib-50", Name: "Chaînes", Library: &frontend.View{ID: "50", PluginID: "x"}},
		col(1, "Nouveaux films", "", ""),
		col(2, "Comédie - Films", "", ""),
		col(3, "Sagas", "", "Mes listes"),
		col(4, "Netflix · Films", "services", ""),
		{Type: "movie", ID: "r1", Name: "Animés · Récents", Remix: &frontend.PSEThemeCatalog{Library: "Animés", Row: "Récents"}},
	}, genres)
	want := [][3]string{
		{"Netflix · Films", "Services", "Netflix"},
		{"ether-movies", "", "Ether Movies"},
		{"ether-lib-1", "", "Films"},
		{"ether-lib-41", "Bibliothèques", "Dessins animés"},
		{"ether-lib-50", "Bibliothèques", "Chaînes"},
		{"Nouveaux films", "", "Nouveaux films"},
		{"Comédie - Films", "Genres", "Comédie"},
		{"Sagas", "Mes listes", "Sagas"},
		{"r1", "Animés", "Récents"},
	}
	if len(rows) != len(want) {
		t.Fatalf("%+v", rows)
	}
	for i, r := range rows {
		if got := [3]string{r.ID, r.Collection, r.Tile}; got != want[i] {
			t.Errorf("%d : %v, attendu %v", i, got, want[i])
		}
	}
}

func TestNuvioLinkCredential(t *testing.T) {
	token := core.GrantCredentialPrefix + "test"
	for path, want := range map[string]bool{
		"/stremio/" + token + "/manifest.json":                      true,
		"/stremio/" + token:                                         true,
		"/ether/stremio/" + token + "/":                             true,
		"/stremio/" + token + "/fichiers":                           true,
		"/stremio/" + token + "/fichiers/o/compact-3/manifest.json": true,
		"/stremio/" + token + "/o/compact-3":                        true,
		"/stremio/" + token + "/catalogues":                         true,
		"/stremio/" + token + "/catalogues/manifest.json":           true,
		"/stremio/" + token + "/catalogues/o/compact-3":             false,
		"/stremio/" + token + "/catalogues/fichiers":                false,
		"/stremio/autre/manifest.json":                              false,
		"/stremio/" + token + "/stream/movie/tt1.json":              false,
		"/stremio/" + token + "/o":                                  false,
		"/plex/" + token + "/manifest.json":                         false,
		"/stremio/" + token + "/o/invalide":                         false,
		"/stremio/" + token + "/o/invalide/manifest.json":           false,
		"/stremio/" + token + "/fichiers/o/invalide":                false,
		"/stremio/" + token + "/o/detaille-2160.2-1080.3-720.1":     true,
		"/stremio/manifest.json":                                    false,
	} {
		got, ok := nuvioLinkCredential(&url.URL{Path: path})
		if ok != want || ok && got != token {
			t.Errorf("%s : %v", strings.ReplaceAll(path, token, "…"), ok)
		}
	}
}
