package app

import (
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

// Le filtre d'admission des recherches ne doit pas écarter les packs de
// saison 1 de la base StreamFusion pour une demande d'épisode (#342).
func TestStrictAdmissionKeepsSFRSeasonOnePackForEpisode(t *testing.T) {
	req := core.SearchRequest{Type: core.TypeEpisode, Title: "Goblin", Year: 2016, Season: 1, Episode: 1,
		IDs: core.IDs{TMDB: 67915}, SeriesIdentityChecked: true}
	pack := func(name, indexer string) core.Release {
		h := strings.Repeat("a", 40)
		return core.Release{ID: h, InfoHash: h, Name: name, Protocol: core.ProtocolTorrent, IndexerID: indexer,
			TitleIDs: core.IDs{TMDB: 67915}, Info: releaseparse.Parse(name)}
	}
	for _, tc := range []struct {
		name    string
		release core.Release
		want    bool
	}{
		{"pack S01", pack("Goblin.2016.S01.INTEGRALE.VOSTFR.2160p.WEB.HDR10.AAC.2.0.x265-DFE", core.SFRSearchIndexerID), true},
		{"pack S01 sans année", pack("Goblin.S01.VOSTFR.1080p.WEB.x264-FiND", core.SFRSearchIndexerID), true},
		{"pack multi-saisons", pack("Goblin.2016.S01+S02.VOSTFR.1080p.WEB.x264-FiND", core.SFRSearchIndexerID), false},
		{"pack S02 pour S01E01", pack("Goblin.2016.S02.VOSTFR.1080p.WEB.x264-FiND", core.SFRSearchIndexerID), false},
		{"pack d'une autre source", pack("Goblin.2016.S01.VOSTFR.1080p.WEB.x264-FiND", "autre"), false},
		{"autre série", pack("Autre.Serie.2016.S01.VOSTFR.1080p.WEB.x264-FiND", core.SFRSearchIndexerID), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strictReferenceAdmission(req, tc.release) == ""
			if got != tc.want {
				t.Fatalf("admission = %v, attendu %v (%q)", got, tc.want, strictReferenceAdmission(req, tc.release))
			}
		})
	}
	// Sans identité de série confirmée ni année dans le nom, le pack est écarté.
	unchecked := req
	unchecked.SeriesIdentityChecked = false
	if strictReferenceAdmission(unchecked, pack("Goblin.S01.VOSTFR.1080p.WEB.x264-FiND", core.SFRSearchIndexerID)) == "" {
		t.Fatal("pack sans identité confirmée admis")
	}
}
