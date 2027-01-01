package app

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestIndexerEnglishTitleNewznab(t *testing.T) {
	t.Cleanup(pseenv.Replace(map[string]string{
		"PSE_INDEXER": "on", "PSE_INDEXER_SOURCES": "nzb", "PSE_INDEXER_STAGED": "off",
		"PSE_RELEASE_LIBRARY": "on", "PSE_INDEXER_PASSIVE": "off",
	}))
	t.Cleanup(releasedb.OverridePlayable(releasedb.NewPlayable(1, "lang=fr", false)))
	t.Cleanup(releasedb.OverrideActiveSources("nzb"))
	const name = "My.Neighbor.Totoro.1988.MULTi.VFi.1080p.WEB-DL"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		switch r.URL.Query().Get("t") {
		case "caps":
			fmt.Fprint(w, `<caps><searching><movie-search available="yes" supportedParams="q,imdbid,tmdbid"/></searching><categories><category id="2000" name="Movies"/></categories></caps>`)
		case "movie", "search":
			fmt.Fprintf(w, `<rss xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel><item>
				<title>%s</title><guid isPermaLink="false">totoro</guid>
				<enclosure url="http://%s/totoro.nzb" length="4000000000" type="application/x-nzb"/>
				<newznab:attr name="category" value="2040"/><newznab:attr name="tmdbid" value="8392"/>
			</item></channel></rss>`, name, r.Host)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := t.Context()
	db := store.OpenTest(t)
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *config.Config) error {
		c.Indexers = []config.Indexer{{ID: "nzb", Name: "Newznab", URL: srv.URL, Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.New(db, nil, config.Catalog{Language: "fr-FR", Region: "FR"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	movie := core.Title{Type: core.TypeMovie, Key: core.MovieKey(8392), IDs: core.IDs{TMDB: 8392, IMDB: "tt0096283"},
		Title: "Mon voisin Totoro", OriginalTitle: "となりのトトロ", EnglishTitle: "My Neighbor Totoro", Year: 1988, Language: "ja",
		Released: time.Date(1988, 4, 16, 0, 0, 0, 0, time.UTC), Popularity: 100, VoteCount: 4000, PosterPath: "/p.jpg", Summary: "Totoro"}
	if err := cat.UpsertTitle(ctx, movie, true); err != nil {
		t.Fatal(err)
	}
	all, err := cat.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: core.TypeMovie, PSEUnplayable: true}, Limit: 10})
	if err != nil || len(all.Items) != 1 || all.Items[0].EnglishTitle != movie.EnglishTitle {
		t.Fatalf("initial catalogue: %d movies, err=%v", len(all.Items), err)
	}
	ix := newznab.NewManager(db, cfg.Read().Indexers, newznab.Options{})
	defer ix.Close()
	a := &App{db: db, cfg: cfg, catalog: cat, log: slog.Default(), indexers: ix}
	defer func() {
		for _, closeService := range a.closers {
			closeService()
		}
	}()
	indexer := a.newPSEIndexer()
	defer indexer.Close()
	if err := indexer.Step(ctx); err != nil {
		t.Fatalf("step: %v, indexers=%d, settings=%v", err, len(cfg.Read().EffectiveIndexers()), releasedb.LoadSettings().Sources)
	}
	page, err := cat.Browse(ctx, core.BrowseQuery{Filter: core.Filter{Type: core.TypeMovie}, Limit: 10})
	if err != nil || len(page.Items) != 1 || page.Items[0].Key != movie.Key {
		var status string
		var found int
		_ = db.QueryRow("SELECT status,found FROM pse_index_titles WHERE title_key=?", movie.Key).Scan(&status, &found)
		t.Fatalf("playable catalogue: %d movies, status=%s, found=%d, err=%v", len(page.Items), status, found, err)
	}
	if got := a.discoveredReleases(ctx, &movie); len(got) != 1 || got[0].Name != name {
		t.Fatalf("expected one reusable Newznab reference, got %d", len(got))
	}
}
