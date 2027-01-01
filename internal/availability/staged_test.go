package availability

import (
	"fmt"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestStagedRetainedRSSRespectsCurrentSelection(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	x := setup(t)
	ctx := t.Context()
	req := core.SearchRequest{Type: core.TypeMovie, Title: "Titre local", EnglishTitle: "Film", Year: 2020}
	r := x.release("a")
	r.Name = "Film.2020.FRENCH.1080p.WEB-DL"
	if err := x.s.retainFeed(ctx, x.f.sources[0], []core.Release{r}); err != nil {
		t.Fatal(err)
	}
	if got := x.s.RetainedRSS(ctx, req); len(got) != 1 || got[0].IndexerID != "f" || got[0].Info.Height != 1080 {
		t.Fatal("missing selected RSS")
	}
	many := req
	many.OriginalTitle, many.EnglishTitle = "Original", "Other"
	for i := range 29 {
		many.AlternativeTitles = append(many.AlternativeTitles, fmt.Sprintf("Alias %d", i))
	}
	many.AlternativeTitles = append(many.AlternativeTitles, "Film")
	if got := x.s.RetainedRSS(ctx, many); len(got) != 1 {
		t.Fatal("English title displaced the last alias")
	}
	x.c.Availability.IndexerIDs = []string{"other"}
	if got := x.s.RetainedRSS(ctx, req); len(got) != 0 {
		t.Fatal("deselected RSS still included")
	}
	x.c.Availability.IndexerIDs = nil
	x.f.sources[0].Generation = "changed"
	if got := x.s.RetainedRSS(ctx, req); len(got) != 0 {
		t.Fatal("obsolete RSS still included")
	}
	if x.f.calls != 0 || x.v.calls != 0 || x.s.checksEnabled(x.c.Availability) {
		t.Fatal("unexpected remote verification")
	}
}

func TestStagedRetainedRSSFiltersBeforeLimit(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_STAGED": "on"})()
	x := setup(t)
	ctx := t.Context()
	x.f.sources = append(x.f.sources,
		core.ReleaseFeed{ID: "other", Generation: "two", Supported: true},
		core.ReleaseFeed{ID: "disabled", Generation: "one", Supported: true},
	)
	x.c.Availability.IndexerIDs = []string{"f", "other"}
	if err := x.s.retainFeed(ctx, x.f.sources[0], []core.Release{x.release("selected")}); err != nil {
		t.Fatal(err)
	}
	// The first 500 rows belong to an unselected source or to the wrong
	// generation of "f". Generation "two" is valid only for "other".
	_, err := x.s.db.ExecContext(ctx, `WITH RECURSIVE n(i) AS (
		SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<500
	) INSERT INTO availability_feed_items(id,source_id,generation,match_title,payload,seen_at)
	SELECT 'new-' || CAST(i AS TEXT), CASE WHEN i<=250 THEN 'disabled' ELSE 'f' END,
		CASE WHEN i<=250 THEN 'one' ELSE 'two' END, match_title, payload, seen_at+1
	FROM availability_feed_items, n WHERE id='selected'`)
	if err != nil {
		t.Fatal(err)
	}
	req := core.SearchRequest{Type: core.TypeMovie, Title: "Film", Year: 2020}
	if got := x.s.RetainedRSS(ctx, req); len(got) != 1 || got[0].ID != "selected" || got[0].IndexerID != "f" {
		t.Fatalf("expected the current retained release, got %d", len(got))
	}
	if x.f.calls != 0 || x.v.calls != 0 {
		t.Fatal("reading retained releases issued a remote request")
	}
}
