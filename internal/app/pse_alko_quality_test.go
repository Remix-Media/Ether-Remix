package app

import (
	"strconv"
	"testing"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/quality"
	"github.com/braedonsaunders/ether/internal/pse/themes"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestAlkoLibraryQualityWithoutRecommendationCollections(t *testing.T) {
	t.Setenv("PSE_ALKO", "on")
	t.Setenv("PSE_ALKO_KEY", "test-key")
	t.Setenv("PSE_ALKO_URL", "http://alko.test")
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
	th, err := themes.New(ctx, db, cols)
	if err != nil {
		t.Fatal(err)
	}
	l, err := th.Create(ctx, themes.Library{Name: "Alko", Type: themes.TypeMovie, ContentMode: themes.ContentAlko})
	if err != nil {
		t.Fatal(err)
	}
	key := core.MovieKey(1)
	if _, err := db.Exec(`INSERT INTO catalog_titles(key,type) VALUES(?,'movie')`, key); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO pse_alko_titles(title_key) VALUES(?)`, key); err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, collections: cols}
	q := a.pseQuality()
	defer q.Close()
	rule := core.ReleaseRule{ID: "hevc", Name: "HEVC", Action: "require", Match: "all", Conditions: []core.ReleaseCondition{{Field: "video", Operator: "equals", Value: "hevc"}}}
	if err := q.Save(ctx, quality.Config{Profiles: []quality.Profile{{ID: "alko", Name: "Alko", Scope: "library", Target: strconv.FormatInt(l.ID, 10), Rules: []core.ReleaseRule{rule}}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.refreshPSEQuality(ctx, th); err != nil {
		t.Fatal(err)
	}
	avc := core.Release{Name: "Movie.1080p.x264.WEB-DL", Info: releaseparse.Parse("Movie.1080p.x264.WEB-DL")}
	if q.Allow(key, core.TypeMovie, avc) {
		t.Fatal("library quality missing for catalogue-only title")
	}
	if !q.Allow(core.MovieKey(2), core.TypeMovie, avc) {
		t.Fatal("quality leaked outside library")
	}
}
