package catalog_test

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestYearlessEnglishSeriesNamesakes(t *testing.T) {
	ctx := t.Context()
	db := store.OpenTest(t)
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	show := core.Title{Key: core.ShowKey(1), Type: core.TypeShow, IDs: core.IDs{TMDB: 1}, Title: "Bron", OriginalTitle: "Bron/Broen", EnglishTitle: "The Bridge", Year: 2011}
	if err := cat.UpsertTitle(ctx, show, true); err != nil {
		t.Fatal(err)
	}
	other := core.Title{Key: core.ShowKey(2), Type: core.TypeShow, IDs: core.IDs{TMDB: 2}, Title: "Autre série", Year: 2013}
	q := core.SearchRequest{Type: core.TypeEpisode, IDs: show.IDs, Title: show.Title, EnglishTitle: show.EnglishTitle, Year: show.Year, Season: 1, Episode: 1}
	r := core.Release{Name: "The.Bridge.S01E01.FRENCH.1080p"}
	for _, tc := range []struct{ english, want string }{
		{"The Bridge!", "unconfirmed_series_year"},
		{"Bri-dge", "unconfirmed_series_year"},
		{"The Bridge 2", ""},
	} {
		other.EnglishTitle = tc.english
		if err := cat.UpsertTitle(ctx, other, true); err != nil {
			t.Fatal(err)
		}
		if got := releaseparse.AssociationReason(releasedb.CheckSeriesIdentity(ctx, db, q), r); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.english, got, tc.want)
		}
	}
}
