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
	// Older readers accept only valid Job IDs. Never put a rejected ID there.
	Rejected string `json:",omitempty"`
	Conflict bool   `json:",omitempty"`
}

// Scope acknowledgements to the same Seerr endpoint as the request table.
func conversionPrefix(c requests.Config) string {
	return fmt.Sprintf("%x-", sha256.Sum256([]byte(c.Base)))
}

func (a *App) saveSeerrConversion(ctx context.Context, s *requests.Service, c requests.Config, b requests.Audio, job, revision string) {
	a.saveSeerrOutcome(ctx, s, c, b, seerrConversion{Job: job, Revision: revision, Receipt: b.Receipt})
}

func (ack seerrConversion) apply(ctx context.Context, s *requests.Service, c requests.Config, b requests.Audio) error {
	if ack.Conflict {
		// Never attach an existing job or retry a reused ID automatically.
		return s.MoveAudio(ctx, c, b, "uncertain", ack.Receipt, ack.Revision)
	}
	if ack.Rejected != "" {
		return s.MoveAudio(ctx, c, b, "review", "", "")
	}
	return s.MoveAudio(ctx, c, b, "conversion", ack.Job, ack.Revision)
}

func (a *App) conversionPath(c requests.Config, id int64) string {
	return filepath.Join(a.opts.DataDir, "seerr-conversions", conversionPrefix(c)+strconv.FormatInt(id, 10))
}

// Keep a sealed acknowledgement, never the EPUB, if the database cannot
// record an acceptance or a definitive refusal.
func (a *App) saveSeerrOutcome(ctx context.Context, s *requests.Service, c requests.Config, b requests.Audio, ack seerrConversion) {
	b.State = "uncertain"
	save, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if ack.apply(save, s, c, b) == nil {
		return
	}
	path := a.conversionPath(c, b.ID)
	raw, _ := json.Marshal(ack)
	sealed, err := a.cfg.Seal("seerr.conversion/"+filepath.Base(path), raw)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0700) != nil || atomicfile.Write(path, []byte(sealed), 0600) != nil {
		a.log.Error("SeerrNG : suivi Piper non enregistré, vérifier la conversion locale", "request", b.ID)
		return
	}
	a.log.Warn("SeerrNG : enregistrement du suivi Piper reporté", "request", b.ID)
}

// Replay only the acknowledgement. Never submit another job or attach it
// to a different transfer, even after a restart or an endpoint change.
func (a *App) restoreSeerrConversions(ctx context.Context, c requests.Config, s *requests.Service) {
	a.seerrPiperMu.Lock()
	defer a.seerrPiperMu.Unlock()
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
		if err != nil || json.Unmarshal(raw, &ack) != nil {
			continue
		}
		job := ack.Job
		if ack.Rejected != "" {
			if job != "" {
				continue
			}
			job = ack.Rejected
		} else if ack.Conflict {
			continue
		}
		if len(job) != 32 || !ttsRoute.MatchString("/jobs/"+job) {
			continue
		}
		b, err := s.AudioItem(ctx, c, id)
		if err != nil || b.Kind != "ebook" {
			continue
		}
		// Older accepted jobs predate the piper/ intent. A newer attempt
		// can reuse the same source, so require its exact worker ID too.
		matches := b.Revision == "piper/"+job+"/"+ack.Revision || b.Revision == "" && ack.Job != ""
		if b.State != "uncertain" || b.Receipt != ack.Receipt || !matches || ack.apply(ctx, s, c, b) == nil {
			_ = os.Remove(path)
		}
	}
}

// Only the private worker can positively identify an unused reservation.
// A job missing from the list may have been accepted and deleted instead.
func seerrPiperReservation(ctx context.Context, worker audiobooktts.Settings, transport http.RoundTripper, id, method string) bool {
	if !localSeerrWorker(worker, transport) || len(id) != 32 || !ttsRoute.MatchString("/jobs/"+id) {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, method, worker.URL+"/local/reservations/"+id, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+worker.Token)
	client := http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}

