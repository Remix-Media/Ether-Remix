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
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestRSSRetentionSealingAndSourceRemoval(t *testing.T) {
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db := store.OpenTest(t)
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cols, err := collections.New(db, cat, nil, collections.WithSealer(cfg))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, cfg: cfg, catalog: cat, collections: cols, log: slog.Default()}
	t.Cleanup(pseenv.Replace(map[string]string{"PSE_PLAYABLE": "off", "PSE_FRENCH_ONLY": "off"}))
	raw := "https://rss.example/feed?key=fixture-not-a-real-secret"
	sp, err := cols.CreateSpecDeferred(t.Context(), core.CollectionSpec{Name: "My catalogue", MediaType: "mixed", Sources: []core.CollectionSource{{Kind: "rss", URL: raw}}, Match: "all", Refresh: "hourly", Sort: "source", Disabled: false})
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err = db.QueryRow(`SELECT spec_json FROM collections_specs WHERE id=?`, sp.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "fixture-not-a-real-secret") || !strings.Contains(stored, "ether-sealed:") {
		t.Fatal("RSS credentials not sealed")
	}
	ix := collections.RSSSourceID(raw)
	if a.rssReleaseClient(ix) == nil {
		t.Fatal("RSS fetch origin unavailable")
	}
	title := core.Title{Key: core.MovieKey(42), IDs: core.IDs{TMDB: 42}, Type: core.TypeMovie, Title: "Fixture Film", Year: 2020}
	if err = cat.UpsertTitle(t.Context(), title, true); err != nil {
		t.Fatal(err)
	}
	release := core.Release{ID: "fixture-rss", IndexerID: ix, Indexer: "RSS", Name: "Fixture.Film.2020.FRENCH.1080p", TitleIDs: title.IDs, Protocol: core.ProtocolUsenet, NZBURL: "https://rss.example/file.nzb"}
	release.Info = releaseparse.Parse(release.Name)
	if err = a.retainRSSReleases(t.Context(), title, []core.Release{release}); err != nil {
		t.Fatal(err)
	}
	req := core.SearchRequest{Type: core.TypeMovie, IDs: title.IDs, Title: title.Title, Year: title.Year}
	ctx := core.WithIndexerPurpose(context.Background(), core.IndexerPurposePlayback)
	if rs, ok := a.retainedReleaseLibrary(ctx, req); !ok || len(rs) != 1 {
		t.Fatalf("RSS reference missing %+v %v", rs, ok)
	}
	if err = cols.DeleteSpec(t.Context(), sp.ID); err != nil {
		t.Fatal(err)
	}
	if a.rssReleaseClient(ix) != nil {
		t.Fatal("removed source still downloads")
	}
	if rs, ok := a.retainedReleaseLibrary(ctx, req); ok || len(rs) != 0 {
		t.Fatal("removed source still retained")
	}
}
