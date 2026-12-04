package catalog

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
	"github.com/braedonsaunders/ether/internal/store"
)

// Le choix d'une bibliothèque l'emporte sur « uniquement les Alkodiques ».
func TestPSELibrarySources(t *testing.T) {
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
	// 1 : sans Alkodiques ; 2 : Alkodiques.
	for id := int64(1); id <= 2; id++ {
		if err := c.UpsertTitle(ctx, core.Title{Key: core.MovieKey(id), Type: core.TypeMovie, Title: "Film", Year: 2000, Released: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), Popularity: float64(id)}, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,1)`, int64(core.MovieKey(2))); err != nil {
		t.Fatal(err)
	}
	both, alko := []core.RatingKey{core.MovieKey(1), core.MovieKey(2)}, []core.RatingKey{core.MovieKey(2)}
	for _, global := range []bool{false, true} {
		restore := alkoonly.Override(alkoonly.Settings{Movies: global}, alkoonly.Available{Movies: true})
		follow := both
		if global {
			follow = alko
		}
		for choice, want := range map[string][]core.RatingKey{libopts.Follow: follow, libopts.Alko: alko, libopts.All: both} {
			for _, sort := range []core.SortOrder{core.SortTitle, core.SortPopularity} {
				c.PSEListsChanged()
				page, err := c.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: core.TypeMovie, PSESources: choice}, Sort: sort, Limit: 20})
				if err != nil {
					t.Fatal(err)
				}
				var got []core.RatingKey
				for _, item := range page.Items {
					got = append(got, item.Key)
				}
				slices.Sort(got)
				if !slices.Equal(got, want) || page.Total != len(want) {
					t.Errorf("global=%v choix=%q tri=%s : %v (total %d), attendu %v", global, choice, sort, got, page.Total, want)
				}
			}
		}
		// Rangées recommandées : le choix passe par le contexte.
		for choice, want := range map[string][]core.RatingKey{libopts.Follow: follow, libopts.Alko: alko, libopts.All: both} {
			got, err := c.PSEDiscoveryKeys(core.WithPSESources(ctx, choice), both)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Errorf("rangées global=%v choix=%q : %v, attendu %v", global, choice, got, want)
			}
		}
		restore()
	}
}

// Les titres ajoutés par un filtre plus large sont listés page par page.
func TestPSELangAdded(t *testing.T) {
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
	for id := int64(1); id <= 3; id++ {
		if err := c.UpsertTitle(ctx, core.Title{Key: core.MovieKey(id), Type: core.TypeMovie, Title: "Film", Year: 2000, Released: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,1)`, int64(core.MovieKey(2))); err != nil {
		t.Fatal(err)
	}
	with := core.Filter{Type: core.TypeMovie, PSESources: libopts.All}
	without := core.Filter{Type: core.TypeMovie, PSESources: libopts.Alko}
	items, total, err := c.PSELangAdded(ctx, with, without, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 1 || items[0].Key != core.MovieKey(3) || items[0].State != "never" {
		t.Fatalf("total %d, page %+v", total, items)
	}
}
