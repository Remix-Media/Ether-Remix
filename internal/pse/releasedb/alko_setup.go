package releasedb

import (
	"strings"

	"github.com/braedonsaunders/ether/internal/config"
)

// AlkoPlaybackReady : source Alkodiques active et compte AllDebrid utilisable.
// La lecture est alors possible sans indexeur.
func AlkoPlaybackReady(providers []config.DebridProvider) bool {
	if !AlkoAPIEnabled() {
		return false
	}
	for _, p := range providers {
		if p.Enabled && p.Kind == "alldebrid" && strings.TrimSpace(p.APIKey) != "" {
			return true
		}
	}
	return false
}
