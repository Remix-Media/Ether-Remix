package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/pse/audiobooktts"
	"github.com/braedonsaunders/ether/internal/pse/bookacquisition"
	"github.com/braedonsaunders/ether/internal/pse/music"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

// Only the owner can select an edition, a personal playlist destination or a
// local voice. No incoming SeerrNG credential can perform those operations.
type audioChoice struct {
	Requester               string
	Stream                  int64
	Release                 *core.Release
	Album                   int64
	Ticket, Revision, Voice string
	Expires                 int64
}

// Only a failed preflight or a definite refusal can return to review.
func bookRetryable(err error) bool {
	if errors.Is(err, core.ErrSubmissionUncertain) {
		return false
	}
	return errors.Is(err, core.ErrNotSubmitted) || errors.Is(err, core.ErrDownloadRefused) ||
		errors.Is(err, debrid.ErrTooLarge) || errors.Is(err, debrid.ErrRateLimited) ||
		errors.Is(err, debrid.ErrStorageFull) || errors.Is(err, debrid.ErrNoProvider) ||
		errors.Is(err, debrid.ErrQuotaExceeded) || errors.Is(err, debrid.ErrAuth)
}

func audioName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

func (a *App) audioBooks() *audiobooktts.Service {
	return &audiobooktts.Service{DB: a.db, Sealer: a.cfg, HTTP: egress.Client(egress.CapMetadata, 30*time.Second)}
}

func (a *App) localVoice(ctx context.Context, s *audiobooktts.Service) string {
	c, err := s.Settings(ctx)
	if err != nil || !c.Enabled || c.Mode != "local" || !audiobooktts.ValidVoice(c.Voice) || a.audiobookLocal == nil {
		return ""
	}
	status := a.audiobookLocal.Status()
	if status.Phase != "ready" || status.Voice != c.Voice {
		return ""
	}
	return c.Voice
}

