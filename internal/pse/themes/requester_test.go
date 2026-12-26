package themes

import (
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

func TestSharedProfileSeparateRequests(t *testing.T) {
	const base = "https://seerr.example.invalid"
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": base, "PSE_REQUESTS_KEY": "fixture"})()
	ctx := t.Context()
	s, cols := newTest(t)
	a, b, both, show := core.MovieKey(1), core.MovieKey(2), core.MovieKey(3), core.ShowKey(4)
	cols.keys["1"] = []core.RatingKey{b, both, a, core.MovieKey(5), core.MovieKey(6)}
	cols.keys["2"] = []core.RatingKey{show}
	cols.specs[1].MediaType = "show"
	_, args := requests.VisibleSQL("key", true)
	_, err := s.db.Exec(`INSERT INTO pse_requests(scope,id,owner,title_key,state,missing,data) VALUES
 (?1,1,1,?2,'VF',0,''),(?1,2,2,?3,'VOSTFR',0,''),(?1,3,1,?4,'indexed',0,''),(?1,4,2,?4,'VF',0,''),(?1,5,2,?5,'partial',0,''),(?1,6,2,?6,'failed',0,''),(?1,7,2,?7,'VF',1,'')`, args[0], a, b, both, show, core.MovieKey(5), core.MovieKey(6))
	if err != nil {
		t.Fatal(err)
	}
	var policy *VisibilityPolicy
	for _, id := range []int64{1, 2} {
		policy = &VisibilityPolicy{Default: "show", Requester: &requests.Requester{ID: id, Server: fmt.Sprintf("%x", sha256.Sum256([]byte(base)))}}
		_, err = s.Create(ctx, Library{Name: fmt.Sprintf("Demandes %d", id), Type: TypeMixed, Collections: []string{"1", "2"}, Visibility: policy})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	viewer := &core.User{ID: 99}
	parts := s.Themes()
	if len(parts) != 4 {
		t.Fatal(parts)
	}
	for i, want := range [][]core.RatingKey{{both, a}, {}, {b, both}, {show}} {
		if !parts[i].HideSourceCollections {
			t.Fatal("unscoped collection link")
		}
		if got := frontend.PSEThemeKeys(ctx, s, parts[i], viewer); !slices.Equal(got, want) {
			t.Fatalf("section %d got %v want %v", i, got, want)
		}
	}
	payload := fmt.Sprintf(`{"type":"mixed","collections":["1","2"],"visibility":%s}`, visibilityJSON(policy))
	w := httptest.NewRecorder()
	s.Handler(nil, nil).ServeHTTP(w, httptest.NewRequest("POST", "/visibility/preview", strings.NewReader(payload)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"visible":3`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err = s.db.Exec("UPDATE pse_requests SET owner=1 WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	if got := frontend.PSEThemeKeys(ctx, s, parts[2], viewer); !slices.Equal(got, []core.RatingKey{both}) {
		t.Fatal(got)
	}
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "off"})()
	if len(frontend.PSEThemeKeys(ctx, s, parts[0], viewer)) != 0 {
		t.Fatal("disabled import")
	}
}

func TestRequesterMixedLibraryFollowsFirstShow(t *testing.T) {
	ctx := t.Context()
	s, cols := newTest(t)
	movies := []core.RatingKey{core.MovieKey(1)}
	if err := s.SyncNative(ctx, cols, movies, nil); err != nil {
		t.Fatal(err)
	}
	main := s.Libraries()[0]
	policy := &VisibilityPolicy{Default: "show", Requester: &requests.Requester{ID: 2, Server: strings.Repeat("a", 64)}}
	for _, kind := range []string{TypeMixed, TypeMovie} {
		if _, err := s.Create(ctx, Library{Name: "Test " + kind, Type: kind, Visibility: policy, Collections: main.Collections}); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := s.SyncNative(ctx, cols, movies, []core.RatingKey{core.ShowKey(4)}); err != nil {
			t.Fatal(err)
		}
	}
	libs := s.Libraries()
	if len(libs) != 4 || len(libs[0].Collections) != 2 || !slices.Equal(libs[0].Collections, libs[1].Collections) || len(libs[2].Collections) != 1 || libs[1].Visibility.Requester.ID != 2 {
		t.Fatal(libs)
	}
}
