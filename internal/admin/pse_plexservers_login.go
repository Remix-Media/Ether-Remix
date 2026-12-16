package admin

import (
	"context"
	"net/http"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/plexwatch"
)

// psePlexLogins est « Se connecter avec Plex » pour une personne d'un serveur lié.
type psePlexLogins interface {
	StartPlexLogin(ctx context.Context, id, accountID int64) (plexwatch.PMSPlexLogin, error)
	FinishPlexLogin(ctx context.Context, id, accountID, pin int64, code string) (bool, error)
}

func (h *Handler) pseplexLoginRoutes(api func(string, http.HandlerFunc)) {
	logins, ok := h.deps.PlexServers.(psePlexLogins)
	if !ok {
		return
	}
	target := func(w http.ResponseWriter, r *http.Request) (int64, int64, bool) {
		id, ok := pmsPathID(r, "id")
		account, ok2 := pmsPathID(r, "account")
		if !ok || !ok2 {
			h.plexServerError(w, core.ErrNotFound)
			return 0, 0, false
		}
		return id, account, true
	}
	api("POST /api/plex-servers/{id}/accounts/{account}/plex-login", func(w http.ResponseWriter, r *http.Request) {
		id, account, ok := target(w, r)
		if !ok {
			return
		}
		login, err := logins.StartPlexLogin(r.Context(), id, account)
		if err != nil {
			h.plexServerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, login)
	})
	api("POST /api/plex-servers/{id}/accounts/{account}/plex-login/check", func(w http.ResponseWriter, r *http.Request) {
		id, account, ok := target(w, r)
		if !ok {
			return
		}
		var body struct {
			PIN  int64  `json:"pin"`
			Code string `json:"code"`
		}
		if err := decodeJSON(r, &body); err != nil {
			h.plexServerError(w, err)
			return
		}
		done, err := logins.FinishPlexLogin(r.Context(), id, account, body.PIN, body.Code)
		if err != nil {
			h.plexServerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"done": done})
	})
}
