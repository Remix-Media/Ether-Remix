package selection

import "testing"

func TestPickPosterPrefersOneCarryingTheTitle(t *testing.T) {
	type image struct {
		path, locale string
		score        int
	}
	french, quebec := image{"/fr.jpg", "fr", 1}, image{"/qc.jpg", "fr", 0}
	original, second := image{"/ja.jpg", "ja", 0}, image{"/ja-2.jpg", "ja", 0}
	textless := image{"/sans-texte.jpg", "", 0}
	for _, tc := range []struct {
		name      string
		items     []image
		canonical string
		want      string
	}{
		{"viewer's language", []image{textless, original, french}, "/ja.jpg", "/fr.jpg"},
		{"viewer's country first", []image{quebec, french}, "/qc.jpg", "/fr.jpg"},
		{"original language over textless", []image{textless, original, second}, "/sans-texte.jpg", "/ja.jpg"},
		{"canonical in another language over textless", []image{textless}, "/en.jpg", "/en.jpg"},
		{"original language over another one", []image{textless, original}, "/en.jpg", "/ja.jpg"},
		{"textless when there is nothing else", []image{textless}, "", "/sans-texte.jpg"},
		{"textless canonical kept", []image{{"/autre.jpg", "", 0}, textless}, "/sans-texte.jpg", "/sans-texte.jpg"},
		{"no candidate", nil, "/seule.jpg", "/seule.jpg"},
	} {
		got := PickPoster(New("fr-FR", "ja"), tc.items, tc.canonical, func(i image) (string, string, int) {
			return i.path, i.locale, i.score
		})
		if got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
