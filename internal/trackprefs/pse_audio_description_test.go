package trackprefs

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

// Pistes d'un remux, dans l'ordre du fichier : « AD (French) »
// passait devant « French (VFF) », lu comme du français de France.
func TestAudioDescriptionNeverBeatsTheMainDub(t *testing.T) {
	streams := []core.StreamInfo{
		{Type: "audio", Language: "eng", Codec: "dts", Title: "English", Default: true},
		{Type: "audio", Language: "fre", Codec: "dts", Title: "French (VFF)"},
		{Type: "audio", Language: "fre", Codec: "dts", Title: "French (VFQ)"},
		{Type: "audio", Language: "eng", Codec: "ac3", Title: "AD (English)"},
		{Type: "audio", Language: "fre", Codec: "ac3", Title: "AD (French)"},
	}
	for _, wanted := range [][]string{{"fr"}, {"fre"}, {"fr-FR"}, {"fr", "en"}} {
		if got := pick(streams, "audio", wanted, "", false, nil, "en"); got != 1 {
			t.Errorf("%v : piste %d, attendue 1 (VFF)", wanted, got)
		}
	}
	if got := pick(streams, "audio", []string{"fr"}, "", false, &Choice{Language: "fr"}, "en"); got != 1 {
		t.Errorf("français mémorisé : piste %d, attendue 1 (VFF)", got)
	}
	if got := pick(streams, "audio", []string{"en"}, "", false, nil, "en"); got != 0 {
		t.Errorf("anglais : piste %d, attendue 0", got)
	}
	// Seule piste du fichier : elle se lit quand même.
	if got := pick(streams[4:], "audio", []string{"fr"}, "", false, nil, "en"); got != 0 {
		t.Errorf("audiodescription seule : piste %d, attendue 0", got)
	}
}
