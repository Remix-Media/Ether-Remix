package experience

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
)

// Les listes d'épisodes gardent le choix de sources de la bibliothèque.
func TestPSEScopedShowFilterKeepsSources(t *testing.T) {
	got := scopedShowFilter(core.Filter{PSESources: libopts.All}, nil)
	if got.PSESources != libopts.All {
		t.Fatalf("PSESources = %q", got.PSESources)
	}
}
