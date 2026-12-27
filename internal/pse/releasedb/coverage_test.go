package releasedb

import (
	"fmt"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestCoverageUsesDistinctLocalEpisodeKeys(t *testing.T) {
	db := store.OpenTest(t)
	st := NewStore(db)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE catalog_titles(
		key INTEGER PRIMARY KEY,type TEXT,browsable INTEGER,language TEXT,leaf_count INTEGER,
		show_key INTEGER,season INTEGER,episode INTEGER,release_known INTEGER,released_ts INTEGER);
		CREATE TABLE catalog_keywords(key INTEGER,keyword TEXT);
		CREATE TABLE catalog_genres(key INTEGER,genre TEXT);`)
	if c, err := st.Coverage(t.Context()); err != nil || c != (Coverage{}) {
		t.Fatalf("empty catalogue: %+v %v", c, err)
	}
	for _, k := range []core.RatingKey{core.MovieKey(1), core.MovieKey(2)} {
		exec(`INSERT INTO catalog_titles(key,type,browsable,language) VALUES(?,'movie',1,'fr')`, k)
	}
	exec(`INSERT INTO catalog_titles(key,type,browsable) VALUES(?,'movie',0),(9000000000000001,'movie',1)`, core.MovieKey(3))
	exec(`INSERT INTO catalog_keywords VALUES(?,'anime'),(?,'Anime')`, core.MovieKey(1), core.MovieKey(1))
	exec(`INSERT INTO catalog_genres VALUES(?,'animation'),(?,'Animation')`, core.MovieKey(2), core.ShowKey(1))
	for show := int64(1); show <= 6; show++ {
		exec(`INSERT INTO catalog_titles(key,type,browsable,language,leaf_count) VALUES(?,'show',1,'ja',2)`, core.ShowKey(show))
		for episode := 1; episode <= 2; episode++ {
			known, at := 1, int64(1)
			switch {
			case show == 3 && episode == 2:
				continue // incomplete local inventory
			case show == 4 && episode == 2:
				known, at = 0, 0
			case show == 5 && episode == 2:
				at = st.now().Unix() + 1000
			}
			exec(`INSERT INTO catalog_titles(key,type,show_key,season,episode,release_known,released_ts) VALUES(?,'episode',?,1,?,?,?)`,
				core.EpisodeKey(show, 1, episode), core.ShowKey(show), episode, known, at)
		}
	}
	for id, k := range []core.RatingKey{
		core.MovieKey(1), core.MovieKey(1), core.MovieKey(3), core.MovieKey(4),
		core.EpisodeKey(1, 1, 1), core.EpisodeKey(1, 1, 2),
		core.EpisodeKey(2, 1, 1), core.EpisodeKey(2, 1, 1), core.EpisodeKey(2, 0, 1),
		core.EpisodeKey(3, 1, 1), core.EpisodeKey(4, 1, 1), core.EpisodeKey(5, 1, 1),
	} {
		exec(`INSERT INTO pse_release_library(title_key,release_id,source_id,source_signature,payload,first_seen,last_seen,expires)
			VALUES(?,?,?,?,?,?,?,?)`, k, fmt.Sprint(core.VerifiedFileIDPrefix, id), AlkoSourceID, "x", "x", 1, 1, 0)
	}
	exec(`INSERT INTO pse_release_library(title_key,release_id,source_id,source_signature,payload,first_seen,last_seen,expires)
		VALUES(?,'not-alko','other','x','x',1,1,0)`, core.EpisodeKey(2, 1, 2))
	if err := RebuildAlkoTitles(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	want := Coverage{
		Movie: TitleCoverage{Titles: 2, Alko: 1},
		Show:  ShowCoverage{TitleCoverage: TitleCoverage{Titles: 6, Alko: 5}, Complete: 1, Unknown: 3, MissingEpisodes: 1},
		Anime: TitleCoverage{Titles: 2, Alko: 2},
	}
	if got, err := st.Coverage(t.Context()); err != nil || got != want {
		t.Fatalf("got %+v, want %+v (%v)", got, want, err)
	}
}
