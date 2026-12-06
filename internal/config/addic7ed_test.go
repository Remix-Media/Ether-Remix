package config

import (
	"os"
	"strings"
	"testing"
)

func TestAddic7edCookieSealedAtRest(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	const cookie = "wikisubtitlesuser=fixture; wikisubtitlespass=private-fixture-cookie"
	if err = s.Update(func(c *Config) error { c.Addic7ed = Addic7ed{Enabled: true, Cookie: cookie}; return nil }); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "private-fixture-cookie") || !strings.Contains(string(raw), sealedMarker) {
		t.Fatal("cookie is not sealed")
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Get().Addic7ed.Cookie != cookie {
		t.Fatal("cookie round trip failed")
	}
	found := false
	for _, v := range ProtectedValues(reopened.Read()) {
		if v == cookie {
			found = true
		}
	}
	if !found {
		t.Fatal("cookie absent from diagnostics redaction values")
	}
}
