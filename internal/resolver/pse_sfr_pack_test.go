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
		Indexer: "StreamFusion Reborn", IndexerID: core.SFRSearchIndexerID, TitleIDs: core.IDs{TMDB: 42},
	})
	files := []debrid.File{
		{Path: "Serie.S01/Serie.S01E02.mkv", Size: 1_500_000_000},
		{Path: "Serie.S01/Serie.S01E01.mkv", Size: 1_000_000_000},
	}
	for _, tc := range []struct {
		name    string
		episode int
		path    string
		single  string
	}{
		{name: "E01", episode: 1, path: files[1].Path},
		{name: "E02", episode: 2, path: files[0].Path},
		{name: "épisode absent", episode: 3},
		{name: "vidéo unique non numérotée", episode: 3, single: "Video.mkv"},
		{name: "autre épisode en numérotation classique", episode: 3, single: "01 - Episode.mkv"},
		{name: "numéros classique et explicite contradictoires", episode: 3, single: "03 - Serie.S01E01.mkv"},
		{name: "numéro dans le dossier seul", episode: 3, single: "Serie.S01E03/Video.mkv"},
		{name: "épisode unique en numérotation classique", episode: 1, single: "01 - Episode.mkv", path: "01 - Episode.mkv"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			release := withTarget(pack, core.SearchRequest{Type: core.TypeEpisode, Season: 1, Episode: tc.episode, IDs: core.IDs{TMDB: 42}})
			if release.Target == nil || release.Target.Season != 1 || release.Target.Episode != tc.episode || release.Target.PackID != hash {
				t.Fatalf("cible : %+v", release.Target)
			}
			videos := files
			if tc.single != "" {
				videos = []debrid.File{{Path: tc.single, Size: 1_000_000_000}}
			}
			file, err := debrid.ChooseFile(videos, release.Target)
			if tc.path == "" {
				if !errors.Is(err, core.ErrWrongContent) || file.Path != "" {
					t.Fatalf("épisode absent : %v, %v", file, err)
				}
			} else if err != nil || file.Path != tc.path {
				t.Fatalf("fichier : %v, attendu %s (%v)", file, tc.path, err)
			}
		})
	}
	single := pack
	single.Name = "Serie.S01E03.FRENCH.1080p.WEB"
	single.Info = core.ReleaseInfo{}
	single = withParsed(single)
	got := withTarget(single, core.SearchRequest{Type: core.TypeEpisode, Season: 1, Episode: 3})
	if _, err := debrid.ChooseFile([]debrid.File{{Path: "Video.mkv", Size: 1_000_000_000}}, got.Target); err != nil {
		t.Fatalf("torrent d’épisode individuel : %v", err)
	}
	otherSource := pack
	otherSource.IndexerID = "another-indexer"
	got = withTarget(otherSource, core.SearchRequest{Type: core.TypeEpisode, Season: 1, Episode: 3})
	if _, err := debrid.ChooseFile([]debrid.File{{Path: "Video.mkv", Size: 1_000_000_000}}, got.Target); err != nil {
		t.Fatalf("pack d’une autre source : %v", err)
	}
}
