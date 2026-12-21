package catalog

import (
	"log/slog"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/frenchcat"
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

func TestFrenchBrowseWithMusicAndPrivateVideos(t *testing.T) {
	db := store.OpenTest(t)
	defer frenchcat.Override(frenchcat.Settings{
		Enabled:  true,
		Types:    map[core.MediaType]bool{core.TypeMovie: true, core.TypeShow: true},
		Releases: []string{"french", "multi"},
	})()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO pse_local_roots VALUES('a','a','/a','audio'),('v','v','/v','video')")
	exec("INSERT INTO pse_media_sources(id,owner_user_id,shared_all) VALUES('local:a',1,1),('local:v',1,0)")
	exec("INSERT INTO pse_local_files(root_id,path,kind,size,modified,data,title_key) VALUES('a','song','audio',1,1,'{}',0),('v','film','video',1,1,'{}',?),('v','episode','video',1,1,'{}',?)", core.MovieKey(1), core.EpisodeKey(1, 1, 1))
	for _, typ := range []core.MediaType{core.TypeMovie, core.TypeShow} {
		for i, lang := range []string{"en", "fr", "en"} {
			key := core.MovieKey(int64(i + 1))
			if typ == core.TypeShow {
				key = core.ShowKey(int64(i + 1))
			}
			exec(`INSERT INTO catalog_titles(key,type,title,sort_title,released_ts,browsable,adult,detail,language)
 VALUES(?,?,?,?,1600000000,1,0,1,?)`, key, typ, lang, lang, lang)
		}
	}
	c, err := New(db, nil, config.Catalog{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	// Les deux profils voient le titre français. Seul le propriétaire
	// dispose aussi du film anglais et de la série avec un épisode local.
	for _, tc := range []struct {
		typ           core.MediaType
		local, french core.RatingKey
	}{
		{core.TypeMovie, core.MovieKey(1), core.MovieKey(2)},
		{core.TypeShow, core.ShowKey(1), core.ShowKey(2)},
	} {
		for _, viewer := range []int64{1, 2} {
			want := []core.RatingKey{tc.french}
			if viewer == 1 {
				want = []core.RatingKey{tc.local, tc.french}
			}
			page, err := c.Browse(t.Context(), core.BrowseQuery{Filter: core.Filter{Type: tc.typ, CatalogViewerID: viewer}, Sort: core.SortTitle, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if page.Total != len(want) || len(page.Items) != len(want) {
				t.Fatalf("%s viewer=%d total=%d items=%d want=%v", tc.typ, viewer, page.Total, len(page.Items), want)
			}
			for i, key := range want {
				if page.Items[i].Key != key {
					t.Fatalf("%s viewer=%d item=%d got=%d want=%d", tc.typ, viewer, i, page.Items[i].Key, key)
				}
			}
		}
	}
}
