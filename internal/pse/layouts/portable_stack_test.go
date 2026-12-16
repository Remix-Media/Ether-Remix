package layouts_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestPortableStackCreatesLibrariesAndSplitsKids(t *testing.T) {
	origin := newPortableHarness(t, []core.PageLibrary{library(841, "Familiaux", "recommended")})
	dest := newPortableHarness(t, nil)

	rules := `[{"name":"Famille","action":"show","mediaType":"movie","match":"all","rules":[{"field":"genre","op":"in","value":["Family"]}]}]`
	if _, err := origin.db.Exec(`UPDATE libraries SET rules=?,visibility_default='hide' WHERE id=841`, rules); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct {
		db  *portableHarness
		sql string
	}{
		{origin, `INSERT INTO auth_users(id,username,allowed_libraries,created_at,updated_at) VALUES(7001,'kid','[841]',0,0)`},
		{dest, `INSERT INTO auth_users(id,username,allowed_libraries,created_at,updated_at) VALUES(8002,'loulou','[1]',0,0)`},
	} {
		if _, err := q.db.db.Exec(q.sql); err != nil {
			t.Fatal(err)
		}
	}
	trending := core.CollectionSpec{Name: "Tendances", MediaType: "movie", Sources: []core.CollectionSource{{Kind: "tmdbList", List: "trending_week", MediaType: "movie"}}}
	origin.collection(t, 451, 0, trending)
	origin.collection(t, 452, 0, genre("Pour les grands"))
	row := func(id, collection string, audience core.Audience) core.Row {
		return core.Row{ID: id, Source: core.RowSource{Kind: "collection", Params: map[string]string{"collection": collection}},
			Placement: core.RowPlacement{Mode: core.PlacementAuto, Audience: audience}}
	}
	fixed := true
	page := core.RowPage{Key: core.PageHome, Rows: []core.Row{
		row("rkids0001", "451", core.Audience{Mode: core.AudienceOnly, Viewers: []int64{7001}}),
		row("radults01", "452", core.Audience{Mode: core.AudienceExcept, Viewers: []int64{7001}}),
	}, Variants: []core.PageVariant{{Viewer: 7001, OnlyFixed: &fixed}}}
	if _, err := origin.db.Exec(`INSERT INTO personalize_pages(page,document,revision) VALUES('home',?,1)`, string(wire(t, page))); err != nil {
		t.Fatal(err)
	}
	var entries []struct{ ID string }
	body := map[string]any{"name": "Famille", "parts": []string{"home", "libraries", "collections"}}
	if err := json.Unmarshal(origin.request(t, "POST", "/", body, 200), &entries); err != nil {
		t.Fatal(err)
	}
	raw := origin.request(t, "GET", "/"+entries[0].ID+"/export?kid=7001", nil, 200)
	for _, private := range []string{"7001", `"kid"`} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("export leaks %s: %s", private, raw)
		}
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var analysis struct {
		Kids       bool
		References []struct {
			Ref       int
			Kind      string
			State     string
			CanCreate bool
		}
	}
	packed := map[string][]byte{"packed": raw}
	if err := json.Unmarshal(dest.request(t, "POST", "/import/analyze", packed, 200), &analysis); err != nil {
		t.Fatal(err)
	}
	if !analysis.Kids {
		t.Fatalf("kids rows not announced: %s", raw)
	}
	choices := map[int]string{}
	for _, r := range analysis.References {
		if r.State == "absent" {
			if !r.CanCreate {
				t.Fatalf("reference cannot be created: %+v in %s", r, raw)
			}
			choices[r.Ref] = "create"
		}
	}
	var imported struct {
		Entry    struct{ ID string }
		Warnings []string
	}
	if err := json.Unmarshal(dest.request(t, "POST", "/import", map[string]any{"file": file, "name": "Famille", "choices": choices, "kid": 8002}, 200), &imported); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(imported.Warnings, " "), "À ouvrir au profil enfant : Familiaux") {
		t.Fatalf("missing kids note: %v", imported.Warnings)
	}
	hidden := func() bool {
		t.Helper()
		var h bool
		if err := dest.db.QueryRow(`SELECT hidden FROM libraries WHERE name='Familiaux'`).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	if !hidden() {
		t.Fatal("a created library must stay hidden until the template is applied")
	}
	opt := map[string]any{"parts": []string{"home", "libraries", "collections"}}
	var plan struct{ Token string }
	if err := json.Unmarshal(dest.request(t, "POST", "/"+imported.Entry.ID+"/plan", opt, 200), &plan); err != nil {
		t.Fatal(err)
	}
	opt["token"] = plan.Token
	var history []struct{ ID string }
	if err := json.Unmarshal(dest.request(t, "POST", "/"+imported.Entry.ID+"/apply", opt, 200), &history); err != nil {
		t.Fatal(err)
	}
	if hidden() {
		t.Fatal("applying must publish the created library")
	}
	var stored string
	if err := dest.db.QueryRow(`SELECT document FROM personalize_pages WHERE page='home'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	var applied core.RowPage
	if err := json.Unmarshal([]byte(stored), &applied); err != nil {
		t.Fatal(err)
	}
	modes := map[string]int{}
	for _, r := range applied.Rows {
		a := r.Placement.Audience
		if len(a.Viewers) == 1 && a.Viewers[0] == 8002 {
			modes[a.Mode]++
		}
	}
	if modes[core.AudienceOnly] != 1 || modes[core.AudienceExcept] != 1 {
		t.Fatalf("audiences not mapped to the chosen profile: %s", stored)
	}
	if v := applied.VariantFor(8002); v == nil || v.OnlyFixed == nil || !*v.OnlyFixed {
		t.Fatalf("kids home is not limited to its rows: %s", stored)
	}
	var rights string
	if err := dest.db.QueryRow(`SELECT allowed_libraries FROM auth_users WHERE id=8002`).Scan(&rights); err != nil || rights != "[1]" {
		t.Fatalf("rights changed: %q %v", rights, err)
	}
	dest.request(t, "POST", "/history/"+history[0].ID+"/undo", map[string]any{}, 200)
	if !hidden() {
		t.Fatal("undo must hide the created library again")
	}
	if err := json.Unmarshal(dest.request(t, "POST", "/import", map[string]any{"file": file, "name": "Famille", "kid": 8002}, 200), &imported); err != nil {
		t.Fatal(err)
	}
	delete(opt, "token")
	if err := json.Unmarshal(dest.request(t, "POST", "/"+imported.Entry.ID+"/plan", opt, 200), &plan); err != nil {
		t.Fatal(err)
	}
	opt["token"] = plan.Token
	dest.request(t, "POST", "/"+imported.Entry.ID+"/apply", opt, 200)
	if hidden() {
		t.Fatal("installing again after an undo must publish the library")
	}

	// Without a kids profile: the rest is installed, adult rows go to everyone.
	alone := newPortableHarness(t, nil)
	var plain struct {
		Entry    struct{ ID string }
		Warnings []string
	}
	if err := json.Unmarshal(alone.request(t, "POST", "/import", map[string]any{"file": file, "name": "Famille", "choices": choices}, 200), &plain); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(plain.Warnings, " "), "profil enfant") {
		t.Fatalf("kids note shown without a kids profile: %v", plain.Warnings)
	}
	delete(opt, "token")
	if err := json.Unmarshal(alone.request(t, "POST", "/"+plain.Entry.ID+"/plan", opt, 200), &plan); err != nil {
		t.Fatal(err)
	}
	opt["token"] = plan.Token
	alone.request(t, "POST", "/"+plain.Entry.ID+"/apply", opt, 200)
	var visible bool
	if err := alone.db.QueryRow(`SELECT hidden=0 FROM libraries WHERE name='Familiaux'`).Scan(&visible); err != nil || !visible {
		t.Fatalf("library not installed without a kids profile: %v", err)
	}
	if err := alone.db.QueryRow(`SELECT document FROM personalize_pages WHERE page='home'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	var home core.RowPage
	if err := json.Unmarshal([]byte(stored), &home); err != nil {
		t.Fatal(err)
	}
	collectionRows := 0
	for _, r := range home.Rows {
		if mode := r.Placement.Audience.Mode; mode == core.AudienceOnly || mode == core.AudienceExcept {
			t.Fatalf("row reserved to a profile without a kids profile: %s", stored)
		}
		if r.Source.Kind == "collection" {
			collectionRows++
		}
	}
	if collectionRows != 1 || len(home.Variants) != 0 {
		t.Fatalf("expected the adults row only, for everyone: %s", stored)
	}
}
