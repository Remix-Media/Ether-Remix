package themes

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

func yearPolicy() *VisibilityPolicy {
	return &VisibilityPolicy{Default: "show", Rules: []core.LibraryExclusion{{Action: "hide", MediaType: "mixed", Match: "all", Rules: []core.CollectionRule{{Field: "year", Op: "lte", Value: json.RawMessage(`2000`)}}}}}
}
func TestVisibilityPersistenceIsolationAndPreview(t *testing.T) {
	s, cols := newTest(t)
	ctx := t.Context()
	// Only local facts are used by the policy; no provider/network lookup.
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles (key INTEGER PRIMARY KEY,type TEXT,year INTEGER)`)
	if err != nil {
		t.Fatal(err)
	}
	keys := []core.RatingKey{core.MovieKey(1), core.MovieKey(2), core.ShowKey(3)}
	for i, k := range keys {
		typ, year := "movie", 1990+i*20
		if i == 2 {
			typ = "show"
		}
		if _, err = s.db.Exec(`INSERT INTO catalog_titles(key,type,year) VALUES(?,?,?)`, k, typ, year); err != nil {
			t.Fatal(err)
		}
	}
	cols.keys["1"] = keys
	cols.specs[0].MediaType = "mixed"
	a, err := s.Create(ctx, Library{Name: "Filtrée", Type: TypeMixed, Collections: []string{"1"}, Visibility: yearPolicy()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Create(ctx, Library{Name: "Complète", Type: TypeMixed, Collections: []string{"1"}})
	if err != nil {
		t.Fatal(err)
	}
	th := s.Themes()
	if got := frontend.PSEThemeKeys(ctx, s, th[0], nil); !reflect.DeepEqual(got, keys[1:]) {
		t.Fatalf("filtered %v", got)
	}
	if got := frontend.PSEThemeKeys(ctx, s, th[2], nil); !reflect.DeepEqual(got, keys) {
		t.Fatalf("other library %v", got)
	}
	// Old clients that omit the new policy must not erase it on rename.
	a.Visibility = nil
	a.Name = "Renommée"
	if _, err = s.Update(ctx, a); err != nil {
		t.Fatal(err)
	}
	if s.Libraries()[0].Visibility == nil {
		t.Fatal("policy lost")
	}
	payload := fmt.Sprintf(`{"type":"mixed","collections":["1"],"visibility":%s}`, visibilityJSON(yearPolicy()))
	rr := httptest.NewRecorder()
	s.Handler(nil, nil).ServeHTTP(rr, httptest.NewRequest("POST", "/visibility/preview", strings.NewReader(payload)))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"visible":2`) {
		t.Fatal(rr.Code, rr.Body.String())
	}
	if !reflect.DeepEqual(cols.keys["1"], keys) {
		t.Fatal("source collection mutated")
	}
	a.Visibility = &VisibilityPolicy{Default: "show"}
	if _, err = s.Update(ctx, a); err != nil {
		t.Fatal(err)
	}
	if got := frontend.PSEThemeKeys(ctx, s, s.Themes()[0], nil); !reflect.DeepEqual(got, keys) {
		t.Fatal("reset failed", got)
	}
}
func TestVisibilityFirstMatchAndValidation(t *testing.T) {
	s, _ := newTest(t)
	if _, err := s.Create(t.Context(), Library{Name: "Invalid", Type: TypeMovie, Collections: []string{"1"}, Visibility: &VisibilityPolicy{Default: "invalid"}}); err == nil {
		t.Fatal("invalid accepted")
	}
	p := yearPolicy()
	allow := p.Rules[0]
	allow.Action = "show"
	p.Rules = append([]core.LibraryExclusion{allow}, p.Rules...)
	f, err := compileVisibility(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Hidden(t.Context(), &core.Title{Type: core.TypeMovie, Year: 1990}) {
		t.Fatal("first match ignored")
	}
	p.Rules[0].Scope = "discovery"
	if _, err := compileVisibility(p); err == nil {
		t.Fatal("nonlocal scope accepted")
	}
}

func TestVisibilityChunkingAndMissingMetadata(t *testing.T) {
	s, _ := newTest(t)
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles (key INTEGER PRIMARY KEY,type TEXT,year INTEGER)`); err != nil {
		t.Fatal(err)
	}
	keys := make([]core.RatingKey, 405)
	for i := range keys {
		keys[i] = core.MovieKey(int64(i + 1))
		if _, err := s.db.Exec(`INSERT INTO catalog_titles(key,type,year) VALUES(?,'movie',?)`, keys[i], 1990+(i%2)*30); err != nil {
			t.Fatal(err)
		}
	}
	missing := core.MovieKey(999)
	keys = append(keys, missing)
	got, err := s.filterKeys(t.Context(), keys, yearPolicy())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 203 || got[len(got)-1] != missing {
		t.Fatalf("chunks/default: %d %v", len(got), got)
	}
	p := &VisibilityPolicy{Default: "hide", Rules: []core.LibraryExclusion{{Action: "show", MediaType: "movie", Match: "all", Rules: []core.CollectionRule{{Field: "year", Op: "gte", Value: json.RawMessage(`2000`)}}}}}
	got, err = s.filterKeys(t.Context(), keys, p)
	if err != nil || len(got) != 202 {
		t.Fatalf("allowlist %d %v", len(got), err)
	}
}

func TestAlkoAvailabilityIntersectsLibraryAndSurvivesReload(t *testing.T) {
	s, cols := newTest(t)
	t.Setenv("PSE_ALKO", "on")
	t.Setenv("PSE_ALKO_KEY", "test-key")
	t.Setenv("PSE_ALKO_URL", "http://alko.test")
	ctx := t.Context()
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles(key INTEGER PRIMARY KEY,type TEXT,year INTEGER)`)
	if err != nil {
		t.Fatal(err)
	}
	keys := []core.RatingKey{core.MovieKey(1), core.MovieKey(2), core.ShowKey(3)}
	for _, k := range keys {
		if _, err = s.db.Exec(`INSERT INTO catalog_titles(key,type,year) VALUES(?,?,2020)`, int64(k), "movie"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.db.Exec(`INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,0),(?,1)`, int64(keys[0]), int64(keys[2])); err != nil {
		t.Fatal(err)
	}
	cols.keys["1"] = keys
	cols.specs[0].MediaType = "mixed"
	l, err := s.Create(ctx, Library{Name: "Alko", Type: TypeMixed, Collections: []string{"1"}, Visibility: &VisibilityPolicy{Default: "show", Availability: "alko"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if s.Libraries()[0].Visibility.Availability != "alko" {
		t.Fatal("availability lost")
	}
	got, err := s.filterKeys(ctx, keys, l.Visibility)
	if err != nil || !reflect.DeepEqual(got, []core.RatingKey{keys[0], keys[2]}) {
		t.Fatalf("%v %v", got, err)
	}
	view, err := s.view(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view["libraries"].([]map[string]any)[0]["visibility"] == nil {
		t.Fatal("API omitted saved policy")
	}
	t.Setenv("PSE_ALKO", "off")
	got, err = s.filterKeys(ctx, keys, l.Visibility)
	if err != nil || len(got) != 0 {
		t.Fatalf("disabled: %v %v", got, err)
	}
}

func TestAllKeysIgnoresAvailabilityButKeepsVisibility(t *testing.T) {
	s, cols := newTest(t)
	ctx := t.Context()
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles(key INTEGER PRIMARY KEY,type TEXT,year INTEGER)`); err != nil {
		t.Fatal(err)
	}
	keys := []core.RatingKey{core.MovieKey(1), core.MovieKey(2), core.MovieKey(3)}
	for i, k := range keys {
		if _, err := s.db.Exec(`INSERT INTO catalog_titles(key,type,year) VALUES(?,'movie',?)`, k, 1990+i*20); err != nil {
			t.Fatal(err)
		}
	}
	cols.keys["1"] = keys
	policy := yearPolicy()
	policy.Availability = "alko"
	if _, err := s.Create(ctx, Library{Name: "Alko", Type: TypeMovie, Collections: []string{"1"}, Visibility: policy}); err != nil {
		t.Fatal(err)
	}
	if got := s.AllKeys(ctx, core.TypeMovie); !reflect.DeepEqual(got, keys[1:]) {
		t.Fatalf("priorities: %v", got)
	}
	if got := s.AllKeys(ctx, core.TypeShow); len(got) != 0 {
		t.Fatalf("wrong type: %v", got)
	}
	if s.Libraries()[0].Visibility.Availability != "alko" {
		t.Fatal("saved policy mutated")
	}
	if got := frontend.PSEThemeKeys(ctx, s, s.Themes()[0], nil); len(got) != 0 {
		t.Fatalf("client availability bypassed: %v", got)
	}
}
