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

func TestAlkoCatalogueIndependentUnlimitedAndPersistent(t *testing.T) {
	s, cols := newTest(t)
	ctx := t.Context()
	t.Setenv("PSE_ALKO", "on")
	t.Setenv("PSE_ALKO_KEY", "test-key")
	t.Setenv("PSE_ALKO_URL", "http://alko.test")
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS catalog_titles(key INTEGER PRIMARY KEY,type TEXT,year INTEGER)`); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := int64(1); i <= 6001; i++ {
		k := core.MovieKey(i)
		if _, err := tx.Exec(`INSERT INTO catalog_titles(key,type,year) VALUES(?,'movie',2020)`, k); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`INSERT INTO pse_alko_titles(title_key) VALUES(?)`, k); err != nil {
			t.Fatal(err)
		}
	}
	show := core.ShowKey(8)
	if _, err := tx.Exec(`INSERT INTO catalog_titles(key,type,year) VALUES(?,'show',1990)`, show); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO pse_alko_titles(title_key,episodes) VALUES(?,1),(?,0)`, show, core.MovieKey(99999)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	cols.keys["1"] = []core.RatingKey{core.MovieKey(1), core.MovieKey(90000)}
	lib, err := s.Create(ctx, Library{Name: "Intégrale", Type: TypeMixed, ContentMode: ContentAlko})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		parts := s.Themes()
		if len(parts) != 2 || parts[0].LibraryKeys == nil || !parts[0].VisibleTo(&core.User{ID: 1}) {
			t.Fatalf("missing parts: %+v", parts)
		}
		if got := frontend.PSEThemeKeys(ctx, s, parts[0], nil); len(got) != want {
			t.Fatalf("movies=%d want=%d", len(got), want)
		}
		if got := frontend.PSEThemeKeys(ctx, s, parts[1], nil); !reflect.DeepEqual(got, []core.RatingKey{show}) {
			t.Fatalf("shows=%v", got)
		}
	}
	check(6001)
	if len(s.Themes()[0].Rows) != 0 {
		t.Fatal("unexpected recommendations")
	}
	lib.AllLanguages = true
	if _, err := s.Update(ctx, lib); err != nil {
		t.Fatal(err)
	}
	if got := s.ExemptKeys(ctx); len(got) != 6002 {
		t.Fatalf("language exemptions: %d", len(got))
	}
	if _, err := s.db.Exec(`DELETE FROM pse_alko_titles WHERE title_key=?`, core.MovieKey(6001)); err != nil {
		t.Fatal(err)
	}
	check(6000)
	if _, err := s.db.Exec(`INSERT INTO pse_alko_titles(title_key) VALUES(?)`, core.MovieKey(6001)); err != nil {
		t.Fatal(err)
	}
	lib.Collections = []string{"1"}
	if _, err := s.Update(ctx, lib); err != nil {
		t.Fatal(err)
	}
	check(6001)
	if got := frontend.PSEThemeRowKeys(ctx, s, s.Themes()[0], "1", nil); !reflect.DeepEqual(got, []core.RatingKey{core.MovieKey(1)}) {
		t.Fatalf("recommendations=%v", got)
	}
	if got := s.AllKeys(ctx, core.TypeMovie); !reflect.DeepEqual(got, cols.keys["1"]) {
		t.Fatalf("discovery lost: %v", got)
	}
	view, err := s.view(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view["libraries"].([]map[string]any)[0]["contentMode"] != ContentAlko {
		t.Fatal("mode missing from API")
	}
	lib.ContentMode = "" // old API client
	if _, err := s.Update(ctx, lib); err != nil {
		t.Fatal(err)
	}
	check(6001)
	if s.Libraries()[0].ContentMode != ContentAlko {
		t.Fatal("mode lost")
	}
	payload := fmt.Sprintf(`{"type":"mixed","contentMode":"alko","collections":[],"visibility":%s}`, visibilityJSON(yearPolicy()))
	rr := httptest.NewRecorder()
	s.Handler(nil, nil).ServeHTTP(rr, httptest.NewRequest("POST", "/visibility/preview", strings.NewReader(payload)))
	var preview map[string]int
	if err := json.Unmarshal(rr.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if rr.Code != 200 || preview["total"] != 6002 || preview["visible"] != 6001 {
		t.Fatalf("preview=%s", rr.Body.String())
	}
	lib.ContentMode = ContentAlko
	lib.Visibility = yearPolicy()
	if _, err := s.Update(ctx, lib); err != nil {
		t.Fatal(err)
	}
	if got := frontend.PSEThemeKeys(ctx, s, s.Themes()[1], nil); len(got) != 0 {
		t.Fatal("visibility ignored")
	}
	t.Setenv("PSE_ALKO", "off")
	if got := frontend.PSEThemeKeys(ctx, s, s.Themes()[0], nil); len(got) != 0 {
		t.Fatal("disabled source visible")
	}
}

func TestAlkoCatalogueModeValidationAndLegacy(t *testing.T) {
	s, _ := newTest(t)
	for _, mode := range []string{"collections", "unknown"} {
		if _, err := s.Create(t.Context(), Library{Name: "Test", Type: TypeMovie, ContentMode: mode}); err == nil {
			t.Fatalf("accepted %s without collections", mode)
		}
	}
	l, err := s.Create(t.Context(), Library{Name: "Legacy", Type: TypeMovie, Collections: []string{"1"}})
	if err != nil || l.ContentMode != ContentCollections {
		t.Fatal(l, err)
	}
	if s.Themes()[0].LibraryKeys != nil {
		t.Fatal("legacy membership changed")
	}
}
