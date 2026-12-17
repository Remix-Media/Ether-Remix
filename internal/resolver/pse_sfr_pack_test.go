package resolver

import (
	"errors"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
)

func TestSFRSeasonPackSelectsRequestedEpisode(t *testing.T) {
	hash := strings.Repeat("a", 40)
	pack := withParsed(core.Release{
		ID: hash, InfoHash: hash, MagnetURL: "magnet:?xt=urn:btih:" + hash,
		Name: "Serie.S01.FRENCH.1080p.WEB", Protocol: core.ProtocolTorrent,
		Indexer: "StreamFusion Reborn", TitleIDs: core.IDs{TMDB: 42},
	})
	files := []debrid.File{
		{Path: "Serie.S01/Serie.S01E02.mkv", Size: 1_500_000_000},
		{Path: "Serie.S01/Serie.S01E01.mkv", Size: 1_000_000_000},
	}
	for _, tc := range []struct {
		name    string
		episode int
		path    string
	}{
		{name: "E01", episode: 1, path: files[1].Path},
		{name: "E02", episode: 2, path: files[0].Path},
		{name: "épisode absent", episode: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			release := withTarget(pack, core.SearchRequest{Type: core.TypeEpisode, Season: 1, Episode: tc.episode, IDs: core.IDs{TMDB: 42}})
			if release.Target == nil || release.Target.Season != 1 || release.Target.Episode != tc.episode || release.Target.PackID != hash {
				t.Fatalf("cible : %+v", release.Target)
			}
			file, err := debrid.ChooseFile(files, release.Target)
			if tc.path == "" {
				if !errors.Is(err, core.ErrWrongContent) || file.Path != "" {
					t.Fatalf("épisode absent : %v, %v", file, err)
				}
			} else if err != nil || file.Path != tc.path {
				t.Fatalf("fichier : %v, attendu %s (%v)", file, tc.path, err)
			}
		})
	}
}