func (a *App) seerrAudioAdmin(w http.ResponseWriter, r *http.Request, s *requests.Service) {
	ctx, actor, admin := a.ownedActor(r)
	if !admin || actor <= 0 {
		http.Error(w, "administrateur requis", 403)
		return
	}
	c := requests.Load()
	if !c.AudioEnabled() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	fail := func() { http.Error(w, "action indisponible", 409) }
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	if r.Method == "GET" {
		rows, err := s.AudioList(ctx, c, "")
		if err != nil {
			fail()
			return
		}
		send(rows)
		return
	}
	var cmd struct {
		Action, Token  string
		LabelRequester bool
		ID, Viewer     int64
	}
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&cmd) != nil || cmd.ID <= 0 {
		http.Error(w, "requête invalide", 400)
		return
	}
	item, err := s.AudioItem(ctx, c, cmd.ID)
	if err == nil && item.State == "waiting" && cmd.Action == "stop" {
		if s.MoveAudio(ctx, c, item, "cancelled", "", "") != nil {
			fail()
			return
		}
		send(true)
		return
	}
	if err == nil && item.Kind == "audiobook" && item.State == "stream" && cmd.Action == "reopen" {
		if s.MoveAudio(ctx, c, item, "review", "", "") != nil {
			fail()
			return
		}
		send(true)
		return
	}
	if err != nil || item.State != "review" {
		fail()
		return
	}
	name := fmt.Sprintf("seerr.audio/%s/%d/%d", c.Base, item.ID, actor)
	books := &bookacquisition.Service{DB: a.db, Sealer: a.cfg, HTTP: egress.Client(egress.CapMetadata, 30*time.Second)}
	tts := a.audioBooks()
	if cmd.Action == "choices" || item.Kind == "audiobook" && (cmd.Action == "download" || cmd.Action == "torrent") {
		type choice struct{ Label, Token string }
		options := []choice{}
		var viewers []music.Viewer
		var requester string
		add := func(label string, v audioChoice) error {
			v.Expires = time.Now().Add(10 * time.Minute).Unix()
			raw, _ := json.Marshal(v)
			token, err := a.cfg.Seal(name, raw)
			if err == nil {
				options = append(options, choice{label, token})
			}
			return err
		}
		if item.Kind == "audiobook" && a.audiobookChoices(ctx, item, cmd.Action, add) {
			send(map[string]any{"choices": options, "viewers": viewers, "streamFirst": pseenv.StreamFirst(), "incomplete": len(options) == 0})
			return
		}
		switch item.Kind {
		case "music":
			sync := pseRuntimeOf(a).playlistSync(a)
			list, err := sync.Deezer.SearchAlbums(ctx, item.Creator+" "+item.Title, 50, 0)
			if err != nil {
				fail()
				return
			}
			viewers, err = a.pseViewers(ctx)
			if err != nil {
				fail()
				return
			}
			lookup, stop := context.WithTimeout(ctx, 5*time.Second)
			requester = s.AlbumRequester(lookup, c, item)
			stop()
			for _, al := range list {
				if al.ID > 0 && audioName(al.Title, item.Title) && audioName(al.Artist.Name, item.Creator) {
					if add(fmt.Sprintf("%s · %s · #%d", al.Title, al.ReleaseDate, al.ID), audioChoice{Album: al.ID, Requester: requester}) != nil {
						fail()
						return
					}
				}
			}
		case "audiobook":
			list, err := books.Search(ctx, item.Title)
			if err != nil {
				fail()
				return
			}
			for _, b := range list {
				if audioName(b.Title, item.Title) && audioName(b.Author, item.Creator) {
					if add(strings.Join([]string{b.Title, b.Author, b.Narrator, b.ID}, " · "), audioChoice{Ticket: b.Ticket}) != nil {
						fail()
						return
					}
				}
			}
		case "ebook":
			voice := a.localVoice(ctx, tts)
			// Read the local confirmation before any slow indexer query.
			rev, err := tts.EbookConfirmation(ctx)
			if err != nil {
				rev = ""
			}
			var releases []core.Release
			if voice != "" && pseenv.StreamFirst() {
				releases = a.bookReleases(ctx, item, true)
			}
			if addSeerrEPUBChoices(voice, rev, releases, add) != nil || len(options) == 0 {
				fail()
				return
			}
		}
		send(map[string]any{"choices": options, "viewers": viewers, "requester": requester, "streamFirst": pseenv.StreamFirst()})
		return
	}
	if cmd.Action == "dismiss" {
		if s.MoveAudio(ctx, c, item, "cancelled", "", "") != nil {
			fail()
			return
		}
		send(true)
		return
	}
	var opt audioChoice
	raw, err := a.cfg.Unseal(name, cmd.Token)
	if cmd.Action != "confirm" || err != nil || json.Unmarshal(raw, &opt) != nil || opt.Expires <= time.Now().Unix() {
		fail()
		return
	}
	reserve := func() bool { return s.MoveAudio(ctx, c, item, "uncertain", "", "") == nil }
	finish := func(state, receipt, revision string) {
		save, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		item.State = "uncertain"
		if s.MoveAudio(save, c, item, state, receipt, revision) != nil {
			if state == "acquiring" {
				// The recovery poll may have acknowledged the same transfer.
				if row, err := s.AudioItem(save, c, item.ID); err == nil && row.State == state && row.Receipt == receipt {
					send(true)
					return
				}
			}
			fail()
			return
		}
		if state == "review" {
			fail()
			return
		}
		send(true)
	}
	if (opt.Release != nil || opt.Stream > 0) && !pseenv.StreamFirst() {
		fail()
		return
	}
	if opt.Stream > 0 && item.Kind == "audiobook" {
		list, _ := a.bookStreams(ctx, item)
		for _, hit := range list {
			if consoleKindItem(hit).Key == opt.Stream && reserve() {
				finish("stream", fmt.Sprint(opt.Stream), "")
				return
			}
		}
		fail()
		return
	}
	if opt.Release != nil && (item.Kind == "audiobook" || item.Kind == "ebook") {
		if item.Kind == "ebook" && (opt.Voice == "" || opt.Voice != a.localVoice(ctx, tts)) {
			fail()
			return
		}
		// A poll must never reconcile a preflight still in progress.
		if _, active := a.seerrSubmitting.LoadOrStore(item.ID, struct{}{}); active {
			fail()
			return
		}
		defer a.seerrSubmitting.Delete(item.ID)
		// Reserve the row and its recoverable identity in one write.
		prepare := func(pending bookReceipt) error {
			pending.Pending = true
			raw, err := json.Marshal(pending)
			if err != nil {
				return err
			}
			if item.State == "review" {
				err = s.ReserveTransfer(ctx, c, item, pending.Job.SourceKey, string(raw))
			} else {
				err = s.MoveAudio(ctx, c, item, "uncertain", string(raw), "")
			}
			if err != nil {
				return err
			}
			item.State, item.Receipt = "uncertain", string(raw)
			return nil
		}
		receipt, e := a.sendBook(ctx, item, *opt.Release, opt.Voice, prepare)
		if bookRetryable(e) && item.State == "uncertain" {
			finish("review", "", "")
			return
		}
		if e != nil {
			fail()
			return
		}
		raw, _ := json.Marshal(receipt)
		finish("acquiring", string(raw), "")
		return
	}
	switch item.Kind {
	case "music":
		viewers, err := a.pseViewers(ctx)
		known := false
		for _, v := range viewers {
			if v.ID == cmd.Viewer {
				known = true
			}
		}
		if err != nil || !known || opt.Album <= 0 || (cmd.LabelRequester && (opt.Requester == "" || s.AlbumRequester(ctx, c, item) != opt.Requester)) {
			fail()
			return
		}
		sync := pseRuntimeOf(a).playlistSync(a)
		al, tracks, err := sync.Deezer.Album(ctx, opt.Album)
		if err != nil || al.ID != opt.Album || !audioName(al.Title, item.Title) || !audioName(al.Artist.Name, item.Creator) || len(tracks) == 0 || len(tracks) > music.MaxUserTracks || al.Tracks > 0 && al.Tracks != len(tracks) {
			fail()
			return
		}
		for _, track := range tracks {
			if track.ID <= 0 || strings.TrimSpace(track.Title) == "" {
				fail()
				return
			}
		}
		if !reserve() {
			fail()
			return
		}
		prefix := "SeerrNG · "
		if cmd.LabelRequester {
			prefix += opt.Requester + " · "
		}
		p, err := sync.Store.CreatePersonal(ctx, cmd.Viewer, prefix+item.Creator+" - "+item.Title, tracks)
		if err != nil {
			fail()
			return
		}
		finish("playlist", fmt.Sprint(p.ID), "")
	case "audiobook":
		if opt.Ticket == "" || !reserve() {
			fail()
			return
		}
		req, err := books.Submit(ctx, opt.Ticket, actor)
		if err != nil && req.ID == "" {
			// No request was reserved in the acquisition service (e.g. expired ticket).
			finish("review", "", "")
			return
		}
		if err != nil || req.Status == "uncertain" || req.Status == "sending" {
			fail()
			return
		}
		finish("requested", req.ID, "")
	case "ebook":
		a.ebookConfigMu.RLock()
		defer a.ebookConfigMu.RUnlock()
		if !a.ebookSubmitMu.TryLock() {
			fail()
			return
		}
		defer a.ebookSubmitMu.Unlock()
		rev, err := tts.EbookConfirmation(ctx)
		if err != nil || rev != opt.Revision || opt.Voice == "" || opt.Voice != a.localVoice(ctx, tts) || !reserve() {
			fail()
			return
		}
		req, err := tts.RequestEbook(ctx, audiobooktts.EbookTitle{Title: item.Title, Author: item.Creator}, rev)
		if err != nil {
			fail()
			return
		}
		finish("waiting", req.ID, rev+"/"+opt.Voice)
	default:
		fail()
	}
}

