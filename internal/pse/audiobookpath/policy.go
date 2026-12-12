// Package audiobookpath controls the independently selected audiobook paths.
package audiobookpath

import (
	"strings"

	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// Existing installations retain their paths until the owner explicitly disables one.
func Streaming() bool { return pseenv.Get("PSE_AUDIOBOOK_STREAMING") != "off" }
func Downloads() bool { return pseenv.Get("PSE_AUDIOBOOK_DOWNLOADS") != "off" }
func Local() bool     { return pseenv.Get("PSE_AUDIOBOOK_LOCAL") != "off" }
func PlaybackAllowed(plugin string) bool {
	if strings.HasPrefix(plugin, "remix.localbooks.") {
		return Local()
	}
	return Streaming()
}
