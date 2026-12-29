package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/submaker"
	"github.com/braedonsaunders/ether/internal/store"
	"github.com/braedonsaunders/ether/internal/subtitles"
)

func TestWhisperReleaseScope(t *testing.T) {
	r := core.Release{ID: "one", Name: "version"}
	k := core.MovieKey(42)
	if whisperID(k, r) == "" || whisperID(k, r) == whisperID(core.EpisodeKey(42, 1, 1), r) || whisperID(core.ShowKey(42), r) != "" || whisperID(k, core.Release{}) != "" {
		t.Fatal("scope")
	}
	for _, lang := range []string{"fr", "fra", "fre", "fr-CA", "fr_CA", "french", "VFF", "VFQ", "en"} {
		for _, kind := range []string{"audio", "subtitle"} {
			info := core.MediaInfo{Streams: []core.StreamInfo{{Type: kind, Language: lang}}}
			if whisperFrench(&info) != (lang != "en") {
				t.Fatalf("langue %s, piste %s", lang, kind)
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
	before := time.Now()
	var workerStarted time.Time
	err = done.attempt(ctx, ctx, nil, "release", allowed, func(context.Context) error {
		workerStarted = time.Now()
		return errors.New("translation failed")
	})
	if at := done["release"]; err == nil || at.Before(before) || at.After(workerStarted) {
		t.Fatal("ordinary errors must back off from the start of the attempt")
	}
}

func TestWhisperDeadlineDuringEligibilityCheckKeepsCooldown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		done := whisperAttempts{}
		start := time.Now()
		ticks := make(chan time.Time, 1)
		ticks <- start
		checked := false
		err := done.attempt(t.Context(), t.Context(), ticks, "release", func(run context.Context) bool {
			checked = true
			<-run.Done() // Simulate a query cancelled by the worker deadline.
			return false
		}, func(worker context.Context) error {
			<-worker.Done()
			return worker.Err()
		})
		if !checked || !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 4*time.Hour || !done["release"].Equal(start) {
			t.Fatalf("worker timeout lost the start of its cooldown: %v, %v", err, done)
		}
	})
}

func TestWhisperInterruptedInputOnlyBlocksItsGeneration(t *testing.T) {
	first, retire := context.WithCancel(t.Context())
	defer retire()
	next, stop := context.WithCancel(t.Context())
	defer stop()
	interrupted := whisperInterruptedInputs{first.Done(): true}
	interrupted.expire()
	if !interrupted[first.Done()] || interrupted[next.Done()] {
		t.Fatal("only the interrupted generation should be skipped")
	}
	retire()
	interrupted.expire()
	if len(interrupted) != 0 {
		t.Fatal("retained a retired input")
	}
}

func TestWhisperCooldownSurvivesRestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	ctx := t.Context()
	done, err := loadWhisperAttempts(dir, time.Now())
	if err != nil || len(done) != 0 {
		t.Fatal("new cache", err)
	}
	id := whisperID(core.MovieKey(42), core.Release{ID: "one"})
	other := whisperID(core.MovieKey(43), core.Release{ID: "two"})
	allowed := func(context.Context) bool { return true }
	failure := errors.New("translation failed")
	before := time.Now()
	var workerStarted time.Time
	if err := done.attempt(ctx, ctx, nil, id, allowed, func(context.Context) error {
		workerStarted = time.Now()
		return failure
	}); err != failure {
		t.Fatal(err)
	}
	if err := done.attempt(ctx, ctx, nil, other, allowed, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := done.save(dir); err != nil {
		t.Fatal(err)
	}
	at := done[id]
	restarted, err := loadWhisperAttempts(dir, at.Add(6*time.Hour-time.Nanosecond))
	if err != nil || !restarted[id].Equal(at) || !restarted[other].Equal(done[other]) ||
		restarted[id].Before(before) || restarted[id].After(workerStarted) {
		t.Fatal("restart lost an attempt's original start time", err)
	}
	restarted.expire(at.Add(6 * time.Hour))
	if !restarted[id].IsZero() {
		t.Fatal("cooldown did not expire after six hours")
	}
	if reloaded, err := loadWhisperAttempts(dir, done[other].Add(6*time.Hour)); err != nil || len(reloaded) != 0 {
		t.Fatal("restart revived expired attempts", err)
	}
}

