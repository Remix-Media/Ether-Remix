package personalize

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	// PSE-HOOK: modèles de disposition — voir docs/pse/FORK.fr.md
	"github.com/braedonsaunders/ether/internal/pse/layouts"
)

var homeOnly = layouts.Options{Parts: []string{layouts.PartHome}}

func templateTestRow(kind string, audience core.Audience) core.Row {
	return core.Row{Source: core.RowSource{Kind: kind}, Placement: core.RowPlacement{Mode: core.PlacementAuto, Audience: audience}}
}

func saveTemplate(t *testing.T, s *layouts.Service, name string, opt layouts.Options) string {
	t.Helper()
	if e := s.Save(t.Context(), name, "", opt); e != nil {
		t.Fatal(e)
	}
	entries, e := s.List(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range entries {
		if x.Name == name {
			return x.ID
		}
	}
	t.Fatal("template not listed")
	return ""
}

func applyTemplate(t *testing.T, s *layouts.Service, id string, opt layouts.Options) *layouts.Plan {
	t.Helper()
	plan, e := s.Preview(t.Context(), id, opt)
	if e != nil {
		t.Fatal(e)
	}
	if e := s.Apply(t.Context(), id, opt, plan.Token); e != nil {
		t.Fatal(e)
	}
	return plan
}

func shownKinds(t *testing.T, h *harness, viewer int64) []string {
	t.Helper()
	p, _ := h.e.Page(t.Context(), core.PageHome)
	out := []string{}
	for _, row := range visiblePageRows(p, viewer) {
		out = append(out, row.Source.Kind)
	}
	return out
}

func TestTemplateRefreshesLiveHomeAndUndoes(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	s := layouts.New(h.db, h.e.LayoutTemplatePart())
	a := DefaultPage(core.PageHome)
	a.Rows = []core.Row{templateTestRow(KindTrending, core.Audience{}), templateTestRow(KindContinue, core.Audience{})}
	a, e := h.e.SavePage(ctx, a)
	if e != nil {
		t.Fatal(e)
	}
	id := saveTemplate(t, s, "A", homeOnly)
	a.Rows = a.Rows[1:]
	if _, e := h.e.SavePage(ctx, a); e != nil {
		t.Fatal(e)
	}
	before, _ := h.e.Page(ctx, core.PageHome)
	plan := applyTemplate(t, s, id, homeOnly)
	if !slices.ContainsFunc(plan.Changes, func(c layouts.Change) bool { return c.Kind == "added" }) {
		t.Fatalf("preview misses the added row: %+v", plan.Changes)
	}
	if got := shownKinds(t, h, 0); !slices.Equal(got, []string{KindTrending, KindContinue}) {
		t.Fatalf("live home retained stale layout: %v", got)
	}
	// An editor opened before the application must not save over it.
	if _, e := h.e.SavePage(ctx, before); e == nil {
		t.Fatal("stale editor overwrote the template")
	}
	history, _ := s.History(ctx)
	if e := s.Undo(ctx, history[0].ID); e != nil {
		t.Fatal(e)
	}
	got, _ := h.e.Page(ctx, core.PageHome)
	if !reflect.DeepEqual(got.Rows, before.Rows) {
		t.Fatalf("undo: %+v want %+v", got.Rows, before.Rows)
	}
}

func TestTemplateUndoRemovesACreatedPage(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	s := layouts.New(h.db, h.e.LayoutTemplatePart())
	a := DefaultPage(core.PageHome)
	a.Rows = []core.Row{templateTestRow(KindTrending, core.Audience{})}
	if _, e := h.e.SavePage(ctx, a); e != nil {
		t.Fatal(e)
	}
	id := saveTemplate(t, s, "A", homeOnly)
	if e := h.e.ResetPage(ctx, core.PageHome); e != nil {
		t.Fatal(e)
	}
	applyTemplate(t, s, id, homeOnly)
	history, _ := s.History(ctx)
	if e := s.Undo(ctx, history[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, saved := h.e.Page(ctx, core.PageHome); saved {
		t.Fatal("undo left the page saved")
	}
}

func TestTemplateForEveryoneKeepsProfiles(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	s := layouts.New(h.db, h.e.LayoutTemplatePart())
	a := DefaultPage(core.PageHome)
	a.Rows = []core.Row{templateTestRow(KindTrending, core.Audience{}), templateTestRow(KindContinue, core.Audience{})}
	a, e := h.e.SavePage(ctx, a)
	if e != nil {
		t.Fatal(e)
	}
	id := saveTemplate(t, s, "A", homeOnly)
	a.Rows = append(a.Rows, templateTestRow(KindUpNext, core.Audience{Mode: core.AudienceOnly, Viewers: []int64{7}}))
	a.Rows[0].Placement.Audience = core.Audience{Mode: core.AudienceExcept, Viewers: []int64{7}}
	hide := core.RowPlacement{Mode: core.PlacementHide}
	a.Variants = []core.PageVariant{{Viewer: 8, Rows: []core.RowOverride{{Row: a.Rows[1].ID, Placement: &hide}}}}
	slices.Reverse(a.Rows[:2])
	if _, e = h.e.SavePage(ctx, a); e != nil {
		t.Fatal(e)
	}
	applyTemplate(t, s, id, homeOnly)
	for viewer, want := range map[int64][]string{
		0: {KindTrending, KindContinue},
		7: {KindContinue, KindUpNext},
		8: {KindTrending},
	} {
		if got := shownKinds(t, h, viewer); !slices.Equal(got, want) {
			t.Errorf("viewer %d: %v, want %v", viewer, got, want)
		}
	}
	reset := homeOnly
	reset.ResetPersonal = true
	applyTemplate(t, s, id, reset)
	for _, viewer := range []int64{0, 7, 8} {
		if got := shownKinds(t, h, viewer); !slices.Equal(got, []string{KindTrending, KindContinue}) {
			t.Errorf("after reset, viewer %d: %v", viewer, got)
		}
	}
}

func TestTemplateForOneProfileLeavesTheOthers(t *testing.T) {
	for _, listOrder := range []bool{true, false} {
		h := newHarness(t, nil)
		ctx := t.Context()
		s := layouts.New(h.db, h.e.LayoutTemplatePart())
		a := core.RowPage{Key: core.PageHome, ListOrder: listOrder, Rows: []core.Row{
			templateTestRow(KindTrending, core.Audience{}),
			templateTestRow(KindUpNext, core.Audience{}),
		}}
		a, e := h.e.SavePage(ctx, a)
		if e != nil {
			t.Fatal(e)
		}
		id := saveTemplate(t, s, "A", homeOnly)
		a.Rows = []core.Row{a.Rows[1], templateTestRow(KindContinue, core.Audience{}), templateTestRow(KindWatchlist, core.Audience{Mode: core.AudienceOnly, Viewers: []int64{9}})}
		if _, e = h.e.SavePage(ctx, a); e != nil {
			t.Fatal(e)
		}
		before, _ := h.e.Page(ctx, core.PageHome)
		common, other := shownKinds(t, h, 0), shownKinds(t, h, 9)
		opt := homeOnly
		opt.Viewers = []int64{7}
		applyTemplate(t, s, id, opt)
		if got := shownKinds(t, h, 7); !slices.Equal(got, []string{KindTrending, KindUpNext}) {
			t.Fatalf("listOrder=%v profile 7: %v", listOrder, got)
		}
		if got := shownKinds(t, h, 0); !slices.Equal(got, common) {
			t.Fatalf("listOrder=%v common changed: %v, was %v", listOrder, got, common)
		}
		if got := shownKinds(t, h, 9); !slices.Equal(got, other) {
			t.Fatalf("listOrder=%v profile 9 changed: %v, was %v", listOrder, got, other)
		}
		history, _ := s.History(ctx)
		if e := s.Undo(ctx, history[0].ID); e != nil {
			t.Fatal(e)
		}
		got, _ := h.e.Page(ctx, core.PageHome)
		if !reflect.DeepEqual(got.Rows, before.Rows) || got.VariantFor(7) != nil {
			t.Fatalf("listOrder=%v undo: %+v", listOrder, got)
		}
	}
}

func TestTemplateCapturedFromAProfile(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	s := layouts.New(h.db, h.e.LayoutTemplatePart())
	a := DefaultPage(core.PageHome)
	a.Rows = []core.Row{
		templateTestRow(KindTrending, core.Audience{Mode: core.AudienceExcept, Viewers: []int64{7}}),
		templateTestRow(KindContinue, core.Audience{}),
		templateTestRow(KindUpNext, core.Audience{Mode: core.AudienceOnly, Viewers: []int64{7}}),
	}
	if _, e := h.e.SavePage(ctx, a); e != nil {
		t.Fatal(e)
	}
	id := saveTemplate(t, s, "Enfant", layouts.Options{Parts: []string{layouts.PartHome}, Source: 7})
	_, d, e := s.Document(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	var doc templatePages
	if e := json.Unmarshal(d["home"], &doc); e != nil {
		t.Fatal(e)
	}
	p := doc.Pages[0]
	if len(p.Rows) != 2 || p.Rows[0].Source.Kind != KindContinue || p.Rows[1].Source.Kind != KindUpNext || len(p.Variants) != 0 {
		t.Fatalf("capture: %+v", p)
	}
	for _, row := range p.Rows {
		if row.Placement.Audience.Mode != core.AudienceEveryone || len(row.Placement.Audience.Viewers) != 0 {
			t.Fatalf("capture names a profile: %+v", row)
		}
	}
}

func TestLegacyTemplateConvertsToPages(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	s := layouts.New(h.db, h.e.LayoutTemplatePart())
	if _, e := h.db.Exec(`INSERT INTO pse_layouts_templates(id,name,document,created_at) VALUES('old','Old',?,1)`,
		`{"home":{"global":[{"section":"home","rows":[{"row":"continue","status":"off"}]}],"viewers":[]}}`); e != nil {
		t.Fatal(e)
	}
	applyTemplate(t, s, "old", homeOnly)
	p, ok := h.e.Page(ctx, core.PageHome)
	if !ok || slices.ContainsFunc(visiblePageRows(p, 0), func(row core.Row) bool { return row.Source.Kind == KindContinue }) {
		t.Fatalf("legacy template lost: %+v", p)
	}
}

func TestLegacyTemplateRetainsCollectionRowsAndCurrentAudience(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	if _, err := h.db.Exec(`CREATE TABLE IF NOT EXISTS collections_specs(id INTEGER PRIMARY KEY,slug TEXT NOT NULL DEFAULT '',spec_json TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`INSERT INTO collections_specs(id,spec_json) VALUES(42,'{"name":"Selection","mediaType":"movie","enabled":true,"users":[7]}')`); err != nil {
		t.Fatal(err)
	}
	raw, err := h.e.prepareLegacyTemplate(ctx, []byte(`{"global":[],"viewers":[]}`), map[string]json.RawMessage{
		"collections": []byte(`[{"ID":42,"Fields":{"enabled":true},"Targets":{"homeRow":true,"schedule":{"days":[6],"devices":["tv"]}}}]`),
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc templatePages
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var found *core.Row
	for _, page := range doc.Pages {
		for i := range page.Rows {
			if page.Key == core.PageHome && page.Rows[i].Source.Params["collection"] == "42" {
				found = &page.Rows[i]
			}
		}
	}
	if found == nil || found.Placement.Audience.Mode != core.AudienceOnly || len(found.Placement.Audience.Viewers) != 1 || found.Placement.Audience.Viewers[0] != 7 || found.Placement.When == nil || len(found.Placement.When.Days) != 1 || found.Placement.When.Days[0] != 6 {
		t.Fatalf("legacy placement lost: %+v", found)
	}
}

func TestTemplateKeepsARowAProfilePinned(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	s := layouts.New(h.db, h.e.LayoutTemplatePart())
	a := DefaultPage(core.PageHome)
	a.Rows = []core.Row{templateTestRow(KindTrending, core.Audience{})}
	a, e := h.e.SavePage(ctx, a)
	if e != nil {
		t.Fatal(e)
	}
	id := saveTemplate(t, s, "A", homeOnly)
	a.Rows = append(a.Rows, templateTestRow(KindContinue, core.Audience{}))
	if a, e = h.e.SavePage(ctx, a); e != nil {
		t.Fatal(e)
	}
	pin := core.RowPlacement{Mode: core.PlacementPinned, Position: 1, Audience: core.Audience{Mode: core.AudienceEveryone}}
	a.Variants = []core.PageVariant{{Viewer: 8, Rows: []core.RowOverride{{Row: a.Rows[1].ID, Placement: &pin}}}}
	if _, e = h.e.SavePage(ctx, a); e != nil {
		t.Fatal(e)
	}
	applyTemplate(t, s, id, homeOnly)
	if got := shownKinds(t, h, 0); !slices.Equal(got, []string{KindTrending}) {
		t.Fatalf("common: %v", got)
	}
	if got := shownKinds(t, h, 8); !slices.Equal(got, []string{KindContinue, KindTrending}) {
		t.Fatalf("profile that pinned the row: %v", got)
	}
}

func TestTemplateChangesOnlyFixedForAProfile(t *testing.T) {
	h := newHarness(t, nil)
	ctx := t.Context()
	s := layouts.New(h.db, h.e.LayoutTemplatePart())
	a := DefaultPage(core.PageHome)
	a.Rows = []core.Row{templateTestRow(KindTrending, core.Audience{})}
	fixed := true
	a.OnlyFixed = &fixed
	a, e := h.e.SavePage(ctx, a)
	if e != nil {
		t.Fatal(e)
	}
	id := saveTemplate(t, s, "A", homeOnly)
	fixed = false
	a.OnlyFixed = &fixed
	if _, e = h.e.SavePage(ctx, a); e != nil {
		t.Fatal(e)
	}
	opt := homeOnly
	opt.Viewers = []int64{7}
	applyTemplate(t, s, id, opt)
	p, _ := h.e.Page(ctx, core.PageHome)
	if !onlyFixedFor(p, 7) || onlyFixedFor(p, 0) {
		t.Fatalf("fixed rows only not applied to the profile: %+v", p)
	}
}
