package app

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/markers"
)

func TestSiloCreditsExcludePostCreditsScene(t *testing.T) {
	a := &App{markers: markers.New(markers.Options{})}
	defer a.markers.Close()
	defer a.background.Close()
	key := core.EpisodeKey(7, 1, 1)
	info := core.MediaInfo{Duration: 1500 * time.Second, Chapters: []core.Chapter{
		{Title: "End Credits", Start: 1200 * time.Second, End: 1300 * time.Second},
		{Title: "Post-Credits Scene", Start: 1300 * time.Second, End: 1500 * time.Second},
	}}
	if got := a.creditsMarkers(t.Context(), key, info); len(got) != 0 {
		t.Fatalf("credits followed by a scene cannot finish the episode: %+v", got)
	}
	info.Chapters[1].End = 1350 * time.Second
	info.Chapters = append(info.Chapters, core.Chapter{Title: "End Credits", Start: 1350 * time.Second, End: info.Duration})
	if got := a.creditsMarkers(t.Context(), key, info); len(got) != 2 || got[1].Start != 1350*time.Second {
		t.Fatalf("missing final credits after the scene: %+v", got)
	}
}

func TestSiloCreditsStopDoesNotWaitForStalledLocalSubtitles(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	a := &App{markers: markers.New(markers.Options{Dialogue: func(context.Context, core.RatingKey, core.MediaInfo) ([]markers.DialogueCue, bool) {
		close(entered)
		<-release
		return nil, false
	}})}
	defer a.markers.Close()
	defer a.background.Close()
	defer close(release)
	info := core.MediaInfo{Duration: 1500 * time.Second, Chapters: []core.Chapter{
		{Title: "End Credits", Start: 1200 * time.Second, End: 1500 * time.Second},
	}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan int, 1)
	go func() { done <- len(a.newCreditsReader()(ctx, core.EpisodeKey(7, 1, 1), info)) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("credits reader never started")
	}
	cancel()
	select {
	case n := <-done:
		if n != 0 {
			t.Fatalf("used %d ranges from a cancelled lookup", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stop waited for local subtitle I/O")
	}
}