func TestWhisperAttemptCacheBounds(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, whisperHistory)
	now := time.Now().UTC()
	id := whisperID(core.MovieKey(42), core.Release{ID: "one"})
	future := whisperID(core.MovieKey(43), core.Release{ID: "two"})
	data, err := json.Marshal(whisperAttempts{id: now, future: now.Add(time.Hour), "../invalid": now})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if done, err := loadWhisperAttempts(dir, now); err != nil || len(done) != 1 || !done[id].Equal(now) {
		t.Fatal("expected only the valid release ID", err)
	}
	for _, invalid := range []string{"null", "{", "{}" + strings.Repeat(" ", whisperHistoryLimit)} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if done, err := loadWhisperAttempts(dir, now); err == nil || done == nil || len(done) != 0 {
			t.Fatal("invalid history must leave a usable empty cache", err)
		}
	}
}

func TestWhisperYieldsToSubmakerRetry(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_WHISPER_FR": "on", "PSE_SUBMAKER": "on", "PSE_SUBMAKER_TARGET": "fr",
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

func TestWhisperAlongsideOtherSubmakerTargets(t *testing.T) {
	settings := map[string]string{"PSE_WHISPER_FR": "on", "PSE_SUBMAKER": "on", "PSE_SUBMAKER_TARGET": "de", "PSE_SUBMAKER_DAILY": "2",
		"PSE_SUBMAKER_MANIFEST": "https://example.invalid/addon/test/manifest.json"}
	defer pseenv.Replace(settings)()
	db := store.OpenTest(t)
	if _, err := db.Exec(`INSERT INTO remix_submaker_scopes(id,value) VALUES(1,'{"global":true}')`); err != nil {
		t.Fatal(err)
	}
	svc := submaker.New(db, nil)
	svc.Close() // No external calls. Complete jobs through the database.
	app := &App{subtitles: subtitles.New(subtitles.Options{CacheDir: t.TempDir()})}
	title := &core.Title{Key: core.MovieKey(42), Type: core.TypeMovie, IDs: core.IDs{TMDB: 42, IMDB: "tt1234567"}}
	rel := core.Release{ID: "one", Name: "Sample.Movie.2025.1080p.WEB-DL"}
	req := pseSubmakerRequest(title)
	const cue = "1\n00:00:00,000 --> 00:00:02,000\n"
	ready := func(language, line string) {
		t.Helper()
		if _, pending := svc.Ensure(t.Context(), req, rel); !pending {
			t.Fatal("no pending job", language)
		}
		if _, err := db.Exec("UPDATE remix_submaker_jobs SET state='ready',srt=? WHERE language=?", cue+line+"\n\n", language); err != nil {
			t.Fatal(err)
		}
	}
	ready("de", "Guten Morgen")
	cache := fstest.MapFS{whisperID(title.Key, rel) + ".srt": &fstest.MapFile{Data: []byte(cue + "Bonjour\n\n")}}
	check := func(wantWhisper bool) {
		t.Helper()
		info := core.MediaInfo{Streams: []core.StreamInfo{{Type: "audio", Language: "en", Index: 2}}}
		app.addReleaseSubtitles(t.Context(), svc, title, rel, &info, cache)
		tracks := info.Streams
		if len(tracks) != 3 || tracks[1].Language != "de" || tracks[2].Language != "fr" || (tracks[2].ProviderTitle == "Whisper") != wantWhisper || tracks[2].Index <= tracks[1].Index {
			t.Fatalf("want German and French (Whisper=%t), got %v", wantWhisper, tracks)
		}
	}
	check(true)
	// A French track from a previous configuration takes priority over Whisper.
	func() {
		french := maps.Clone(settings)
		french["PSE_SUBMAKER_TARGET"] = "fr"
		defer pseenv.Replace(french)()
		ready("fr", "Bonjour à tous")
	}()
	check(false)
	if _, err := db.Exec("UPDATE remix_submaker_jobs SET srt='' WHERE language='fr'"); err != nil {
		t.Fatal(err)
	}
	check(true)
	// Respect the opt-in even if a Whisper file remains cached.
	disabled := maps.Clone(settings)
	disabled["PSE_WHISPER_FR"] = "off"
	defer pseenv.Replace(disabled)()
	var info core.MediaInfo
	app.addReleaseSubtitles(t.Context(), svc, title, rel, &info, cache)
	if len(info.Streams) != 1 || info.Streams[0].Language != "de" {
		t.Fatal("French fallback was disabled", info.Streams)
	}
}
