package resolver

import (
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"testing"
)

func TestAlkoPlaybackUsesSameAssociationPolicy(t *testing.T) {
	req := core.SearchRequest{Type: core.TypeMovie, Title: "Titre français", Year: 2020, IDs: core.IDs{TMDB: 42}}
	title := &core.Title{Title: req.Title, Year: req.Year}
	for _, tc := range []struct {
		name string
		want string
	}{{"English.Title.1080p.mkv", ""}, {"English.Title.1999.1080p.mkv", "year_conflict"}, {"English.Title.S01E01.mkv", "media_type_conflict"}} {
		r := core.Release{ID: "sfr-alko:test", Name: tc.name, IndexerID: "remix-alko", Size: 1000, Protocol: core.ProtocolHTTP, StreamDebrid: "alldebrid", StreamURL: "https://alldebrid.com/f/test", TitleIDs: req.IDs, Info: releaseparse.Parse(tc.name)}
		if got := rejectIdentity(r, title, req, "fr"); got != tc.want {
			t.Fatalf("%s: %s", tc.name, got)
		}
	}
}
