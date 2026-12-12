package animemap

import (
	"os"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

// Opt-in audit of a separately fetched public dataset, never a fixture or a
// playback test. The dataset itself is deliberately not checked into Git.
func TestPSERealAnimeLists(t *testing.T) {
	path := os.Getenv("REMIX_ANIME_XML_AUDIT")
	if path == "" {
		t.Skip("set REMIX_ANIME_XML_AUDIT to a downloaded Anime-Lists XML file")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := parseAnimeListsRecords(f)
	if err != nil {
		t.Fatal(err)
	}
	idx := buildIndex(nil, records, nil)
	for _, tc := range []struct {
		name       string
		tmdb       int64
		season, ep int
		wantID     int64
		wantEp     int
		want       bool
	}{
		{"One Piece", 37854, 2, 1, 69, 62, true},
		{"Naruto", 46260, 2, 1, 0, 0, false},
		{"Naruto Shippuden", 31910, 5, 2, 4880, 90, true},
		{"Bleach", 30984, 2, 1, 0, 0, false},
		{"Dragon Ball", 12609, 2, 1, 0, 0, false},
		{"Pokemon", 60572, 2, 1, 0, 0, false},
		{"Detective Conan", 30983, 2, 1, 0, 0, false},
		{"Attack on Titan", 1429, 1, 1, 0, 0, false},
		{"Monogatari", 46195, 1, 1, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := core.SearchRequest{Type: core.TypeEpisode, Season: tc.season, Episode: tc.ep}
			req.IDs.TMDB = tc.tmdb
			id, ep, ok, covered := idx.pseLookup(req, AniDB)
			t.Logf("XML explicit: id=%d episode=%d matched=%v covered=%v", id, ep, ok, covered)
			if ok != tc.want || (ok && (id != tc.wantID || ep != tc.wantEp)) {
				t.Fatalf("dataset differs: %d %d %v", id, ep, ok)
			}
		})
	}
}
