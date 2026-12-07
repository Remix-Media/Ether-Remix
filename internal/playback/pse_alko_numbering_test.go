package playback

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestAlkoNumberingAtOpen(t *testing.T) {
	title := &core.Title{Type: core.TypeEpisode, Season: 1, Episode: 71}
	rel := core.Release{Name: "Serie.S04E08.mkv", AlkoSeason: 1, AlkoEpisode: 71}
	payload := []byte(debridPayloadPrefix + `{"path":"Serie.S04E08.mkv","alkoSeason":1,"alkoEpisode":71}`)
	if !releaseMatchesTitle(rel, title) || !payloadMatchesTitle(payload, title) {
		t.Fatal("supplied episode refused at open")
	}
	title.Season, title.Episode = 4, 8
	if releaseMatchesTitle(rel, title) || payloadMatchesTitle(payload, title) {
		t.Fatal("file opened for another episode")
	}
}
