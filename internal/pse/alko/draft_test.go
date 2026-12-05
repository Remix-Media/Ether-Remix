package alko

import "testing"

func TestDraftKeepsKeyOnlyForSameAddress(t *testing.T) {
	s := Settings{URL: "http://stream-fusion:8080", Key: "saved"}
	for _, c := range []struct{ url, key, wantURL, wantKey string }{
		{"", "", "http://stream-fusion:8080", "saved"},
		{"http://stream-fusion:8080/", "", "http://stream-fusion:8080", "saved"},
		{"http://other:8080", "", "http://other:8080", ""},
		{"http://other:8080", " typed ", "http://other:8080", "typed"},
	} {
		got := s.Draft(c.url, c.key)
		if got.URL != c.wantURL || got.Key != c.wantKey {
			t.Errorf("Draft(%q, %q) = %q %q", c.url, c.key, got.URL, got.Key)
		}
	}
}
