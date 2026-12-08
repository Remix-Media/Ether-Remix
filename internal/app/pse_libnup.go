package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/braedonsaunders/ether/internal/admin"
	"github.com/braedonsaunders/ether/internal/frontend/kit/route"
)

// libnupHandler exposes explicit identities to the console route inventory.
func (a *App) libnupHandler() http.Handler {
	mux := &route.Mux{}
	mux.HandleFunc("GET /{provider}/status", a.libnupAPI)
	mux.HandleFunc("POST /{provider}/protect", a.libnupAPI)
	mux.HandleFunc("POST /{provider}/add-link", a.libnupAPI)
	return mux
}

// Mounted in the authenticated console extensions, with an explicit owner
// check because job snapshots and quotas belong to a private account.
func (a *App) libnupAPI(w http.ResponseWriter, r *http.Request) {
	access, ok := admin.RequestAccess(r.Context())
	if !ok || !access.Owner {
		http.Error(w, "owner required", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store, private")
	path := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(path) != 2 || a.debrid == nil {
		http.NotFound(w, r)
		return
	}
	id, action := path[0], path[1]
	switch {
	case (r.Method == http.MethodGet || r.Method == http.MethodHead) && action == "status":
		jobs, err := a.debrid.LibnupDownloads(r.Context(), id)
		if err != nil {
			writePSEJSON(w, 400, map[string]any{"error": "Libnup account unavailable"})
			return
		}
		user, err := a.debrid.LibnupAccount(r.Context(), id)
		if err != nil {
			writePSEJSON(w, 502, map[string]any{"error": "Libnup account check failed", "jobs": jobs})
			return
		}
		deletions, _ := a.debrid.LibnupDeletions(r.Context(), id)
		writePSEJSON(w, 200, map[string]any{"account": user, "jobs": jobs, "deletions": deletions})
	case r.Method == http.MethodPost && action == "add-link":
		var body struct {
			Link string `json:"link"`
			Name string `json:"name"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		if err := a.debrid.LibnupAddLink(r.Context(), id, body.Link, body.Name); err != nil {
			http.Error(w, "Libnup submission failed", 400)
			return
		}
		writePSEJSON(w, 200, map[string]bool{"ok": true})
	case r.Method == http.MethodPost && action == "protect":
		var body struct {
			Key       string `json:"key"`
			Protected bool   `json:"protected"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || body.Key == "" {
			http.Error(w, "invalid request", 400)
			return
		}
		if err := a.debrid.ProtectLibnup(r.Context(), id, body.Key, body.Protected); err != nil {
			http.Error(w, "job unavailable", 400)
			return
		}
		writePSEJSON(w, 200, map[string]bool{"ok": true})
	default:
		http.NotFound(w, r)
	}
}