// Each worker has a single serial loop and shares the application lifecycle.
func (a *App) seerrAudioLoop(poll func(context.Context, requests.Config, *requests.Service)) func(context.Context) {
	return func(ctx context.Context) {
		for ctx.Err() == nil {
			c := requests.Load()
			if c.AudioEnabled() {
				poll(ctx, c, pseRuntimeOf(a).requests)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(c.Minutes) * time.Minute):
			}
		}
	}
}

// One completed-list read per interval while EPUBs are outstanding. Even
// after a restart the original account, book, author and voice must match.
func (a *App) pollSeerrConversions(ctx context.Context, c requests.Config, s *requests.Service) {
	run, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	a.restoreSeerrConversions(run, c, s)
	a.convertSeerrBook(run, c, s)
}

func (a *App) convertSeerrBook(ctx context.Context, c requests.Config, s *requests.Service) {
	list, err := s.AudioList(ctx, c, "waiting")
	if err != nil || len(list) == 0 {
		return
	}
	a.ebookConfigMu.RLock()
	defer a.ebookConfigMu.RUnlock()
	tts := a.audioBooks()
	voice := a.localVoice(ctx, tts)
	rev, err := tts.EbookConfirmation(ctx)
	if err != nil || voice == "" {
		return
	}
	revision := rev + "/" + voice
	var ready []audiobooktts.EPUB
	for i := len(list) - 1; i >= 0; i-- {
		item := list[i]
		if item.Revision != revision {
			continue
		}
		if ready == nil {
			ready, err = tts.CompletedEPUBs(ctx)
			if err != nil || len(ready) == 0 {
				return
			}
		}
		for _, b := range ready {
			if !sameSeerrBook(item, b, voice) {
				continue
			}
			data, err := tts.DownloadEPUB(ctx, b.ID, rev)
			if err != nil {
				return
			}
			worker, transport, err := a.audiobookLocal.Ensure(ctx)
			if err != nil {
				return
			}
			if current, err := tts.EbookConfirmation(ctx); err != nil || current != rev || voice != a.localVoice(ctx, tts) {
				return
			}
			if s.MoveAudio(ctx, c, item, "uncertain", item.Receipt, revision) != nil {
				return
			}
			job, err := queueSeerrEPUB(ctx, worker, transport, voice, data)
			if err == nil {
				a.saveSeerrConversion(ctx, s, c, item, job, revision)
			}
			return
		}
	}
}

func sameSeerrBook(item requests.Audio, b audiobooktts.EPUB, voice string) bool {
	return item.Kind == "ebook" && item.Receipt == b.ID && item.Revision == b.Revision+"/"+voice && audioName(item.Title, b.Title) && audioName(item.Creator, b.Author)
}

func queueSeerrEPUB(ctx context.Context, c audiobooktts.Settings, transport http.RoundTripper, voice string, data []byte) (string, error) {
	invalid := errors.New("conversion locale indisponible")
	if c.Mode != "local" || c.URL != "http://local-worker" || c.Token == "" || transport == nil || !audiobooktts.ValidVoice(voice) {
		return "", invalid
	}
	query := url.Values{"engine": {"piper"}, "voice": {voice}, "remoteConsent": {"false"}, "budget": {"0"}}
	req, err := http.NewRequestWithContext(ctx, "POST", c.URL+"/jobs?"+query.Encode(), bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/epub+zip")
	client := http.Client{Transport: transport, Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var job struct{ ID string }
	if resp.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&job) != nil || !ttsRoute.MatchString("/jobs/"+job.ID) || len(job.ID) != 32 {
		return "", invalid
	}
	return job.ID, nil
}
