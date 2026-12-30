package selection

import "testing"

func TestPickBackdropPrefersTextless(t *testing.T) {
	type image struct{ path, locale string }
	french := image{"/titre.jpg", "fr"}
	english := image{"/title.jpg", "en"}
	first, second := image{"/a.jpg", ""}, image{"/b.jpg", ""}
	for _, tc := range []struct {
		name      string
		items     []image
		canonical string
		want      string
	}{
		{"textless over the viewer's language", []image{french, first, second}, "/titre.jpg", "/a.jpg"},
		{"textless canonical kept", []image{french, first, second}, "/b.jpg", "/b.jpg"},
		{"no textless, viewer's language", []image{english, french}, "/title.jpg", "/titre.jpg"},
		{"no textless nor viewer's language", []image{english}, "/title.jpg", "/title.jpg"},
		{"no candidate", nil, "/seul.jpg", "/seul.jpg"},
	} {
		got := PickBackdrop(New("fr-FR", "en"), tc.items, tc.canonical, func(i image) (string, string, int) {
			return i.path, i.locale, 0
		})
		if got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
