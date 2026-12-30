package releaseparse

import (
	"slices"
	"testing"
)

// Des 4K « MULTi.VFI » passaient derrière des
// 1080p VFF, car seul « multi » était lu dans leur nom.
func TestFrenchTags(t *testing.T) {
	for name, want := range map[string][]string{
		"Movie.2019.MULTi.VFI.REMUX.2160p.Atmos.TrueHD.7.1.h265":           {"multi", "french"},
		"Movie 2019 VFi 2160p BluRay 4K HDR DTS-HD MA x265-HD2":            {"french"},
		"Movie.2019.Multi.VF.1080p.Bluray.x264-BDHD":                       {"multi", "french"},
		"Serie Exemple.2019.S1E01.VF-VOSTFR.1080p.BDRip.AAC.x265.zza":      {"french"},
		"Movie.2019.VOF.1080p.BluRay.DTS.5.1.x264-Notag":                   {"french"},
		"Movie.2019.VOQ.2160p.BluRay.DDP.x265-QTZ":                         {"french"},
		"Vf.2019.1080p.WEB.x264-GRP":                                       nil, // un mot du titre
		"VFI.Story.2019.ENGLISH.1080p.WEB.x264-GRP":                        {"english"},
		"Movie.2019.VFHD.1080p.WEB.x264-GRP":                               nil,
		"Movie.2019.UNRATED.DVDRip.XviD-VFC":                               nil, // un nom d'équipe
		"Bundesliga.2026.12.20.VfB.Stuttgart.vs.Bayern.1080p.WEB.h264-GRP": nil, // un club
	} {
		if got := Parse(name).Languages; !slices.Equal(got, want) {
			t.Errorf("%s = %v, attendu %v", name, got, want)
		}
	}
	name := "Film.2026.VFI.VOSTFR.1080p.WEB-GRP"
	if got := SpokenLanguages(name, Parse(name).Languages); !slices.Contains(got, "french") {
		t.Errorf("VFI avec VOSTFR perd son français : %v", got)
	}
}
