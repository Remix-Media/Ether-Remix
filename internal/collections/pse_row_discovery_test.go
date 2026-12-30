package collections_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/core"
)

// Les rangées qui ne lisent que le début d'une collection appliquent le filtre
// Remix comme la liste entière, et vont chercher plus loin quand les premiers
// titres sont écartés.
func TestPSEDiscoveryFiltersRowsReadFromTheirBeginning(t *testing.T) {
	const total, hidden = 200, 100
	first := core.MovieKey(700000 + hidden)
	e := newEnv(t, withOpts(collections.WithPSEDiscovery(func(_ context.Context, keys []core.RatingKey) ([]core.RatingKey, error) {
		var out []core.RatingKey
		for _, key := range keys {
			if key.TMDB() < 700000 || key.TMDB() >= first.TMDB() {
				out = append(out, key)
			}
		}
		return out, nil
	})))
	var titles []core.Title
	for i := range total {
		id := int64(700000 + i)
		titles = append(titles, core.Title{Key: core.MovieKey(id), Type: core.TypeMovie, IDs: core.IDs{TMDB: id}, Title: fmt.Sprintf("Opera %d", i),
			Genres: []string{"Opera"}, Popularity: float64(5000 - i), Year: 1990, Released: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), PosterPath: "/o.jpg"})
	}
	if err := e.cat.UpsertDetailedTitles(e.ctx, titles); err != nil {
		t.Fatal(err)
	}
	create := func(name, op string, value any) *core.CollectionSpec {
		raw, _ := json.Marshal(value)
		sp := spec(name, "movie", catalogSource(), core.CollectionRule{Field: "genre", Op: op, Value: raw})
		sp.LocalOnly = true
		created, err := e.svc.CreateSpec(e.ctx, sp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.Rebuild(e.ctx, created.ID); err != nil {
			t.Fatal(err)
		}
		return created
	}
	check := func(t *testing.T, items []core.Title) {
		t.Helper()
		if len(items) == 0 || items[0].Key != first {
			t.Fatalf("la rangée ne commence pas au premier titre autorisé : %d titres, %v", len(items), items)
		}
		for i, item := range items {
			if want := core.MovieKey(first.TMDB() + int64(i)); item.Key != want {
				t.Fatalf("titre %d : %v, attendu %v", i, item.Key, want)
			}
		}
	}
	// « in » avec une liste : collection ordinaire enregistrée. « is » : genre seul.
	for name, created := range map[string]*core.CollectionSpec{
		"enregistrée": create("Opéras", "in", []string{"Opera"}),
		"genre":       create("Genre Opéra", "is", "Opera"),
	} {
		t.Run(name, func(t *testing.T) {
			row, err := e.svc.LayoutPublishedRow(e.ctx, nil, core.HubContext{}, created.ID)
			if err != nil || row == nil {
				t.Fatalf("rangée : %v, %v", row, err)
			}
			if len(row.Hub.Items) != 24 || !row.Hub.More {
				t.Fatalf("rangée : %d titres, suite %t", len(row.Hub.Items), row.Hub.More)
			}
			check(t, row.Hub.Items)
			id, err := strconv.ParseInt(created.ID, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			key := core.SmartKey(id)
			windows, err := e.svc.CollectionSelectionWindows(e.ctx, nil, []core.RatingKey{key}, 13)
			if err != nil {
				t.Fatal(err)
			}
			if len(windows[key].Items) != 13 {
				t.Fatalf("début : %d titres", len(windows[key].Items))
			}
			check(t, windows[key].Items)
		})
	}
}
