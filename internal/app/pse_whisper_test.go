package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestWhisperReleaseScope(t *testing.T) {
	r := core.Release{ID: "one", Name: "version"}
	k := core.MovieKey(42)
	if whisperID(k, r) == "" || whisperID(k, r) == whisperID(core.EpisodeKey(42, 1, 1), r) || whisperID(core.ShowKey(42), r) != "" || whisperID(k, core.Release{}) != "" {
		t.Fatal("scope")
	}
	for _, lang := range []string{"fr", "fra", "fre", "fr-CA", "fr_CA", "french", "en"} {
		for _, kind := range []string{"audio", "subtitle"} {
			info := core.MediaInfo{Streams: []core.StreamInfo{{Type: kind, Language: lang}}}
			if whisperFrench(&info) != (lang != "en") {
				t.Fatal("language")
			}
		}
	}
}

func TestWhisperPlaybackEvidence(t *testing.T) {
	now := time.Now()
	s := core.PlaySession{StartedAt: now.Add(-80 * time.Second), LastActive: now.Add(-79 * time.Second), Liveness: core.SessionLivenessPlaying, BytesServed: 2048}
	if whisperPlaying(&s, now) {
		t.Fatal("range probe")
	}
	s.BytesServed = 4 << 20
	if whisperPlaying(&s, now) {
		t.Fatal("stale transfer")
	}
	s.LastActive = now
	if !whisperPlaying(&s, now) {
		t.Fatal("ongoing client without timeline")
	}
	s.BytesServed = 2048
	if whisperPlaying(&s, now) {
		t.Fatal("short range with keepalive")
	}
	offset := int64(80000)
	s.ViewOffset = &offset
	s.BytesServed = 4 << 20
	if whisperPlaying(&s, now) {
		t.Fatal("seek without progress")
	}
	s.Watched = time.Minute
	if !whisperPlaying(&s, now) {
		t.Fatal("watched")
	}
	s.Liveness = core.SessionLivenessPaused
	if whisperPlaying(&s, now) {
		t.Fatal("paused")
	}
}

func TestWhisperStopsWhenScopeChanges(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ticks := make(chan time.Time, 2)
	ticks <- time.Now()
	ticks <- time.Now()
	checks := 0
	err := watchWhisper(ctx, ticks, func() bool {
		checks++
		return checks == 1
	}, func(worker context.Context) error {
		<-worker.Done()
		return worker.Err()
	})
	if !errors.Is(err, context.Canceled) || checks != 2 || ctx.Err() != nil {
		t.Fatalf("scope changes did not stop the worker: %d checks, %v", checks, err)
	}
}
