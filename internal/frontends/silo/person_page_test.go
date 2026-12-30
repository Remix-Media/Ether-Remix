package silo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontend/frontendtest"
)

type personPageExp struct {
	siloPeopleExp
	person frontend.PersonDetail
}

func (e personPageExp) Person(_ context.Context, _ *frontend.Viewer, _ frontend.Device, id string, _ frontend.PersonReadOptions) (frontend.PersonDetail, error) {
	if id != e.person.ID {
		return frontend.PersonDetail{}, frontend.ErrNotFound
	}
	return e.person, nil
}

// Silo's apps read a person id as a positive decimal number.
func TestPersonPageOpensFromADecimalID(t *testing.T) {
	viewer := &frontend.Viewer{ID: 1}
	facet := core.FacetID("person", "4321")
	portrait := func(path string) frontend.Image {
		return frontend.Image{Kind: frontend.ImagePerson, Subject: "tmdb:4321", Path: path}
	}
	filtered, whole := int64(0), false
	exp := personPageExp{person: frontend.PersonDetail{
		ID: facet, Name: "Test Person", TMDB: 4321, ArtworkItem: core.MovieKey(9),
		Images: []frontend.Image{portrait("/one"), portrait("/two")}, Biography: "Une vie.", Birthday: "1970-01-02", Birthplace: "Ville",
	}}
	exp.ResolveFacetFunc = func(_ context.Context, _ *frontend.Viewer, _ frontend.Device, _, kind, id string) (frontend.FacetValue, error) {
		if kind != "person" || id != facet {
			return frontend.FacetValue{}, frontend.ErrNotFound
		}
		return frontend.FacetValue{ID: id, Key: "4321"}, nil
	}
	exp.LibraryItemsFunc = func(ctx context.Context, _ *frontend.Viewer, _ frontend.Device, _ string, q frontend.ItemQuery) (frontend.Page, error) {
		filtered, whole = q.Filter.Person, core.WholeFilmography(ctx)
		return frontend.Page{}, nil
	}
	inst, err := (Frontend{MachineID: "test"}).Mount(context.Background(), frontend.Host{
		Identity:   frontendtest.Identity{ResolveFunc: func(context.Context, string) (*frontend.Viewer, error) { return viewer, nil }},
		Experience: exp, ImageGrants: siloBatchGrants{},
	})
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Authorization", "Bearer grant")
		r.Header.Set("X-Silo-Device-Id", "tv")
		r.Header.Set("X-Profile-Id", "1")
		w := httptest.NewRecorder()
		inst.Handler().ServeHTTP(w, r)
		return w
	}
	for _, id := range []string{"4321", facet} {
		w := get("/api/v2/catalog/people/" + id)
		var got struct {
			ID, Bio, Birthplace string
			BirthDate           string `json:"birth_date"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 || got.ID != "4321" || got.Bio != "Une vie." || got.Birthplace != "Ville" || got.BirthDate != "1970-01-02" {
			t.Fatalf("%s: %d %s %v", id, w.Code, w.Body.String(), err)
		}
	}
	if w := get("/api/v2/catalog/people/12"); w.Code != http.StatusNotFound {
		t.Fatalf("unknown person %d", w.Code)
	}
	if w := get("/api/v2/catalog?source=person&person_id=4321&type=movie&limit=20"); w.Code != 200 || filtered != 4321 || !whole {
		t.Fatalf("filmography %d %s person=%d whole=%t", w.Code, w.Body.String(), filtered, whole)
	}
}
