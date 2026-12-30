package trackprefs

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

// Placer l'audiodescription avant la VF pour que l'ordre du fichier ne masque pas une égalité.
func TestAudioDescriptionNeverBeatsTheMainDub(t *testing.T) {
	streams := []core.StreamInfo{
		{Type: "audio", Language: "eng", Codec: "dts", Title: "English", Default: true},
		{Type: "audio", Language: "fre", Codec: "ac3", Title: "AD (French)"},
		{Type: "audio", Language: "fre", Codec: "dts", Title: "French (VFF)"},
		{Type: "audio", Language: "fre", Codec: "dts", Title: "French (VFQ)"},
		{Type: "audio", Language: "eng", Codec: "ac3", Title: "AD (English)"},
	}
	for _, wanted := range [][]string{{"fr"}, {"fre"}, {"fr-FR"}, {"fr", "en"}} {
		if got := pick(streams, "audio", wanted, "", false, nil, "en"); got != 2 {
			t.Errorf("%v : piste %d, attendue 2 (VFF)", wanted, got)
		}
	}
	if got := pick(streams, "audio", []string{"fr"}, "", false, &Choice{Language: "fr"}, "en"); got != 2 {
		t.Errorf("français mémorisé : piste %d, attendue 2 (VFF)", got)
	}
	if got := pick(streams, "audio", []string{"en"}, "", false, nil, "en"); got != 0 {
		t.Errorf("anglais : piste %d, attendue 0", got)
	}
	// Seule piste du fichier : elle se lit quand même.
	if got := pick(streams[1:2], "audio", []string{"fr"}, "", false, nil, "en"); got != 0 {
		t.Errorf("audiodescription seule : piste %d, attendue 0", got)
	}
}

func TestNegatedAudioRoleKeepsFrenchPreference(t *testing.T) {
	for _, title := range []string{"French (VFF) - sans commentaires", "French (VFF) - sans audiodescription", "Français sans AD"} {
		streams := []core.StreamInfo{
			{Type: "audio", Language: "eng", Title: "English", Default: true},
			{Type: "audio", Language: "fre", Title: title},
		}
		if got := pick(streams, "audio", []string{"fr"}, "", false, nil, "en"); got != 1 {
			t.Errorf("%q : piste %d, attendue 1 (VF)", title, got)
		}
	}
}
