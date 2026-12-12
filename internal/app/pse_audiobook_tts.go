package app

import (
	"encoding/json"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/pse/audiobooktts"
	"io"
	"net/http"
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
	if path == "/settings" {
		if r.Method == "PUT" {
			var c audiobooktts.Settings
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&c) != nil {
				fail(400, "configuration invalide")
				return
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
	if !ttsRoute.MatchString(path) {
		http.NotFound(w, r)
		return
	}
	c, err := s.Connection(ctx)
	if err != nil {
		fail(409, "worker désactivé ou configuration indisponible")
		return
	}
	client := *egress.Client(egress.CapMetadata, 35*time.Second)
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
	body := http.MaxBytesReader(w, r.Body, 25<<20)
	req, err := http.NewRequestWithContext(ctx, r.Method, c.URL+path, body)
	if err != nil {
		fail(400, "requête invalide")
		return
	}
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	if value := r.Header.Get("Range"); value != "" {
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
