package layouts_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/libraries"
	"github.com/braedonsaunders/ether/internal/personalize"
	"github.com/braedonsaunders/ether/internal/pse/layouts"
	"github.com/braedonsaunders/ether/internal/pse/themes"
	"github.com/braedonsaunders/ether/internal/store"
)

type portableHarness struct {
	db      *sql.DB
	service *layouts.Service
	handler http.Handler
	built   []int64
}

func newPortableHarness(t *testing.T, libs []core.PageLibrary) *portableHarness {
	t.Helper()
	ctx := t.Context()
	db := store.OpenTest(t)
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cols, err := collections.New(db, cat, nil)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := libraries.New(ctx, db, libraries.Options{})
	if err != nil {
		t.Fatal(err)
	}
	theme, err := themes.New(ctx, db, cols)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := personalize.New(personalize.Options{DB: db, Catalog: cat, Collections: cols, PageLibraries: func(_ context.Context) []core.PageLibrary { return libs }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.Close)
	for _, item := range libs {
		if item.ID < 3 {
			continue
		}
		if _, err := db.Exec(`INSERT INTO libraries(id,key,name,source,media_type,tabs,created_at,updated_at) VALUES(?,?,?,'catalogue',?,?,0,0)`,
			item.ID, fmt.Sprint(item.ID), item.Name, string(item.MediaType), string(wire(t, []core.LibraryTab{{Key: item.RowsTabs[0].Key, Label: item.RowsTabs[0].Label, Kind: core.TabRecommended}}))); err != nil {
			t.Fatal(err)
		}
	}
	h := &portableHarness{db: db}
	h.service = layouts.New(db, engine.LayoutTemplatePart(), lib.LayoutTemplatePart(), theme.LayoutTemplatePart(), cols.LayoutTemplatePart())
	hooks := engine.PortableLayoutHooks()
	cols.AddPortableLayoutHooks(&hooks)
	lib.AddPortableLayoutHooks(&hooks)
	hooks.BuildCollections = func(ctx context.Context, ids []int64) {
		for _, id := range ids {
			var n int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM collections_specs WHERE id=?`, id).Scan(&n); err != nil || n != 1 {
				t.Fatalf("collection must be committed before build: %d %v", n, err)
			}
		}
		h.built = append(h.built, ids...)
	}
	h.handler = h.service.Handler(hooks)
	return h
}

func wire(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (h *portableHarness) request(t *testing.T, method, path string, body any, status int) []byte {
	t.Helper()
	out := httptest.NewRecorder()
	h.handler.ServeHTTP(out, httptest.NewRequest(method, path, bytes.NewReader(wire(t, body))))
	if out.Code != status {
		t.Fatalf("%s %s: %d, want %d: %s", method, path, out.Code, status, out.Body.String())
	}
	return out.Body.Bytes()
}

func (h *portableHarness) collection(t *testing.T, id, owner int64, spec core.CollectionSpec) {
	t.Helper()
	collections.Normalize(&spec)
	if _, err := h.db.Exec(`INSERT INTO collections_specs(id,spec_json,owner_user_id) VALUES(?,?,?)`, id, string(wire(t, spec)), owner); err != nil {
		t.Fatal(err)
	}
}

func genre(name string) core.CollectionSpec {
	return core.CollectionSpec{Name: name, MediaType: "movie", Sources: []core.CollectionSource{{Kind: "catalog"}},
		Rules: []core.CollectionRule{{Field: "genre", Op: "in", Value: json.RawMessage(`["Drama"]`)}}, LocalOnly: true}
}

func library(id int64, name, tab string) core.PageLibrary {
	return core.PageLibrary{ID: core.LibraryID(id), Name: name, MediaType: core.TypeMovie,
		Caps:     []string{core.CapCatalogue, core.CapMovies, core.CapAdded},
		RowsTabs: []core.PageTab{{Key: tab, Label: "Pour vous"}}}
}

func TestPortableLayoutRoundTrip(t *testing.T) {
	origin := newPortableHarness(t, []core.PageLibrary{library(841, "Cinéma", "pour-vous"), library(842, "Scope supprimé", "recommended")})
	dest := newPortableHarness(t, []core.PageLibrary{library(941, "Cinéma", "recommandations")})

	project := genre("Soirée drame")
	project.Users = &core.UserTargets{IDs: []int64{826371}}
	project.ContentScope = []string{"library:841"}
	project.Description = "secret=confidentiel"
	project.Artwork = core.CollectionArtwork{Mode: "custom", URL: "https://private.example.test/image"}
	origin.collection(t, 451, 0, project)
	origin.collection(t, 452, 991, genre("Collection privée"))
	refused := genre("Flux distant")
	refused.Sources = []core.CollectionSource{{Kind: "rss", URL: "https://private.example.test/feed"}}
	origin.collection(t, 453, 0, refused)
	dest.collection(t, 741, 991, genre("Soirée drame")) // jamais une candidate
	dest.collection(t, 742, 0, refused)
	dest.collection(t, 743, 0, refused)

	row := func(id, kind, collection string) core.Row {
		r := core.Row{ID: id, Source: core.RowSource{Kind: kind}, Placement: core.RowPlacement{Mode: core.PlacementAuto}}
		if collection != "" {
			r.Source.Params = map[string]string{"collection": collection}
		}
		return r
	}
	shared := row("rcollection", "collection", "451")
	shared.ID = "roriginal"
	shared.Scope.Libraries = []core.LibraryID{841}
	shared.Placement.Audience = core.Audience{Mode: core.AudienceExcept, Viewers: []int64{826371}}
	private := row("rprivate0", "recently-added", "")
	private.Name = "Profil confidentiel"
	private.Placement.Audience = core.Audience{Mode: core.AudienceOnly, Viewers: []int64{826371}}
	scope := row("rmissing0", "recently-added", "")
	scope.Scope.Libraries = []core.LibraryID{842}
	plugin := row("rplugin00", "plugin:private-provider/list", "")
	cards := row("rcards000", "collection-cards", "")
	cards.Source.Params = map[string]string{"collections": core.SmartKey(451).String()}
	cards.CollectionPage = &core.CollectionPageLayout{Rows: []core.CollectionPageRow{{ID: "rchild000", Source: core.RowSource{Kind: "collection-popular", Params: map[string]string{"media": "library:841"}}}}}
	pages := []core.RowPage{
		{Key: core.PageHome, ListOrder: true, Rows: []core.Row{shared, private, scope, plugin, cards, row("rprivcol0", "collection", "452"), row("rremotec0", "collection", "453")},
			Variants: []core.PageVariant{{Viewer: 826371}}, ExcludedPicks: []core.PagePickExclusion{{Viewer: 826371, Hub: "private-hub"}}},
		{Key: core.LibraryPage(841, "pour-vous"), Rows: []core.Row{row("rrecent00", "recently-added", "")}},
	}
	d := map[string]json.RawMessage{
		"home":        wire(t, map[string]any{"pages": pages}),
		"libraries":   json.RawMessage(`[{"ID":841,"Name":"Cinéma","Sort":4}]`),
		"collections": wire(t, []any{map[string]any{"ID": 451, "Fields": project}}),
	}
	id, err := origin.service.Insert(t.Context(), origin.db, "Soirée", d)
	if err != nil {
		t.Fatal(err)
	}
	file := json.RawMessage(origin.request(t, "GET", "/"+id+"/export", nil, 200))
	for _, private := range []string{"826371", "451", "841", "private-provider", "https", "confidentiel", "roriginal", "rchild000", "Collection privée", "private-hub", "ownerUserId", "scopeRevisions"} {
		if bytes.Contains(file, []byte(private)) {
			t.Fatalf("export contains %q: %s", private, file)
		}
	}
	var analysis struct {
		References []struct {
			Ref         int
			Name, State string
			CanCreate   bool
			Candidates  []json.RawMessage
		}
		Warnings []string
	}
	if err := json.Unmarshal(dest.request(t, "POST", "/import/analyze", file, 200), &analysis); err != nil {
		t.Fatal(err)
	}
	if len(analysis.Warnings) == 0 {
		t.Fatal("missing warnings for plugin/private collection rows")
	}
	choices := map[int]string{}
	for _, r := range analysis.References {
		switch r.Name {
		case "Soirée drame":
			if r.State != "absent" || !r.CanCreate || len(r.Candidates) != 0 {
				t.Fatalf("catalog recipe: %+v", r)
			}
			choices[r.Ref] = "create"
		case "Flux distant":
			if r.State != "ambiguous" || r.CanCreate || len(r.Candidates) != 2 {
				t.Fatalf("remote match: %+v", r)
			}
			choices[r.Ref] = "skip"
		case "Cinéma":
			if r.State != "found" || len(r.Candidates) != 1 {
				t.Fatalf("library match: %+v", r)
			}
		case "Scope supprimé":
			if r.State != "absent" || r.CanCreate {
				t.Fatalf("missing library: %+v", r)
			}
			choices[r.Ref] = "skip"
		default:
			t.Fatalf("unexpected reference %+v", r)
		}
	}
	var result struct {
		Entry    layouts.Entry
		Warnings []string
	}
	request := map[string]any{"name": "Import", "choices": choices, "file": file}
	if err := json.Unmarshal(dest.request(t, "POST", "/import", request, 200), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) == 0 || len(dest.built) != 1 {
		t.Fatalf("result: %+v; builds: %v", result, dest.built)
	}
	cid := dest.built[0]
	if cid == 451 {
		t.Fatalf("collection id was reused: %d", cid)
	}
	_, imported, err := dest.service.Document(t.Context(), result.Entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Pages []core.RowPage }
	if err := json.Unmarshal(imported["home"], &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Pages) != 2 || len(doc.Pages[0].Rows) != 2 || doc.Pages[1].Key != "library:941/recommandations" {
		t.Fatalf("page references: %s", imported["home"])
	}
	rows := doc.Pages[0].Rows
	if rows[0].Placement.Audience.Mode != "" || rows[0].Source.Params["collection"] != strconv.FormatInt(cid, 10) ||
		len(rows[0].Scope.Libraries) != 1 || rows[0].Scope.Libraries[0] != 941 ||
		rows[1].Source.Params["collections"] != core.SmartKey(cid).String() ||
		rows[1].CollectionPage.Rows[0].Source.Params["media"] != "library:941" {
		t.Fatalf("row references: %s", imported["home"])
	}
	var raw string
	if err := dest.db.QueryRow(`SELECT spec_json FROM collections_specs WHERE id=?`, cid).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var sp core.CollectionSpec
	if err := json.Unmarshal([]byte(raw), &sp); err != nil {
		t.Fatal(err)
	}
	if len(sp.ContentScope) != 1 || sp.ContentScope[0] != "library:941" || len(sp.Rules) != 1 || sp.Users != nil || sp.Artwork.URL != "" {
		t.Fatalf("recreated spec: %s", raw)
	}
	history, err := dest.service.History(t.Context())
	if err != nil || len(history) != 0 {
		t.Fatalf("import applied the layout: %+v %v", history, err)
	}
	opt := layouts.Options{Parts: []string{layouts.PartHome}}
	plan, err := dest.service.Preview(t.Context(), result.Entry.ID, opt)
	if err != nil || len(plan.Items) == 0 {
		t.Fatalf("imported document failed normal planning: %+v %v", plan, err)
	}
	if err := dest.service.Apply(t.Context(), result.Entry.ID, opt, plan.Token); err != nil {
		t.Fatal(err)
	}
}

func TestPortableLayoutRejectsUnsafeRecipesAndRollsBack(t *testing.T) {
	dest := newPortableHarness(t, nil)
	const valid = `{"format":"ether-remix-layout","version":1,"name":"Famille","parts":["home"],
		"references":[{"name":"Films","kind":"collection","type":"movie","recipe":{"match":"all","refresh":"daily","rules":[{"field":"genre","op":"is","value":"Drama"}]}}],
		"pages":[{"rows":[{"id":"r00000001","source":{"kind":"collection","params":{"collection":"1"}},"scope":{},"look":{},"placement":{"mode":"auto","audience":{}}}]}]}`
	for name, replace := range map[string][2]string{
		"unknown":      {`"match":"all"`, `"match":"all","sources":[{"kind":"rss"}]`},
		"unknown rule": {`"op":"is"`, `"op":"is","token":"fake"`},
		"title":        {`"field":"genre"`, `"field":"title"`},
		"URL":          {`"value":"Drama"`, `"value":"https://private.example.test"`},
		"group":        {`{"field":"genre","op":"is","value":"Drama"}`, `{"field":"group","op":"is","value":[{"field":"rating","op":"gte","value":7,"token":"fake"}]}`},
		"invalid op":   {`"op":"is"`, `"op":"made-up"`},
	} {
		t.Run(name, func(t *testing.T) {
			file := json.RawMessage(strings.Replace(valid, replace[0], replace[1], 1))
			dest.request(t, "POST", "/import/analyze", file, 400)
			dest.request(t, "POST", "/import", map[string]any{"file": file, "name": "Import", "choices": map[int]string{1: "create"}}, 400)
		})
	}
	dest.request(t, "POST", "/import", map[string]any{"file": json.RawMessage(valid), "name": "Import", "choices": map[int]string{1: "5555"}}, 400)
	for i := range 50 {
		if _, err := dest.service.Insert(t.Context(), dest.db, fmt.Sprint(i), nil); err != nil {
			t.Fatal(err)
		}
	}
	body := dest.request(t, "POST", "/import", map[string]any{"file": json.RawMessage(valid), "name": "Import", "choices": map[int]string{1: "create"}}, 400)
	if !bytes.Contains(body, []byte("limite de 50")) {
		t.Fatalf("unexpected failure: %s", body)
	}
	var count int
	if err := dest.db.QueryRow(`SELECT COUNT(*) FROM collections_specs`).Scan(&count); err != nil || count != 0 || len(dest.built) != 0 {
		t.Fatalf("failed import left collections or build requests: %d %v %v", count, err, dest.built)
	}
}
