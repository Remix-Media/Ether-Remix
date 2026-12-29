package frenchcat

import (
	"database/sql"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
	_ "modernc.org/sqlite"
)

// Une release MULTi québécoise ne doit pas faire passer un film quand la
// VFQ n'est pas choisie ; une MULTi ordinaire, si.
func TestQuebecMultiReleaseNeedsVFQ(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE catalog_titles (key TEXT, language TEXT)`,
		`CREATE TABLE catalog_home_release_dates (key TEXT, country TEXT, released_ts INTEGER)`,
		`CREATE TABLE pse_releases (title_key TEXT, languages TEXT, name TEXT)`,
		`CREATE TABLE pse_source_titles (title_key TEXT, source_id TEXT, releases INTEGER, fr INTEGER, multi INTEGER, vostfr INTEGER)`,
		`INSERT INTO catalog_titles VALUES ('vfq','en'),('ca','en'),('vff','en')`,
		`INSERT INTO pse_releases VALUES
			('vfq','multi,french,english,vfq','I.Play.Rocky.2026.MULTi.VFQ.1080p.WEB-DL.H264-Slay3R'),
			('ca','multi,english','I.Play.Rocky.2026.MULTi.CA.1080p.WEB.H264-SUPPLY'),
			('vff','multi,english','Film.2026.MULTi.1080p.WEB.H264-GRP')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	kept := func(releases ...string) map[string]bool {
		s := Settings{Enabled: true, Releases: releases, Types: map[core.MediaType]bool{core.TypeMovie: true}}
		cond, args := s.SQL(store.SQLite, "t.key", "", core.TypeMovie, 0, false)
		rows, err := db.Query("SELECT t.key FROM catalog_titles t WHERE "+cond, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]bool{}
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				t.Fatal(err)
			}
			out[k] = true
		}
		return out
	}
	if got := kept("vff", "vfi", "multi"); got["vfq"] || got["ca"] || !got["vff"] {
		t.Fatalf("sans VFQ : gardés %v, attendu seulement vff", got)
	}
	if got := kept("vfq", "multi"); !got["vfq"] || !got["ca"] || !got["vff"] {
		t.Fatalf("avec VFQ : gardés %v, attendu les trois", got)
	}
}
