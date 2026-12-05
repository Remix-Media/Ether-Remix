package admin

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
)

func TestAddic7edCookieRedactionRoundTrip(t *testing.T) {
	prev := config.Config{Addic7ed: config.Addic7ed{Enabled: true, Cookie: "session=private-fixture"}}
	masked := RedactConfig(prev)
	raw, _ := json.Marshal(masked)
	if strings.Contains(string(raw), "private-fixture") || masked.Addic7ed.Cookie != RedactedSecret {
		t.Fatal("cookie leaked")
	}
	restored, errs := UnredactConfig(masked, prev)
	if len(errs) != 0 || restored.Addic7ed != prev.Addic7ed {
		t.Fatal("cookie not preserved")
	}
	_, errs = UnredactConfig(masked, config.Config{})
	if len(errs) == 0 {
		t.Fatal("placeholder accepted without saved cookie")
	}
}
