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

// pseServerLogins est « Se connecter avec Plex » pour ajouter ou renouveler un serveur.
type pseServerLogins interface {
	StartServerLogin(ctx context.Context) (plexwatch.PMSPlexLogin, error)
	CheckServerLogin(ctx context.Context, pin int64, code string) (plexwatch.PMSServerLogin, error)
	ServerLoginToken(ctx context.Context, session, machineID, baseURL string) (string, error)
}

// pseServerToken remplace le jeton saisi par celui de la connexion Plex.
func (h *Handler) pseServerToken(ctx context.Context, body *plexServerBody) error {
	if body.Login == "" {
		return nil
	}
	logins, ok := h.deps.PlexServers.(pseServerLogins)
	if !ok {
		return plexwatch.ErrPMSInvalid
	}
	token, err := logins.ServerLoginToken(ctx, body.Login, body.MachineID, body.URL)
	if err != nil {
		return err
	}
	body.Token = token
	return nil
}

func (h *Handler) pseServerLoginRoutes(api func(string, http.HandlerFunc)) {
	logins, ok := h.deps.PlexServers.(pseServerLogins)
	if !ok {
		return
	}
	api("POST /api/plex-servers/plex-login", func(w http.ResponseWriter, r *http.Request) {
		login, err := logins.StartServerLogin(r.Context())
		if err != nil {
			h.plexServerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, login)
	})
	api("POST /api/plex-servers/plex-login/check", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			PIN  int64  `json:"pin"`
			Code string `json:"code"`
		}
		if err := decodeJSON(r, &body); err != nil {
			h.plexServerError(w, err)
			return
		}
		state, err := logins.CheckServerLogin(r.Context(), body.PIN, body.Code)
		if err != nil {
			h.plexServerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, state)
	})
}

func (h *Handler) pseplexLoginRoutes(api func(string, http.HandlerFunc)) {
	h.pseServerLoginRoutes(api)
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
