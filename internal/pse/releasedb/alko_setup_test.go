package releasedb

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestAlkoPlaybackReady(t *testing.T) {
	accounts := []config.DebridProvider{{Kind: "alldebrid", APIKey: "k", Enabled: true}}
	defer pseenv.Replace(map[string]string{"PSE_ALKO": "off"})()
	if AlkoPlaybackReady(accounts) {
		t.Fatal("ready without Alkodiques")
	}
	defer pseenv.Replace(map[string]string{"PSE_ALKO": "on", "PSE_ALKO_KEY": "key"})()
	if !AlkoPlaybackReady(accounts) {
		t.Fatal("Alkodiques with AllDebrid should be ready")
	}
	accounts[0].Kind = "realdebrid"
	if AlkoPlaybackReady(accounts) {
		t.Fatal("Alkodiques requires an AllDebrid account")
	}
}
