package releaseparse

import (
	"github.com/braedonsaunders/ether/internal/core"
	"testing"
)

func TestAlkoNumberingBindsTheFileToItsEpisode(t *testing.T) {
	req := core.SearchRequest{Type: core.TypeEpisode, Title: "Série", Year: 2010, IDs: core.IDs{TMDB: 42}, Season: 1, Episode: 71}
	r := core.Release{ID: "sfr-alko:test", Name: "Serie.2013.S04E08.mkv", IndexerID: "remix-alko", Size: 1000, Protocol: core.ProtocolHTTP, StreamDebrid: "alldebrid", StreamURL: "https://alldebrid.com/f/test", TitleIDs: core.IDs{TMDB: 42}}
	if got := AssociationReason(req, r); got != "year_conflict" {
		t.Fatalf("untrusted numbering: %q", got)
	}
	r.AlkoSeason, r.AlkoEpisode = 1, 71
	if got := AssociationReason(req, r); got != "" {
		t.Fatalf("supplied episode refused: %q", got)
	}
	// Even the episode written in the name is refused: the source says otherwise.
	req.Season, req.Episode, req.Year = 4, 8, 2013
	if got := AssociationReason(req, r); got != "episode_conflict" {
		t.Fatalf("other episode accepted: %q", got)
	}
	r.TitleIDs.TMDB = 43
	if got := AssociationReason(req, r); got != "identifier_conflict" {
		t.Fatalf("other title accepted: %q", got)
	}
}
