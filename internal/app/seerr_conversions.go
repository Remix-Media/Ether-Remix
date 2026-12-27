package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/atomicfile"
	"github.com/braedonsaunders/ether/internal/pse/audiobooktts"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

type seerrConversion struct {
	Job, Revision, Receipt string
}

// Scope acknowledgements to the same Seerr endpoint as the request table.
func conversionPrefix(c requests.Config) string {
	return fmt.Sprintf("%x-", sha256.Sum256([]byte(c.Base)))
}

// Piper has accepted the conversion. If the database is temporarily
// unavailable, keep only the sealed acknowledgement, never the EPUB.
func (a *App) saveSeerrConversion(ctx context.Context, s *requests.Service, c requests.Config, b requests.Audio, job, revision string) {
	b.State = "uncertain"
	save, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if s.MoveAudio(save, c, b, "conversion", job, revision) == nil {
		return
	}
	dir := filepath.Join(a.opts.DataDir, "seerr-conversions")
	name := conversionPrefix(c) + strconv.FormatInt(b.ID, 10)
	raw, _ := json.Marshal(seerrConversion{job, revision, b.Receipt})
	sealed, err := a.cfg.Seal("seerr.conversion/"+name, raw)
	if err != nil || os.MkdirAll(dir, 0700) != nil || atomicfile.Write(filepath.Join(dir, name), []byte(sealed), 0600) != nil {
		a.log.Error("SeerrNG : suivi Piper non enregistré, vérifier la conversion locale", "request", b.ID)
		return
	}
	a.log.Warn("SeerrNG : enregistrement du suivi Piper reporté", "request", b.ID)
}

// Replay only the acknowledgement. Never submit another job or attach it
// to a different transfer, even after a restart or an endpoint change.
func (a *App) restoreSeerrConversions(ctx context.Context, c requests.Config, s *requests.Service) {
	dir := filepath.Join(a.opts.DataDir, "seerr-conversions")
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	prefix := conversionPrefix(c)
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		suffix, ok := strings.CutPrefix(f.Name(), prefix)
		if !ok || !f.Type().IsRegular() {
			continue
		}
		id, err := strconv.ParseInt(suffix, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		path := filepath.Join(dir, f.Name())
		sealed, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		raw, err := a.cfg.Unseal("seerr.conversion/"+f.Name(), string(sealed))
		var ack seerrConversion
		if err != nil || json.Unmarshal(raw, &ack) != nil || !ttsRoute.MatchString("/jobs/"+ack.Job) || len(ack.Job) != 32 {
			continue
		}
		b, err := s.AudioItem(ctx, c, id)
		if err != nil || b.Kind != "ebook" {
			continue
		}
		if b.State == "conversion" && b.Receipt == ack.Job ||
			b.State == "uncertain" && b.Receipt == ack.Receipt && s.MoveAudio(ctx, c, b, "conversion", ack.Job, ack.Revision) == nil {
			_ = os.Remove(path)
		}
	}
}

// Reserve the local job ID before the worker sees the EPUB. A lost response
// leaves enough information for a read-only check, never a second POST.
func (a *App) startSeerrConversion(ctx context.Context, s *requests.Service, c requests.Config, b requests.Audio, worker audiobooktts.Settings, transport http.RoundTripper, revision string, data []byte) {
	voice := revision[strings.LastIndexByte(revision, '/')+1:]
	if !audiobooktts.ValidVoice(voice) || !localSeerrWorker(worker, transport) {
		return
	}
	var key [16]byte
	rand.Read(key[:])
	id := fmt.Sprintf("%x", key)
	pending := "piper/" + id + "/" + revision
	if s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, pending) != nil {
		return
	}
	b.State, b.Revision = "uncertain", pending
	if err := queueSeerrEPUB(ctx, worker, transport, voice, id, data); err == nil {
		a.saveSeerrConversion(ctx, s, c, b, id, revision)
	} else if errors.Is(err, errSeerrWorkerRefused) {
		// In particular, never attach the preexisting job after HTTP 409.
		save, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		_ = s.MoveAudio(save, c, b, "uncertain", b.Receipt, revision)
	}
}

func localSeerrWorker(c audiobooktts.Settings, transport http.RoundTripper) bool {
	return c.Mode == "local" && c.URL == "http://local-worker" && c.Token != "" && transport != nil
}

func (a *App) findSeerrConversions(ctx context.Context, c requests.Config, s *requests.Service) {
	if a.audiobookLocal == nil {
		return
	}
	rows, err := s.AudioList(ctx, c, "uncertain")
	if err != nil {
		return
	}
	for _, row := range rows {
		if row.Kind != "ebook" || !strings.HasPrefix(row.Revision, "piper/") {
			continue
		}
		a.ebookConfigMu.RLock()
		defer a.ebookConfigMu.RUnlock()
		voice := a.localVoice(ctx, a.audioBooks())
		if voice == "" {
			return
		}
		worker, transport, err := a.audiobookLocal.Ensure(ctx)
		if err == nil {
			reconcileSeerrJobs(ctx, c, s, rows, worker, transport, voice)
		}
		return
	}
}

// A single bounded local read covers all pending jobs. The worker lists at
// most 100 jobs. Never guess based on a title, an author or queue order.
func reconcileSeerrJobs(ctx context.Context, c requests.Config, s *requests.Service, rows []requests.Audio, worker audiobooktts.Settings, transport http.RoundTripper, voice string) {
	if !localSeerrWorker(worker, transport) || !audiobooktts.ValidVoice(voice) {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, worker.URL+"/jobs", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+worker.Token)
	client := http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var list []struct{ ID, Engine, Voice string }
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&list) != nil {
		return
	}
	found := make(map[string]bool, len(list))
	for _, j := range list {
		if j.Engine == "piper" && j.Voice == voice {
			found[j.ID] = true
		}
	}
	for _, b := range rows {
		if b.Kind != "ebook" || b.State != "uncertain" {
			continue
		}
		pending, ok := strings.CutPrefix(b.Revision, "piper/")
		if !ok {
			continue
		}
		id, revision, ok := strings.Cut(pending, "/")
		if !ok || len(id) != 32 || !ttsRoute.MatchString("/jobs/"+id) || !found[id] || revision[strings.LastIndexByte(revision, '/')+1:] != voice || requests.Load() != c {
			continue
		}
		_ = s.MoveAudio(ctx, c, b, "conversion", id, revision)
	}
}

var errSeerrWorkerRefused = errors.New("conversion locale refusée")

func queueSeerrEPUB(ctx context.Context, c audiobooktts.Settings, transport http.RoundTripper, voice, id string, data []byte) error {
	invalid := errors.New("conversion locale indisponible")
	if !localSeerrWorker(c, transport) || !audiobooktts.ValidVoice(voice) {
		return invalid
	}
	query := url.Values{"engine": {"piper"}, "voice": {voice}, "remoteConsent": {"false"}, "budget": {"0"}}
	req, err := http.NewRequestWithContext(ctx, "POST", c.URL+"/jobs?"+query.Encode(), bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("X-Remix-Job-ID", id)
	req.Header.Set("Content-Type", "application/epub+zip")
	client := http.Client{Transport: transport, Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return errSeerrWorkerRefused
	}
	var job struct{ ID, Engine, Voice string }
	if resp.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&job) != nil || job.ID != id || job.Engine != "piper" || job.Voice != voice {
		return invalid
	}
	return nil
}
