package app

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/collections"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestStagedSeerrCatalogUsesEnabledCollectionRSS(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER": "on", "PSE_INDEXER_STAGED": "on", "PSE_INDEXER_PASSIVE": "off"})()
	ctx := t.Context()
	db := store.OpenTest(t)
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cols, err := collections.New(db, cat, nil, collections.WithSealer(cfg))
	if err != nil {
		t.Fatal(err)
	}
	ix := newznab.NewManager(nil, nil, newznab.Options{})
	defer ix.Close()
	a := &App{db: db, cfg: cfg, collections: cols, catalog: cat, log: slog.Default(), indexers: ix}
	const feed = "https://example.invalid/rss"
	sp, err := cols.CreateSpecDeferred(ctx, core.CollectionSpec{Name: "Films", MediaType: "movie", Refresh: "hourly", Sort: "source", Match: "all", Sources: []core.CollectionSource{{Kind: "rss", URL: feed}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"private", "disabled"} {
		extra, err := cols.CreateSpecDeferred(ctx, core.CollectionSpec{Name: kind, Disabled: kind == "disabled", MediaType: "movie", Refresh: "hourly", Sort: "source", Match: "all", Sources: []core.CollectionSource{{Kind: "rss", URL: feed + "/" + kind}}})
		if err != nil {
			t.Fatal(err)
		}
		if kind == "private" {
			if _, err := db.Exec("UPDATE collections_specs SET owner_user_id=42 WHERE id=?", extra.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if ids, err := cols.RSSSourceIDs(ctx); err != nil || len(ids) != 1 || ids[0] != collections.RSSSourceID(feed) {
		t.Fatal("only the enabled server feed should be available", err)
	}
	movie := core.Title{Type: core.TypeMovie, Key: core.MovieKey(123), Title: "Aucun autre choix", OriginalTitle: "어쩔수가없다", EnglishTitle: "No Other Choice", Year: 2025, IDs: core.IDs{TMDB: 123, IMDB: "tt1234567"}}
	for _, id := range []string{"a", "b"} {
		name := "Aucun.Autre.Choix.2025.FRENCH.1080p.WEB-DL-" + id
		if id == "b" {
			name = "No.Other.Choice.2025.MULTi.VFi.1080p.WEB-DL-" + id
		}
		r := core.Release{ID: id, Name: name, Info: releaseparse.Parse(name), TitleIDs: movie.IDs, TitleIDsEchoed: id == "b", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat(id, 40), IndexerID: collections.RSSSourceID(feed)}
		if err := a.retainRSSReleases(ctx, movie, []core.Release{r}); err != nil {
			t.Fatal(err)
		}
	}
	// Reusing a retained feed must not extend its lifetime.
	if _, err := db.Exec("UPDATE pse_release_library SET last_seen=last_seen-600"); err != nil {
		t.Fatal(err)
	}
	var before, after int64
	if err := db.QueryRow("SELECT MAX(last_seen) FROM pse_release_library").Scan(&before); err != nil {
		t.Fatal(err)
	}
	s := seerrcatalog.New(db, nil)
	s.Enrich = func(_ context.Context, req core.SearchRequest) core.SearchRequest {
		req.OriginalTitle, req.EnglishTitle = movie.OriginalTitle, movie.EnglishTitle
		return req
	}
	s.Search = a.searchSeerrCatalog
	indexer := a.newPSEIndexer()
	s.RequestContext = indexer.RequestContext
	in := seerrcatalog.SearchInput{Media: seerrcatalog.Media{Type: "movie", Title: movie.Title, Year: movie.Year, TMDB: movie.IDs.TMDB, IMDB: movie.IDs.IMDB}}
	for _, native := range []bool{false, true} {
		parent := ctx
		if native {
			parent = core.WithUnattendedSearch(core.WithRemixSourceSearch(ctx))
		}
		got, status := s.Discover(parent, in, native)
		if status != 200 || len(got.Streams) != 2 || !got.Conclusive {
			t.Fatalf("native=%v, status=%d, streams=%d, conclusive=%v", native, status, len(got.Streams), got.Conclusive)
		}
	}
	if err := db.QueryRow("SELECT MAX(last_seen) FROM pse_release_library").Scan(&after); err != nil || before != after {
		t.Fatal("reading RSS renewed retained links", err)
	}
	keys := []core.RatingKey{movie.Key}
	if hits, err := indexer.RequestIndex(ctx, keys); err != nil || hits[requests.Coordinate{Key: movie.Key}].State != "VF" {
		t.Fatal("enabled RSS missing from native index", hits, err)
	}
	if err := cols.DeleteSpec(ctx, sp.ID); err != nil {
		t.Fatal(err)
	}
	if hits, err := indexer.RequestIndex(ctx, keys); err != nil || len(hits) != 0 {
		t.Fatal("removed RSS still counted", hits, err)
	}
	if got, _ := s.Discover(ctx, in, false); len(got.Streams) != 0 {
		t.Fatal("removed RSS still returned")
	}
}
