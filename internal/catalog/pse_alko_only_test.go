package catalog

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestPSEAlkoOnly(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	c, err := New(db, nil, config.Catalog{Language: "fr-FR", Region: "FR", MinPopularity: 5, MinVotes: 100}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 1 : sans Alkodiques ; 2 : Alkodiques ; 3 : Alkodiques sous les seuils.
	for id, browsable := range map[int64]bool{1: true, 2: true, 3: false} {
		if err := c.UpsertTitle(ctx, core.Title{Key: core.MovieKey(id), Type: core.TypeMovie, Title: "Film", Year: 2000, Released: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), Popularity: float64(id)}, browsable); err != nil {
			t.Fatal(err)
		}
		if err := c.UpsertTitle(ctx, core.Title{Key: core.ShowKey(id), Type: core.TypeShow, Title: "Série", Year: 2000, Released: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), Popularity: float64(id)}, browsable); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []core.RatingKey{core.MovieKey(2), core.MovieKey(3), core.ShowKey(3)} {
		if _, err := db.ExecContext(ctx, `INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,1)`, int64(k)); err != nil {
			t.Fatal(err)
		}
	}
	movies := []core.RatingKey{core.MovieKey(1), core.MovieKey(2), core.MovieKey(3)}
	list := func(f core.Filter, sort core.SortOrder) []core.RatingKey {
		t.Helper()
		c.PSEListsChanged()
		page, err := c.Browse(ctx, core.BrowseQuery{Filter: f, Sort: sort, Limit: 20})
		if err != nil {
			t.Fatal(err)
		}
		var keys []core.RatingKey
		for _, item := range page.Items {
			keys = append(keys, item.Key)
		}
		if page.Total != len(keys) {
			t.Fatalf("total %d, éléments %d", page.Total, len(keys))
		}
		slices.Sort(keys)
		return keys
	}
	want := func(name string, got []core.RatingKey, keys ...core.RatingKey) {
		t.Helper()
		slices.Sort(keys)
		if !slices.Equal(got, keys) {
			t.Fatalf("%s : %v, attendu %v", name, got, keys)
		}
	}
	movie := core.Filter{Type: core.TypeMovie}

	off, _, err := c.browseWhereTier(t.Context(), movie, false, browseAllTiers, c.config(), 0)
	if err != nil || strings.Contains(off, "pse_alko") {
		t.Fatalf("requête modifiée sans le réglage : %s %v", off, err)
	}
	// Réglage coché mais aucun titre disponible : sans effet.
	restore := alkoonly.Override(alkoonly.Settings{Movies: true, Shows: true}, alkoonly.Available{})
	want("source vide", list(movie, core.SortTitle), core.MovieKey(1), core.MovieKey(2))
	restore()

	t.Cleanup(alkoonly.Override(alkoonly.Settings{Movies: true}, alkoonly.Available{Movies: true, Shows: true}))
	for _, sort := range []core.SortOrder{core.SortTitle, core.SortPopularity, core.SortAdded, core.SortReleased} {
		want("films "+string(sort), list(movie, sort), core.MovieKey(2), core.MovieKey(3))
		want("séries non filtrées "+string(sort), list(core.Filter{Type: core.TypeShow}, sort), core.ShowKey(1), core.ShowKey(2))
	}
	want("mélange", list(core.Filter{}, core.SortTitle), core.MovieKey(2), core.MovieKey(3), core.ShowKey(1), core.ShowKey(2))
	want("bibliothèque Remix", list(core.Filter{Type: core.TypeMovie, IncludeKeys: movies, PSEThemed: true}, core.SortTitle), core.MovieKey(1), core.MovieKey(2))
	want("liste par clés", list(core.Filter{Type: core.TypeMovie, IncludeKeys: movies}, core.SortTitle), core.MovieKey(1), core.MovieKey(2))

	if n, err := c.CountBrowsable(ctx, core.TypeMovie); err != nil || n != 2 {
		t.Fatalf("décompte %d %v", n, err)
	}
	kept, err := c.PSEDiscoveryKeys(ctx, movies)
	if err != nil {
		t.Fatal(err)
	}
	want("découverte", kept, core.MovieKey(2), core.MovieKey(3))
	kept, err = c.PSEDiscoveryKeys(core.WithPSEThemed(ctx), movies)
	if err != nil {
		t.Fatal(err)
	}
	want("découverte Remix", kept, movies...)
}

func TestPSEAlkoOnlySearch(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	c, err := New(db, nil, config.Catalog{Language: "fr-FR", Region: "FR"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for id := range int64(2) {
		if err := c.UpsertTitle(ctx, core.Title{Key: core.MovieKey(id + 1), Type: core.TypeMovie, Title: "Aventure", Year: 2000, Released: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,0)`, int64(core.MovieKey(2))); err != nil {
		t.Fatal(err)
	}
	user := core.WithPSEUserSearch(core.WithExplicitSearch(ctx))
	count := func(ctx context.Context) int {
		t.Helper()
		c.PSEListsChanged()
		items, err := c.Search(ctx, "Aventure", []core.MediaType{core.TypeMovie}, 10)
		if err != nil {
			t.Fatal(err)
		}
		return len(items)
	}
	restore := alkoonly.Override(alkoonly.Settings{Movies: true, SearchMovies: true}, alkoonly.Available{Movies: true})
	if pseAlkoSearching(user, core.TypeShow) {
		t.Fatal("les séries ne sont pas filtrées : pas de fenêtre élargie")
	}
	if n := count(user); n != 1 {
		t.Fatalf("recherche utilisateur : %d", n)
	}
	if n := count(core.WithExplicitSearch(ctx)); n != 2 {
		t.Fatalf("recherche d'administration : %d", n)
	}
	restore()
	t.Cleanup(alkoonly.Override(alkoonly.Settings{Movies: true}, alkoonly.Available{Movies: true}))
	if n := count(user); n != 2 {
		t.Fatalf("case recherche décochée : %d", n)
	}
}
