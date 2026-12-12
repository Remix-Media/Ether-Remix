package personalize

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestImportedEtherSlotsAllowJukeboxWithoutLosingLayout(t *testing.T) {
	h := newHarness(t, nil)
	for key, template := range map[core.PageKey][]templateRow{core.PageHome: homeTemplate, core.LibraryPage(1, "recommended"): moviesTemplate, core.LibraryPage(2, "recommended"): showsTemplate} {
		original := core.RowPage{Key: key, Rows: starterRows(key, template)}
		original.Rows[2].Placement.Mode = core.PlacementHide
		original.Rows[3].Name = "Custom label"
		original.Variants = []core.PageVariant{{Viewer: 42, Rows: []core.RowOverride{{Row: original.Rows[3].ID, Placement: &core.RowPlacement{Mode: core.PlacementHide}}}}}
		imported := clonePage(original)
		for i := range imported.Rows {
			if i > 1 {
				imported.Rows[i].Source = core.RowSource{Kind: "picked-by-ether"}
			}
		}
		raw, _ := json.Marshal(imported)
		if _, err := h.db.ExecContext(t.Context(), `INSERT INTO personalize_pages(page,document,revision) VALUES(?,?,7) ON CONFLICT(page) DO UPDATE SET document=excluded.document,revision=7`, string(key), string(raw)); err != nil {
			t.Fatal(err)
		}
		pages, err := h.e.store.loadPages(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var stored string
		if err := h.db.QueryRowContext(t.Context(), `SELECT document FROM personalize_pages WHERE page=?`, string(key)).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != string(raw) {
			t.Fatal("reading rewrote imported page")
		}
		loaded := pages[key]
		if !reflect.DeepEqual(loaded.Rows, original.Rows) {
			t.Fatalf("layout changed: %+v", loaded.Rows)
		}
		if loaded.Revision != 7 || !reflect.DeepEqual(loaded.Variants, original.Variants) {
			t.Fatal("revision or overrides changed")
		}
		h.e.mu.Lock()
		h.e.pages = pages
		h.e.mu.Unlock()
	}
	sp := core.CollectionSpec{ID: "42", Name: "Jukebox", MediaType: "mixed"}
	if err := h.e.PublishRemixRows(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	if err := h.e.PublishRemixRows(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, _ := h.e.Page(t.Context(), core.PageHome)
	n := 0
	for _, row := range page.Rows {
		if row.Source.Kind == SourceCollection && row.Source.Param("collection", "") == "42" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("collection rows=%d", n)
	}
}

func TestNormalizeImportedSlotKeepsUnknownSourcesInvalid(t *testing.T) {
	h := newHarness(t, nil)
	page := core.RowPage{Key: core.PageHome, Rows: []core.Row{{ID: "r12345678", Source: core.RowSource{Kind: "picked-by-ether"}, Placement: core.RowPlacement{Mode: core.PlacementHide}}}}
	got, err := h.e.NormalizePage(t.Context(), page)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows[0].Source.Kind != KindTop10 || got.Rows[0].ID != "r12345678" || got.Rows[0].Placement.Mode != core.PlacementHide {
		t.Fatal("slot not preserved")
	}
	if page.Rows[0].Source.Kind != "picked-by-ether" {
		t.Fatal("input mutated")
	}
	page.Rows[0].Source.Kind = "invalid-source"
	if _, err := h.e.NormalizePage(t.Context(), page); err == nil {
		t.Fatal("unknown source accepted")
	}
}

type stalledListCatalog struct {
	*fakeCatalog
	calls map[string]int
}

func (c stalledListCatalog) List(ctx context.Context, name string, typ core.MediaType, _ int) ([]core.Title, error) {
	if c.calls != nil {
		c.calls[name+":"+string(typ)]++
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestPersonalizationSurvivesUnavailableTrendLists(t *testing.T) {
	h := newHarness(t, func(o *Options) {
		o.SourceTimeout = 5 * time.Millisecond
		o.BuildTimeout = 2 * time.Second
		o.Catalog = stalledListCatalog{fakeCatalog: o.Catalog.(*fakeCatalog)}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := h.e.Rebuild(ctx, &core.User{ID: 293}); err != nil {
		t.Fatalf("unavailable charts aborted model: %v", err)
	}
	h.e.mu.Lock()
	model := h.e.models[293]
	h.e.mu.Unlock()
	if model == nil || len(model.rows) == 0 {
		t.Fatal("no usable model from local candidates")
	}
}

func TestFailedTrendListIsNotRetriedForDifferentWindows(t *testing.T) {
	calls := map[string]int{}
	e := &Engine{catalog: stalledListCatalog{calls: calls}, log: slog.Default(), opts: Options{SourceTimeout: time.Millisecond}}
	b := &builder{e: e, ctx: t.Context(), memo: map[string][]core.Title{}}
	for _, n := range []int{20, 40, 100, 200} {
		b.list("trending_day", core.TypeMovie, n)
	}
	if calls["trending_day:movie"] != 1 {
		t.Fatalf("calls: %v", calls)
	}
	// A later build gets a fresh chance to fetch the source.
	b.memo = map[string][]core.Title{}
	b.list("trending_day", core.TypeMovie, 20)
	if calls["trending_day:movie"] != 2 {
		t.Fatalf("source not retried on next build: %v", calls)
	}
}
