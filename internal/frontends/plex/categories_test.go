package plex

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"net/url"
	"strconv"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

type categoryResponse struct {
	Size      int  `json:"size" xml:"size,attr"`
	Total     *int `json:"totalSize" xml:"totalSize,attr"`
	Offset    *int `json:"offset" xml:"offset,attr"`
	Directory []struct {
		Key   string `json:"key" xml:"key,attr"`
		Type  string `json:"type" xml:"type,attr"`
		Title string `json:"title" xml:"title,attr"`
	} `json:"Directory" xml:"Directory"`
}

type categoryScopedCatalog struct {
	*fakeCatalog
	filter core.Filter
}

type categoryScopedExperience struct{ frontend.Experience }

func (e categoryScopedExperience) LibraryBrowseFilter(_ context.Context, _ *core.Viewer, viewID string, filter core.Filter) (core.Filter, bool, error) {
	filter.PSEThemed = true
	if viewID == "5101" {
		filter.IncludeKeys = []core.RatingKey{fightClub.Key}
	} else {
		filter.IncludeKeys = []core.RatingKey{breakingBad.Key}
	}
	return filter, true, nil
}

func (e categoryScopedExperience) LibraryMembers(context.Context, core.LibraryID, []core.RatingKey) (map[core.RatingKey]bool, bool, error) {
	return nil, false, nil
}

func (c *categoryScopedCatalog) FacetFilter(_ context.Context, filter core.Filter, facet string) ([]core.FacetValue, error) {
	c.filter = filter
	return []core.FacetValue{{Key: "Drame", Title: "Drame", Count: 1}}, nil
}

func TestCategoriesPreserveThemedScopeAndAccess(t *testing.T) {
	frontend.SetPSEThemes(&pseFakeThemes{rows: map[string][]core.RatingKey{
		"11": {fightClub.Key}, "13": {breakingBad.Key},
	}})
	t.Cleanup(func() { frontend.SetPSEThemes(nil) })
	var cat *categoryScopedCatalog
	f := newFixture(func(d *testServerDeps) {
		cat = &categoryScopedCatalog{fakeCatalog: d.Catalog.(*fakeCatalog)}
		d.Catalog = cat
		d.Experience = categoryScopedExperience{Experience: d.experienceService()}
	})
	defer f.srv.Close()
	for _, tc := range []struct {
		section string
		key     core.RatingKey
	}{
		{"5101", fightClub.Key}, {"5201", breakingBad.Key},
	} {
		rec := f.get(t, "/library/sections/"+tc.section+"/categories?X-Plex-Container-Start=0&X-Plex-Container-Size=1", jsonAccept...)
		var body struct{ MediaContainer categoryResponse }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != 200 || body.MediaContainer.Total == nil || *body.MediaContainer.Total != 1 || len(body.MediaContainer.Directory) != 1 {
			t.Fatalf("invalid scoped categories: %s", rec.Body.String())
		}
		if !cat.filter.PSEThemed || len(cat.filter.IncludeKeys) != 1 || cat.filter.IncludeKeys[0] != tc.key {
			t.Fatalf("lost theme scope: %+v", cat.filter)
		}
	}
	f.srv.testAuth().users["category-denied"] = core.User{ID: 45, AllowedLibraries: []core.LibraryID{1, 2, 5100}}
	if rec := f.get(t, "/library/sections/5101/categories", "X-Plex-Token", "category-denied"); rec.Code == 200 {
		t.Fatal("categories exposed a forbidden theme")
	}
}

// Plex Web 4.160 (including Plex for Linux 1.115) treats a missing
// totalSize as zero, even when Directory contains valid categories.
func TestCategoriesListCountsAndPaging(t *testing.T) {
	for _, section := range []string{"1", "2"} {
		for _, format := range []string{"json", "xml"} {
			t.Run(section+"/"+format, func(t *testing.T) {
				f := newFixture()
				defer f.srv.Close()
				f.catalog.facets["genre"] = []core.FacetValue{
					{Key: "Drame", Title: "Drame", Count: 3},
					{Key: "Comédie", Title: "Comédie", Count: 2},
					{Key: "Action & Adventure", Title: "Action & Adventure", Count: 1},
				}
				for _, tc := range []struct {
					name, query string
					start, size int
				}{
					{"unpaged", "", 0, 3},
					{"first", "?X-Plex-Container-Start=0&X-Plex-Container-Size=2&includeMeta=1", 0, 2},
					{"last", "?X-Plex-Container-Start=2&X-Plex-Container-Size=2", 2, 1},
					{"past-end", "?X-Plex-Container-Start=99&X-Plex-Container-Size=2", 3, 0},
					{"count-only", "?X-Plex-Container-Start=0&X-Plex-Container-Size=0", 0, 0},
				} {
					t.Run(tc.name, func(t *testing.T) {
						path := "/library/sections/" + section + "/categories"
						rec := f.get(t, path+tc.query, "Accept", "application/"+format)
						if rec.Code != 200 {
							t.Fatalf("HTTP %d: %s", rec.Code, rec.Body.String())
						}
						var got categoryResponse
						if format == "json" {
							var body struct{ MediaContainer categoryResponse }
							if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
								t.Fatal(err)
							}
							got = body.MediaContainer
						} else if err := xml.Unmarshal(rec.Body.Bytes(), &got); err != nil {
							t.Fatal(err)
						}
						if got.Total == nil || *got.Total != 3 || got.Offset == nil || *got.Offset != tc.start || got.Size != tc.size || len(got.Directory) != tc.size {
							t.Fatalf("incorrect category page: %s", rec.Body.String())
						}
						for i, d := range got.Directory {
							genre := f.catalog.facets["genre"][tc.start+i]
							u, err := url.Parse(d.Key)
							if err != nil {
								t.Fatal(err)
							}
							if d.Type != "directory" || d.Title != genre.Title || u.Path != "/library/sections/"+section+"/all" || u.Query().Get("genre") != genre.Key {
								t.Fatalf("invalid category link: %+v", d)
							}
						}
					})
				}
				// A genuinely empty library still reports an explicit zero total.
				empty := newFixture()
				defer empty.srv.Close()
				empty.catalog.facets["genre"] = nil
				rec := empty.get(t, "/library/sections/"+section+"/categories", "Accept", "application/json")
				var body struct{ MediaContainer categoryResponse }
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.MediaContainer.Total == nil || *body.MediaContainer.Total != 0 {
					t.Fatalf("missing empty total: %s", rec.Body.String())
				}
			})
		}
	}
}

func TestCategoriesPagingDoesNotTruncateGenreFilter(t *testing.T) {
	f := newFixture()
	defer f.srv.Close()
	for _, section := range []int{1, 2} {
		rec := f.get(t, "/library/sections/"+strconv.Itoa(section)+"/genre?X-Plex-Container-Start=0&X-Plex-Container-Size=1", jsonAccept...)
		var body struct{ MediaContainer categoryResponse }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.MediaContainer.Size != 2 || len(body.MediaContainer.Directory) != 2 {
			t.Fatalf("genre filter was truncated: %s", rec.Body.String())
		}
	}
}
