package releaseparse

import (
	"slices"
	"testing"
)

func TestSpokenLanguages(t *testing.T) {
	for _, tc := range []struct {
		name        string
		langs, want []string
	}{
		// Des noms qui ne promettent que des sous-titres français.
		{"Serie.Exemple.S04E01.SUBFRENCH.1080p.WEB.H264-LUCKY", []string{"french"}, nil},
		{"Serie.Exemple.S04E01.VOSTFR.1080p.WEB.H264-FW", []string{"french"}, nil},
		{"serie.exemple.2019.S04E01.VOSTFR.HD.French.1080p", []string{"french"}, nil},
		{"Movie 2019 VOSTFR 1080p 10bit BluRay HDLight AC3 5.1 x265", []string{"english", "french"}, []string{"english"}},
		{"Movie.2019.VOSTFR.1080p.WEB.x264-GRP", []string{"fr"}, nil},
		{"Movie.2019.VOSTFR.1080p.WEB.x264-GRP", []string{"fr-FR", "fr-CA", "french-canada", "en"}, []string{"en"}},
		{"Movie.2019.SUBFRENCH.1080p.WEB.x264-GRP", []string{"french-france"}, nil},
		{"VFI.Story.2019.VOSTFR.1080p.WEB.x264-GRP", []string{"french"}, nil},
		{"Movie.2019.VQ.VOSTFR.1080p.WEB.x264-GRP", []string{"french"}, nil},
		// Une vraie piste française reste annoncée.
		{"Movie.2019.VFQ.VOSTFR.1080p.WEB.x264-GRP", []string{"fr-CA"}, []string{"fr-CA"}},
		{"Movie.2019.FR-FR.VOSTFR.1080p.WEB.x264-GRP", []string{"fr-FR"}, []string{"fr-FR"}},
		{"Movie.2019.FR.AAC.VOSTFR.1080p.WEB.x264-GRP", []string{"fr"}, []string{"fr"}},
		{"Movie.2019.MULTi.VOSTFR.1080p.WEB.x264-GRP", []string{"fr-CA"}, []string{"fr-CA"}},
		{"Movie.2019.FRENCH.1080p.WEB.x264-GRP", []string{"french"}, []string{"french"}},
		{"Movie.2019.VFF.VOSTFR.1080p.WEB.x264-GRP", []string{"french"}, []string{"french"}},
		{"Movie.2019.VF.VOSTFR.1080p.WEB.x264-GRP", []string{"french"}, []string{"french"}},
		{"Movie.2019.VOSTFR+FRENCH.720p.WEB-DL.x265", []string{"french"}, []string{"french"}},
		{"Movie.2019.MULTi.VOSTFR.1080p.WEB.x264-GRP", []string{"multi", "french"}, []string{"multi", "french"}},
		{"Movie.2019.1080p.FRENCH.Sub.FR.ENG.X264.AC3", []string{"french"}, []string{"french"}},
		{"Movie.2019.1080p.WEB.x264-GRP", []string{"french"}, []string{"french"}},
		{"Movie.2019.CASTELLANO.VOSE.1080p.WEB.x264-GRP", []string{LanguageSpanishSpain}, []string{LanguageSpanishSpain}},
	} {
		in := slices.Clone(tc.langs)
		if got := SpokenLanguages(tc.name, tc.langs); !slices.Equal(got, tc.want) {
			t.Errorf("%s %v = %v, attendu %v", tc.name, in, got, tc.want)
		}
		if !slices.Equal(in, tc.langs) {
			t.Errorf("%s : liste d'origine modifiée", tc.name)
		}
	}
}
