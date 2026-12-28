package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/submaker"
	"github.com/braedonsaunders/ether/internal/store"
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

func TestWhisperSourceRetirementAllowsImmediateRetry(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	source, retire := context.WithCancel(ctx)
	defer retire()
	done := whisperAttempts{}
	allowed := func(context.Context) bool { return true }
	err := done.attempt(ctx, source, nil, "release", allowed, func(worker context.Context) error {
		retire()
		<-worker.Done()
		return errors.New("signal: killed")
	})
	if err == nil || !done["release"].IsZero() || ctx.Err() != nil {
		t.Fatal("source cancellation imposed a cooldown", err)
	}
	err = done.attempt(ctx, ctx, nil, "release", allowed, func(context.Context) error {
		return errors.New("translation failed")
	})
	if err == nil || done["release"].IsZero() {
		t.Fatal("ordinary errors must still back off")
	}
}

func TestWhisperYieldsToSubmakerRetry(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_WHISPER_FR": "on", "PSE_SUBMAKER": "on",
		"PSE_SUBMAKER_MANIFEST": "https://example.invalid/addon/test/manifest.json"})()
	db := store.OpenTest(t)
	if _, err := db.Exec(`INSERT INTO remix_submaker_scopes(id,value) VALUES(1,'{"global":true}')`); err != nil {
		t.Fatal(err)
	}
	svc := submaker.New(db, nil)
	svc.Close() // Keep the queued job local and advance its states explicitly.
	req := core.SearchRequest{Type: core.TypeMovie, IDs: core.IDs{TMDB: 42, IMDB: "tt1234567"}}
	rel := core.Release{ID: "one", Name: "Sample.Movie.2025.1080p.WEB-DL"}
	if _, pending := svc.Ensure(t.Context(), req, rel); !pending {
		t.Fatal("missing test job")
	}
	allowed := whisperEligibility(svc, req, rel)
	for _, state := range []string{"queued", "running", "ready"} {
		t.Run(state, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			if _, err := db.Exec("UPDATE remix_submaker_jobs SET state='failed'"); err != nil || !allowed(ctx) {
				t.Fatal("failed job should allow fallback", err)
			}
			ticks := make(chan time.Time, 1)
			done := whisperAttempts{}
			err := done.attempt(ctx, ctx, ticks, "one", allowed, func(worker context.Context) error {
				if _, err := db.Exec("UPDATE remix_submaker_jobs SET state=?", state); err != nil {
					return err
				}
				ticks <- time.Now()
				<-worker.Done()
				return worker.Err()
			})
			if !errors.Is(err, context.Canceled) || ctx.Err() != nil || !done["one"].IsZero() {
				t.Fatal("SubMaker retry did not interrupt Whisper", err)
			}
		})
	}
}
