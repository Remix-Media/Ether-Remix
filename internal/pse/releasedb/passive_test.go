package releasedb

import (
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"testing"
)

func TestPassiveOverridesAutomaticSearchButKeepsPre(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_INDEXER_PASSIVE": "on", "PSE_INDEXER": "on", "PSE_PREDB": "on", "PSE_PREDB_PUBLIC": "on"})()
	cfg := LoadSettings()
	if cfg.Enabled || !cfg.PreDB.Active() {
		t.Fatal("wrong passive settings")
	}
}
