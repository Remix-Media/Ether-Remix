package stremio

import (
	"slices"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestConvertFrenchSubtitleFlags(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want []string
	}{
		{"VOSTFR", nil},
		{"SUBFRENCH", nil},
		{"VFQ.VOSTFR", []string{"french", "fr-CA"}},
	} {
		label := "Movie.2014." + tc.tag + ".1080p.BluRay.x264-GRP"
		s := Stream{Name: "Addon 🇫🇷", Title: "Movie 2014 1080p BluRay x264-GRP", URL: "https://addon.example/x", ReleaseLabel: label, Ether: []byte(`{"languages":["fr-CA"]}`)}
		got := Convert([]Stream{s}, core.SearchRequest{Type: core.TypeMovie, Title: "Movie"}, Lookup{}, ConvertOptions{PluginMetadata: true})
		if len(got.Releases) != 1 || !slices.Equal(got.Releases[0].Info.Languages, tc.want) {
			t.Errorf("%s : %+v", tc.tag, got.Releases)
		}
	}
}