// Reserve on the worker before changing the request. An interruption before
// the database update leaves the original request eligible for processing.
func (a *App) startSeerrConversion(ctx context.Context, s *requests.Service, c requests.Config, b requests.Audio, worker audiobooktts.Settings, transport http.RoundTripper, revision string, data []byte) {
	voice := revision[strings.LastIndexByte(revision, '/')+1:]
	if !audiobooktts.ValidVoice(voice) || !localSeerrWorker(worker, transport) {
		return
	}
	// Both the direct import loop and the EbookRequest loop can submit jobs.
	// Reconciliation must not retire an ID while this process is submitting it.
	a.seerrPiperMu.Lock()
	defer a.seerrPiperMu.Unlock()
	var key [16]byte
	rand.Read(key[:])
	id := fmt.Sprintf("%x", key)
	if !seerrPiperReservation(ctx, worker, transport, id, http.MethodPut) {
		return
	}
	pending := "piper/" + id + "/" + revision
	if s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, pending) != nil {
		// Even a lost commit response precedes the upload. The worker
		// retires only unused IDs and accepts a repeated retirement.
		seerrPiperReservation(context.WithoutCancel(ctx), worker, transport, id, http.MethodDelete)
		return
	}
	b.State, b.Revision = "uncertain", pending
	if err := queueSeerrEPUB(ctx, worker, transport, voice, id, data); err == nil {
		a.saveSeerrConversion(ctx, s, c, b, id, revision)
	} else if errors.Is(err, errSeerrWorkerConflict) || errors.Is(err, errSeerrWorkerRefused) {
		conflict := errors.Is(err, errSeerrWorkerConflict)
		a.saveSeerrOutcome(ctx, s, c, b, seerrConversion{Rejected: id, Conflict: conflict, Revision: revision, Receipt: b.Receipt})
		if !conflict {
			seerrPiperReservation(context.WithoutCancel(ctx), worker, transport, id, http.MethodDelete)
		}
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
		a.seerrPiperMu.Lock()
		defer a.seerrPiperMu.Unlock()
		voice := a.localVoice(ctx, a.audioBooks())
		if voice == "" {
			return
		}
		worker, transport, err := a.audiobookLocal.Ensure(ctx)
		if err == nil {
			a.reconcileSeerrJobs(ctx, c, s, rows, worker, transport, voice)
		}
		return
	}
}

// One bounded read covers all accepted jobs. Only a missing ID needs an
// additional check against the worker's durable reservation ledger.
func (a *App) reconcileSeerrJobs(ctx context.Context, c requests.Config, s *requests.Service, rows []requests.Audio, worker audiobooktts.Settings, transport http.RoundTripper, voice string) {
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
	type job struct{ ID, Engine, Voice string }
	var list []job
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&list) != nil {
		return
	}
	found := make(map[string]job, len(list))
	for _, j := range list {
		found[j.ID] = j
	}
	voices := audiobooktts.Models()
	for _, b := range rows {
		if b.Kind != "ebook" || b.State != "uncertain" {
			continue
		}
		pending, ok := strings.CutPrefix(b.Revision, "piper/")
		if !ok {
			continue
		}
		id, revision, ok := strings.Cut(pending, "/")
		submittedVoice := revision[strings.LastIndexByte(revision, '/')+1:]
		_, validVoice := voices[submittedVoice]
		if !ok || len(id) != 32 || !ttsRoute.MatchString("/jobs/"+id) || !validVoice || requests.Load() != c {
			continue
		}
		// A known outcome takes precedence even while its SQL write fails.
		if _, err := os.Lstat(a.conversionPath(c, b.ID)); !os.IsNotExist(err) {
			continue
		}
		// A later settings change cannot alter the voice of an accepted job.
		if j, exists := found[id]; exists {
			if j.Engine == "piper" && j.Voice == submittedVoice {
				_ = s.MoveAudio(ctx, c, b, "conversion", id, revision)
			}
			continue
		}
		// Retirement excludes late arrivals even if the worker accepted the
		// request body but has not finished parsing it. Never replay a job
		// that is unknown, already accepted, or deleted after conversion.
		if submittedVoice != voice || !seerrPiperReservation(ctx, worker, transport, id, http.MethodDelete) || requests.Load() != c {
			continue
		}
		if revision == voice {
			_ = s.MoveAudio(ctx, c, b, "acquiring", b.Receipt, "")
		} else {
			_ = s.MoveAudio(ctx, c, b, "waiting", b.Receipt, revision)
		}
	}
}

var (
	errSeerrWorkerRefused  = errors.New("conversion locale refusée")
	errSeerrWorkerConflict = errors.New("identifiant de conversion déjà utilisé")
)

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
	// Only explicit local worker refusals release the request. Timeouts,
	// throttling and unknown responses retain the ID for reconciliation.
	switch resp.StatusCode {
	case http.StatusConflict:
		return errSeerrWorkerConflict
	case http.StatusBadRequest:
		// The bundled worker reports both capacity limits and invalid EPUBs
		// as 400. Keep the reservation for capacity failures. Reconciliation
		// must retire it before reusing the original transfer or subscription.
		var problem struct{ Detail string }
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
		if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &problem) != nil || strings.TrimSpace(problem.Detail) == "" {
			return invalid
		}
		switch problem.Detail {
		case "100 job limit; clean old jobs", "Storage limit reached; clean completed jobs or increase quota":
			return invalid
		}
		return errSeerrWorkerRefused
	case http.StatusUnauthorized, http.StatusForbidden,
		http.StatusNotFound, http.StatusMethodNotAllowed,
		http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		return errSeerrWorkerRefused
	}
	var job struct{ ID, Engine, Voice string }
	if resp.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&job) != nil || job.ID != id || job.Engine != "piper" || job.Voice != voice {
		return invalid
	}
	return nil
}
