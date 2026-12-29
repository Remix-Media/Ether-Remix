package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/atomicfile"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/submaker"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

// This optional local helper consumes only the loopback source of an open
// video. Never use an indexer or a provider URL for transcription.
func whisperID(key core.RatingKey, rel core.Release) string {
	if rel.ID == "" || key.Kind() != core.KindMovie && key.Kind() != core.KindEpisode {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s\x00%d", key, rel.ID, rel.Name, rel.Size))))
}
func whisperFrench(info *core.MediaInfo) bool {
	for _, s := range info.Streams {
		if s.Type != "subtitle" && s.Type != "audio" {
			continue
		}
		if releaseparse.LanguageMatch(s.Language, "fr") == releaseparse.LanguageExactMatch {
			return true
		}
	}
	return false
}

const whisperDir = "/config/whisper-fr"

func whisperEnabled() bool {
	return pseenv.Get("PSE_WHISPER_FR") == "on" && submaker.Load().Enabled
}

// A cached subtitle for another language must not hide a French track.
func (a *App) addReleaseSubtitles(ctx context.Context, service *submaker.Service, t *core.Title, r core.Release, info *core.MediaInfo, cache fs.FS) {
	if service == nil {
		return
	}
	add := func(track core.StreamInfo, err error) bool {
		if err != nil {
			return false
		}
		for _, st := range info.Streams {
			if st.Index >= track.Index {
				track.Index = st.Index + 1
			}
		}
		info.Streams = append(info.Streams, track)
		return true
	}
	req := pseSubmakerRequest(t)
	if p := service.Cached(req, r); p != nil {
		add(a.subtitles.StoreExternal(t, p.Language, p.Release, []byte(p.SRT), p.Translated))
	} else {
		service.Ensure(ctx, req, r)
	}
	if !whisperEnabled() || info.UnmappedEpisodeTimeline || whisperFrench(info) || !service.Allowed(ctx, req) {
		return
	}
	if p := service.CachedFrenchFallback(ctx, req, r); p != nil {
		// An unreadable SubMaker file must not hide a usable local track.
		if add(a.subtitles.StoreExternal(t, p.Language, p.Release, []byte(p.SRT), p.Translated)) {
			return
		}
	}
	id := whisperID(t.Key, r)
	if id == "" {
		return
	}
	f, err := fs.Stat(cache, id+".srt")
	if err != nil || !f.Mode().IsRegular() || f.Size() > 2_000_000 {
		return
	}
	raw, err := fs.ReadFile(cache, id+".srt")
	if err != nil {
		return
	}
	track, err := a.subtitles.StoreExternal(t, "fr", r.Name, raw, true)
	track.Title = "Français (Whisper, traduction automatique)"
	track.ProviderTitle = "Whisper"
	add(track, err)
}

// A short range probe can leave a session marked playing for a minute.
// Prefer reported playback progress. For clients without a timeline, also
// require recent transfer activity well beyond the probe window.
func whisperPlaying(s *core.PlaySession, now time.Time) bool {
	if s == nil || s.PreparedOnly || s.LiveChannel != nil || s.Liveness != core.SessionLivenessPlaying ||
		s.StartedAt.IsZero() || now.Sub(s.StartedAt) < time.Minute || s.BytesServed <= 0 {
		return false
	}
	if s.ViewOffset != nil || s.Watched > 0 {
		return s.Watched >= time.Minute
	}
	return s.BytesServed >= 1<<20 && now.Sub(s.LastActive) <= 20*time.Second && s.LastActive.Sub(s.StartedAt) >= time.Minute
}

func (a *App) whisperLoop(ctx context.Context) {
	if pseenv.Get("PSE_WHISPER_FR") != "on" {
		return
	}
	timer := time.NewTicker(20 * time.Second)
	defer timer.Stop()
	done, err := loadWhisperAttempts(whisperDir, time.Now())
	if err != nil {
		a.log.Warn("Whisper FR: historique des tentatives illisible")
	}
	interrupted := whisperInterruptedInputs{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if !whisperEnabled() || a.playback == nil {
			continue
		}
		done.expire(time.Now())
		interrupted.expire()
		for _, candidate := range a.playback.Sessions() {
			if !whisperPlaying(candidate, time.Now()) {
				continue
			}
			s, url, sourceCtx := a.playback.TranscriptionInput(candidate.ID)
			if !whisperPlaying(s, time.Now()) || s.Resolution == nil || whisperFrench(&s.Info) || s.Info.UnmappedEpisodeTimeline {
				continue
			}
			r := s.Resolution.Release
			id := whisperID(s.Key, r)
			if id == "" || !done[id].IsZero() || interrupted[sourceCtx.Done()] {
				continue
			}
			if _, err := os.Stat(filepath.Join(whisperDir, id+".srt")); !os.IsNotExist(err) {
				continue
			}
			if !strings.HasPrefix(url, "http://127.0.0.1:") {
				continue
			}
			t, err := a.catalog.Get(ctx, s.Key)
			if err != nil || t == nil {
				continue
			}
			req := pseSubmakerRequest(t)
			allowed := whisperEligibility(a.pseSubmaker(), req, r)
			if sourceCtx.Err() != nil || !allowed(ctx) {
				continue
			}
			err = done.attempt(ctx, sourceCtx, timer.C, id, allowed, func(worker context.Context) error {
				return runWhisper(worker, id, url)
			})
			if !done[id].IsZero() && done.save(whisperDir) != nil {
				a.log.Warn("Whisper FR: délai de nouvelle tentative conservé en mémoire seulement")
			}
			if errors.Is(err, errWhisperInterrupted) {
				interrupted[sourceCtx.Done()] = true
				a.log.Warn("Whisper FR: lecture de la source interrompue, reprise à la prochaine lecture")
			} else if err != nil {
				a.log.Warn("Whisper FR: transcription interrompue, aucun sous-titre incomplet publié")
			} else {
				a.log.Info("Whisper FR: sous-titres disponibles à la prochaine ouverture")
			}
			break
		}
	}
}

type whisperAttempts map[string]time.Time

// Do not retry a broken input every 20 seconds. A new playback or source
// generation has its own cancellation channel, even for the same file.
type whisperInterruptedInputs map[<-chan struct{}]bool

func (inputs whisperInterruptedInputs) expire() {
	for retired := range inputs {
		select {
		case <-retired:
			delete(inputs, retired)
		default:
		}
	}
}

var errWhisperInterrupted = errors.New("whisper: input interrupted")

const (
	whisperCooldown = 6 * time.Hour
	whisperHistory  = ".attempts.json"
	// One serial attempt per 20s tick is about 1,080 entries in six
	// hours. Store only SHA-256 IDs and UTC start timestamps.
	whisperHistoryLimit = 128 << 10
)

func (done whisperAttempts) expire(now time.Time) {
	for id, at := range done {
		if at.After(now) || now.Sub(at) >= whisperCooldown {
			delete(done, id)
		}
	}
}

func loadWhisperAttempts(dir string, now time.Time) (whisperAttempts, error) {
	path := filepath.Join(dir, whisperHistory)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return whisperAttempts{}, nil
	}
	if err != nil {
		return whisperAttempts{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > whisperHistoryLimit {
		return whisperAttempts{}, fs.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return whisperAttempts{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, whisperHistoryLimit+1))
	if err != nil {
		return whisperAttempts{}, err
	}
	var done whisperAttempts
	if len(raw) > whisperHistoryLimit || json.Unmarshal(raw, &done) != nil || done == nil {
		return whisperAttempts{}, fs.ErrInvalid
	}
	for id := range done {
		if _, err := hex.DecodeString(id); err != nil || len(id) != 2*sha256.Size {
			delete(done, id)
		}
	}
	done.expire(now)
	return done, nil
}

func (done whisperAttempts) save(dir string) error {
	done.expire(time.Now())
	raw, err := json.Marshal(done)
	if err != nil {
		return err
	}
	if len(raw) > whisperHistoryLimit {
		return fs.ErrInvalid
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, whisperHistory), raw, 0600)
}

func whisperEligibility(svc *submaker.Service, req core.SearchRequest, rel core.Release) func(context.Context) bool {
	return func(ctx context.Context) bool {
		return whisperEnabled() && svc != nil && svc.AllowFrenchFallback(ctx, req, rel)
	}
}

// The six-hour limit is between attempt starts, including processing time.
// Record the start only after the outcome is known so retiring a source,
// revoking eligibility or stopping Remix permits immediate resumption.
func (done whisperAttempts) attempt(ctx, source context.Context, ticks <-chan time.Time, id string, allowed func(context.Context) bool, worker func(context.Context) error) error {
	started := time.Now().UTC()
	run, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()
	stop := context.AfterFunc(source, cancel)
	defer stop()
	revoked := false
	err := watchWhisper(run, ticks, func() bool {
		ok := allowed(run)
		// Expiring the worker also cancels the authorization query.
		// That failure is a timeout, not a change of scope.
		revoked = !ok && run.Err() != context.DeadlineExceeded
		return ok
	}, worker)
	if err != nil {
		if ctx.Err() != nil || source.Err() != nil || revoked {
			return err
		}
		// Only captions.py's explicit HTTP interruption may waive the
		// cooldown while playback is still active. A timeout takes priority.
		var exit *exec.ExitError
		if run.Err() == nil && errors.As(err, &exit) && exit.ExitCode() == 75 {
			return errWhisperInterrupted
		}
	}
	done[id] = started
	return err
}

// A long film can take hours to process. Stop sending new dialogue if the
// owner disables the worker or revokes the title while it is running.
func watchWhisper(ctx context.Context, ticks <-chan time.Time, allowed func() bool, run func(context.Context) error) error {
	worker, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- run(worker) }()
	for {
		select {
		case err := <-finished:
			return err
		case <-ctx.Done():
			return <-finished
		case <-ticks:
			if !allowed() {
				cancel()
				return <-finished
			}
		}
	}
}

func runWhisper(ctx context.Context, id, url string) error {
	cache := whisperDir
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(cache, ".work-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	data, _ := json.Marshal(map[string]string{"id": id, "url": url, "work": tmp})
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-I", "/opt/remix-whisper/voice/captions.py")
	whisperProcessGroup(cmd)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}
