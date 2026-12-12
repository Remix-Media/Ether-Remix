package audiobooktts

import (
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/store"
	"strings"
	"testing"
)

func TestSettingsSealAndBindWorkerToken(t *testing.T) {
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{DB: store.OpenTest(t), Sealer: cfg}
	secret := strings.Repeat("test", 10)
	if err = s.Save(t.Context(), Settings{Enabled: true, URL: "http://worker:8080", Token: secret}); err != nil {
		t.Fatal(err)
	}
	public, err := s.Settings(t.Context())
	if err != nil || public.Token != "" || !public.HasToken {
		t.Fatalf("public settings leaked or lost token: %v", err)
	}
	var stored string
	if err = s.DB.QueryRow("SELECT secret FROM pse_audiobook_tts_config").Scan(&stored); err != nil || strings.Contains(stored, secret) {
		t.Fatal("secret not sealed")
	}
	if err = s.Save(t.Context(), Settings{Enabled: true, URL: "http://other:8080"}); err == nil {
		t.Fatal("secret followed changed endpoint")
	}
	if err = s.Save(t.Context(), Settings{Enabled: true, URL: "http://worker:8080"}); err != nil {
		t.Fatal(err)
	}
	if err = s.Save(t.Context(), Settings{}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Connection(t.Context()); err == nil {
		t.Fatal("disabled worker still connected")
	}
}
