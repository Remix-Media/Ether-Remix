package catalog

import (
	"log/slog"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestPSELocalEpisodeBrowsePages(t *testing.T) {
	db := store.OpenTest(t)
	defer releasedb.OverridePlayable(releasedb.PlayableSettings{Enabled: true})()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO pse_local_roots VALUES('r','r','/r','video')")
	exec("INSERT INTO pse_media_sources(id,owner_user_id) VALUES('local:r',1)")
	for i, title := range []string{"Zulu", "Bravo", "Alpha"} {
		exec(`INSERT INTO catalog_titles(key,type,title,sort_title,released_ts,browsable,adult,detail)
 VALUES(?,'show',?,?,1600000000,1,0,1)`, core.ShowKey(int64(i+1)), title, title)
	}
	// Deux épisodes d’une série ne doivent compter qu’une fois. La série
	// intermédiaire sans fichier ne doit apparaître sur aucune page.
	for i, key := range []core.RatingKey{core.EpisodeKey(1, 1, 1), core.EpisodeKey(1, 1, 2), core.EpisodeKey(3, 1, 1)} {
		exec("INSERT INTO pse_local_files(root_id,path,kind,size,modified,data,title_key) VALUES('r',?,'video',1,1,'',?)", i, key)
	}
	// Au démarrage, tous les fichiers sont déjà associés à des clés TMDB.
	c, err := New(db, nil, config.Catalog{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	q := core.BrowseQuery{Filter: core.Filter{Type: core.TypeShow, CatalogViewerID: 1}, Sort: core.SortTitle, Limit: 1}
	for offset, key := range []core.RatingKey{core.ShowKey(3), core.ShowKey(1)} {
		q.Offset = offset
		page, err := c.Browse(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 2 || len(page.Items) != 1 || page.Items[0].Key != key {
			t.Fatalf("offset=%d total=%d want=%d items=%v", offset, page.Total, key, page.Items)
		}
	}
	q.Offset = 0
	q.Filter.CatalogViewerID = 2
	page, err := c.Browse(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("private titles visible: total=%d items=%d", page.Total, len(page.Items))
	}
}
