package releaseparse

import (
	"github.com/braedonsaunders/ether/internal/core"
	"testing"
)

func TestAlkoAssociationUsesVerifiedTMDBAndKeepsContradictions(t *testing.T) {
	movie := core.SearchRequest{Type: core.TypeMovie, Title: "Titre français", Year: 2020, IDs: core.IDs{TMDB: 42}}
	episode := core.SearchRequest{Type: core.TypeEpisode, Title: "Titre français", Year: 2020, IDs: core.IDs{TMDB: 42}, Season: 1, Episode: 2}
	for _, tc := range []struct {
		name   string
		req    core.SearchRequest
		source string
		echoed bool
		tmdb   int64
		want   string
	}{
		{"English.Title.1080p.mkv", movie, "remix-alko", false, 42, ""},
		{"English.Title.S01E02.1080p.mkv", episode, "remix-alko", false, 42, ""},
		{"English.Title.1999.1080p.mkv", movie, "remix-alko", false, 42, "year_conflict"},
		{"English.Title.1999.S01E02.mkv", episode, "remix-alko", false, 42, "year_conflict"},
		{"English.Title.S01E03.mkv", episode, "remix-alko", false, 42, "episode_conflict"},
		{"English.Title.S01E02.mkv", movie, "remix-alko", false, 42, "media_type_conflict"},
		{"English.Title.1080p.mkv", movie, "remix-alko", false, 43, "identifier_conflict"},
		{"English.Title.1080p.mkv", movie, "other", false, 42, "unconfirmed_title"},
		{"English.Title.1080p.mkv", movie, "remix-alko", true, 42, "unconfirmed_title"},
		{"English.Title.1080p.mkv", movie, "remix-alko", false, 0, "unconfirmed_title"},
	} {
		t.Run(tc.name+tc.source+tc.want, func(t *testing.T) {
			r := core.Release{ID: "sfr-alko:test", Name: tc.name, IndexerID: tc.source, Size: 1000, Protocol: core.ProtocolHTTP, StreamDebrid: "alldebrid", StreamURL: "https://alldebrid.com/f/test", TitleIDs: core.IDs{TMDB: tc.tmdb}, TitleIDsEchoed: tc.echoed}
			if got := AssociationReason(tc.req, r); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
			if tc.want == "" {
				r.StreamURL = "https://other.invalid/file"
				if AssociationReason(tc.req, r) == "" {
					t.Fatal("unverified source trusted")
				}
			}
		})
	}
}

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
