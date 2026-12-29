package app

import (
	"bytes"
	"encoding/json"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/pse/audiobooktts"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var ttsRoute = regexp.MustCompile(`^/(health|preview|jobs|jobs/[a-f0-9]{32}(/(action|voice|export|segments/[0-9]{1,5}))?)$`)

func (a *App) pseAudiobookTTSAPI(w http.ResponseWriter, r *http.Request) {
	ctx, actor, admin := a.ownedActor(r)
	if actor <= 0 || !admin {
		http.Error(w, "administrateur requis", 403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s := &audiobooktts.Service{DB: a.db, Sealer: a.cfg}
	path := strings.TrimPrefix(r.URL.Path, "/audiobook-tts")
	fail := func(status int, message string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "audiobook_tts", "message": message}})
	}
	if (path == "/local" && r.Method == "POST") || (path == "/settings" && r.Method == "PUT") {
		a.audiobookLocalMu.Lock()
		defer a.audiobookLocalMu.Unlock()
	}
	if path == "/local" {
		w.Header().Set("Content-Type", "application/json")
		if a.audiobookLocal == nil {
			fail(503, "moteur local indisponible")
			return
		}
		if r.Method == "POST" {
			var input struct {
				Voice string `json:"voice"`
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil {
				fail(400, "voix invalide")
				return
			}
			if err := a.audiobookLocal.Install(input.Voice); err != nil {
				fail(409, err.Error())
				return
			}
			if err := s.Save(ctx, audiobooktts.Settings{Enabled: true, Mode: "local", Voice: input.Voice}); err != nil {
				a.audiobookLocal.Stop()
				fail(500, "configuration non enregistrée")
				return
			}
			w.WriteHeader(http.StatusAccepted)
		} else if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		_ = json.NewEncoder(w).Encode(a.audiobookLocal.Status())
		return
	}
	if path == "/settings" {
		if r.Method == "PUT" {
			var c audiobooktts.Settings
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&c) != nil {
				fail(400, "configuration invalide")
				return
			}
			if c.Enabled && c.Mode == "local" {
				fail(400, "utilisez Installer et activer Piper")
				return
			}
			if a.audiobookLocal != nil {
				a.audiobookLocal.Stop()
			}
			if err := s.Save(ctx, c); err != nil {
				fail(400, err.Error())
				return
			}
		} else if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		c, err := s.Settings(ctx)
		if err != nil {
			fail(500, "configuration indisponible")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(c)
		return
	}
	if strings.HasPrefix(path, "/ebookrequest/") {
		if path == "/ebookrequest/settings" && r.Method == http.MethodPut {
			if !a.ebookConfigMu.TryLock() {
				fail(409, "EbookRequest en cours d’utilisation, réessayez après la fin de l’opération")
				return
			}
			defer a.ebookConfigMu.Unlock()
		} else {
			a.ebookConfigMu.RLock()
			defer a.ebookConfigMu.RUnlock()
		}
		s.HTTP = egress.Client(egress.CapMetadata, 30*time.Second)
		w.Header().Set("Content-Type", "application/json")
		switch path {
		case "/ebookrequest/settings":
			if r.Method == http.MethodPut {
				var input audiobooktts.EbookSettings
				if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil {
					fail(400, "configuration EbookRequest invalide")
					return
				}
				if err := s.SaveEbook(ctx, input); err != nil {
					fail(400, "URL ou jeton EbookRequest invalide")
					return
				}
			} else if r.Method != http.MethodGet {
				w.WriteHeader(405)
				return
			}
			settings, err := s.EbookSettings(ctx)
			if err != nil {
				fail(500, "configuration indisponible")
				return
			}
			_ = json.NewEncoder(w).Encode(settings)
			return
		case "/ebookrequest/confirmation", "/ebookrequest/requests", "/ebookrequest/search":
			var result any
			var err error
			switch {
			case path == "/ebookrequest/confirmation" && r.Method == http.MethodGet:
				w.Header().Set("Cache-Control", "no-store")
				var revision string
				revision, err = s.EbookConfirmation(ctx)
				result = map[string]string{"revision": revision}
			case path == "/ebookrequest/search" && r.Method == http.MethodGet:
				result, err = s.SearchEbooks(ctx, r.URL.Query().Get("q"))
			case path == "/ebookrequest/requests" && r.Method == http.MethodGet:
				result, err = s.EbookRequests(ctx)
			case path == "/ebookrequest/requests" && r.Method == http.MethodPost:
				var book struct {
					audiobooktts.EbookTitle
					Revision string
				}
				if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&book) != nil {
					fail(400, "titre ou auteur invalide")
					return
				}
				if !a.ebookSubmitMu.TryLock() {
					fail(409, "une demande est déjà en cours, actualisez la liste")
					return
				}
				defer a.ebookSubmitMu.Unlock()
				result, err = s.RequestEbook(ctx, book.EbookTitle, book.Revision)
			default:
				w.WriteHeader(405)
				return
			}
			if err != nil {
				fail(400, err.Error())
				return
			}
			_ = json.NewEncoder(w).Encode(result)
			return
		case "/ebookrequest/books":
			if r.Method != http.MethodGet {
				w.WriteHeader(405)
				return
			}
			books, err := s.CompletedEPUBs(ctx)
			if err != nil {
				fail(400, err.Error())
				return
			}
			_ = json.NewEncoder(w).Encode(books)
			return
		}
	}
	importBook := path == "/ebookrequest/jobs" && r.Method == http.MethodPost
	if !importBook && !ttsRoute.MatchString(path) {
		http.NotFound(w, r)
		return
	}
	c, err := s.Connection(ctx)
	if err != nil {
		fail(409, "worker désactivé ou configuration indisponible")
		return
	}
	if importBook && c.Mode != "local" {
		fail(409, "Piper local requis")
		return
	}
	client := *egress.Client(egress.CapMetadata, 35*time.Second)
	if c.Mode == "local" {
		if a.audiobookLocal == nil {
			fail(503, "moteur local indisponible")
			return
		}
		var transport *http.Transport
		c, transport, err = a.audiobookLocal.Ensure(ctx)
		if err != nil {
			fail(409, err.Error())
			return
		}
		client.Transport = transport
	}
	if strings.HasSuffix(path, "/export") {
		client.Timeout = 31 * time.Minute
	}
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	query := r.URL.Query()
	// Only import parameters can cross the boundary; no forwarded access tokens.
	for key := range query {
		if path != "/jobs" || (key != "engine" && key != "voice" && key != "remoteConsent" && key != "budget") {
			query.Del(key)
		}
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, audiobooktts.MaxEPUBBytes)
	if importBook {
		var input struct{ ID, Voice, Revision string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil || !audiobooktts.ValidVoice(input.Voice) {
			fail(400, "livre ou voix invalide")
			return
		}
		data, err := s.DownloadEPUB(ctx, input.ID, input.Revision)
		if err != nil {
			fail(400, err.Error())
			return
		}
		body = bytes.NewReader(data)
		path = "/jobs"
		query = url.Values{"engine": {"piper"}, "voice": {input.Voice}, "remoteConsent": {"false"}, "budget": {"0"}}
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, c.URL+path, body)
	if err != nil {
		fail(400, "requête invalide")
		return
	}
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	if importBook {
		req.Header.Set("Content-Type", "application/epub+zip")
	} else if value := r.Header.Get("Range"); value != "" {
		req.Header.Set("Range", value)
	}
	resp, err := client.Do(req)
	if err != nil {
		fail(502, "worker inaccessible ou délai dépassé")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		fail(502, "redirection du worker refusée")
		return
	}
	if resp.StatusCode >= 400 {
		// Our worker emits bounded public errors. Do not expose arbitrary upstream bodies.
		var detail struct {
			Detail string `json:"detail"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&detail)
		if len(detail.Detail) > 300 || detail.Detail == "" {
			detail.Detail = "opération refusée par le worker"
		}
		fail(resp.StatusCode, detail.Detail)
		return
	}
	for _, key := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := resp.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	if strings.HasSuffix(path, "/export") && r.Method == "GET" {
		w.Header().Set("Content-Disposition", `attachment; filename="audiobook.m4b"`)
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
