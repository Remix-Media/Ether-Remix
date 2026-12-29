package catalog

import (
	"fmt"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/store"
	"github.com/braedonsaunders/ether/internal/tmdb"
)

// Une correction TMDB doit se répercuter dans la bibliothèque sans nouvelle
// recherche de releases, même si le film était déjà visible.
func TestPSEQuebecBrowseAfterCorrection(t *testing.T) {
	ctx := t.Context()
	db := store.OpenTest(t)
	client := &releaseClient{details: make(map[int64]*tmdb.MovieDetails)}
	c, err := New(db, client, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := releasedb.NewPlayable(1, "lang=fr,multi", false)
	p.HideQuebec = true
	t.Cleanup(releasedb.OverridePlayable(p))
	st := releasedb.NewStore(db)
	movie := core.Title{Key: core.MovieKey(1), Type: core.TypeMovie}
	var releases []releasedb.Release
	for _, name := range []string{"Film.MULTi.VFQ.1080p.WEB-A", "Film.MULTi.VFQ.720p.WEB-B", "Film.MULTi.1080p.WEB-C"} {
		releases = append(releases, releasedb.FromCore(movie, 0, 0, "aio", core.Release{ID: name, Name: name, Protocol: "http"}, nil))
	}
	if err := st.Save(ctx, releases, time.Now()); err != nil {
		t.Fatal(err)
	}
	for i, step := range []struct {
		date string
		want int
	}{
		{"2020-01-01", 1},
		{"2099-01-01", 0},
		{"2020-01-01", 1},
	} {
		client.details[1] = releaseDetail(t, fmt.Sprintf(`{"id":1,"title":"Film","original_language":"en","release_date":"2019-01-01","popularity":100,"vote_count":1000,"release_dates":{"results":[{"iso_3166_1":"FR","release_dates":[{"type":4,"release_date":"%sT00:00:00Z"}]}]}}`, step.date))
		if err := c.fetchMovieDetails(ctx, 1); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := st.SyncPlayable(ctx, p); err != nil {
				t.Fatal(err)
			}
		} else if _, err := st.Maintain(ctx, time.Now(), nil, p); err != nil {
			t.Fatal(err)
		}
		page, err := c.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: core.TypeMovie}})
		if err != nil || len(page.Items) != step.want || page.Total != step.want {
			t.Fatalf("sortie %s : %d films, total %d, attendu %d, erreur %v", step.date, len(page.Items), page.Total, step.want, err)
		}
	}
}
