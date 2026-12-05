package adapters

import (
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/plugins"
	"testing"
)

func TestSpokenTrackResumePolicy(t *testing.T) {
	for _, media := range []string{"audiobook", "music"} {
		decl := plugins.MediaKindMeta{Media: media, Levels: []plugins.KindLevel{{Key: "track", Role: "track", Playable: true}}}
		if got := shouldSkipItemContinue(decl, core.Presentations{}, "track"); got != (media == "music") {
			t.Errorf("%s skip = %v", media, got)
		}
	}
}
