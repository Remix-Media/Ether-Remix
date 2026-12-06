package app

import (
	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/libraries"
	"github.com/braedonsaunders/ether/internal/store"
	"testing"
)

func TestRSSLibraryDestinations(t *testing.T) {
	db := store.OpenTest(t)
	libs, err := libraries.New(t.Context(), db, libraries.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, libraries: libs}
	sp := core.CollectionSpec{ID: "42", Name: "News", MediaType: "mixed", Disabled: false, RSSCatalog: &core.RSSDestinations{MovieLibrary: "Latest films", ShowLibrary: "Latest series"}}
	if err := a.publishRSSLibraries(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	all, _ := libs.List(t.Context())
	ids := map[core.MediaType]core.LibraryID{}
	for _, l := range all {
		if l.CollectionID == 42 {
			ids[l.MediaType] = l.ID
			if l.Present.Plex == nil || l.Present.MediaBrowser == nil || l.Hidden {
				t.Fatal("RSS library not published")
			}
		}
	}
	if len(ids) != 2 {
		t.Fatalf("wanted two typed libraries: %+v", all)
	}
	sp.RSSCatalog.MovieLibrary = "Renamed films"
	sp.RSSCatalog.ShowLibrary = ""
	if err := a.publishRSSLibraries(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	all, _ = libs.List(t.Context())
	for _, l := range all {
		if l.CollectionID != 42 {
			continue
		}
		if ids[l.MediaType] != l.ID {
			t.Fatal("library ID changed")
		}
		if l.MediaType == core.TypeMovie && (l.Hidden || l.Name != "Renamed films") {
			t.Fatal("rename failed")
		}
		if l.MediaType == core.TypeShow && !l.Hidden {
			t.Fatal("deselected library still visible")
		}
	}
	sp.Disabled = true
	if err := a.publishRSSLibraries(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	all, _ = libs.List(t.Context())
	for _, l := range all {
		if l.CollectionID == 42 && !l.Hidden {
			t.Fatal("disabled catalogue still visible")
		}
	}
}

func TestRSSDeleteHidesManagedLibraries(t *testing.T) {
	db := store.OpenTest(t)
	libs, err := libraries.New(t.Context(), db, libraries.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, libraries: libs}
	cols, err := collections.New(db, cat, nil, collections.WithSealer(cfg), collections.WithRSSPublish(a.publishRSSLibraries))
	if err != nil {
		t.Fatal(err)
	}
	sp, err := cols.CreateSpec(t.Context(), core.CollectionSpec{Name: "RSS delete test", MediaType: "movie", Refresh: "hourly", Sort: "source", Match: "all", Sources: []core.CollectionSource{{Kind: "rss", URL: "https://example.test/rss"}}, RSSCatalog: &core.RSSDestinations{MovieLibrary: "RSS films"}})
	if err != nil {
		t.Fatal(err)
	}
	// Publish explicitly without fetching a feed in this lifecycle test.
	sp.Disabled = false
	if err := a.publishRSSLibraries(t.Context(), *sp); err != nil {
		t.Fatal(err)
	}
	if err := cols.DeleteSpec(t.Context(), sp.ID); err != nil {
		t.Fatal(err)
	}
	all, _ := libs.List(t.Context())
	found := false
	for _, l := range all {
		if l.Name == "RSS films" {
			found = true
			if !l.Hidden {
				t.Fatal("deleted RSS library still visible")
			}
		}
	}
	if !found {
		t.Fatal("library was not retained for stable client references")
	}
}
