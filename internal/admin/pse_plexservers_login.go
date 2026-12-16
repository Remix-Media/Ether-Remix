package admin

import (
	"context"
	"net/http"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/plexwatch"
)

// psePlexLogins est « Se connecter avec Plex » pour les serveurs Plex liés :
// par personne, et pour ajouter ou renouveler un serveur. Aucune méthode ne
// rend de jeton.
type psePlexLogins interface {
	StartPlexLogin(ctx context.Context, id, accountID int64) (plexwatch.PMSPlexLogin, error)
	FinishPlexLogin(ctx context.Context, id, accountID int64, login string) (bool, error)
	StartServerLogin(ctx context.Context) (plexwatch.PMSPlexLogin, error)
	CheckServerLogin(ctx context.Context, login string) (plexwatch.PMSServerLogin, error)
	AddFromLogin(ctx context.Context, session, machineID, name, baseURL string) (plexwatch.PMSServer, error)
	UpdateFromLogin(ctx context.Context, id int64, session, machineID, name, baseURL string) (plexwatch.PMSServer, error)
}

// pseSignedIn refuse l'accès sans compte admis pendant la configuration initiale.
func pseSignedIn(w http.ResponseWriter, r *http.Request) bool {
	if access, ok := RequestAccess(r.Context()); ok && (access.Owner || access.Admins) {
		return true
	}
	writeError(w, http.StatusForbidden, "owner_required", "sign in as an administrator to connect with Plex")
	return false
}

// pseSaveFromLogin traite un ajout (id 0) ou une modification faits avec une
// connexion Plex, et dit si la requête en était une.
func (h *Handler) pseSaveFromLogin(w http.ResponseWriter, r *http.Request, id int64, body plexServerBody) bool {
	if body.Login == "" {
		return false
	}
	if !pseSignedIn(w, r) {
		return true
	}
	logins, ok := h.deps.PlexServers.(psePlexLogins)
	if !ok {
		h.plexServerError(w, plexwatch.ErrPMSInvalid)
		return true
	}
	var srv plexwatch.PMSServer
	var err error
	if id == 0 {
		srv, err = logins.AddFromLogin(r.Context(), body.Login, body.MachineID, body.Name, body.URL)
	} else {
		srv, err = logins.UpdateFromLogin(r.Context(), id, body.Login, body.MachineID, body.Name, body.URL)
	}
	if err != nil {
		h.plexServerError(w, err)
		return true
	}
	writeJSON(w, http.StatusOK, srv)
	return true
}

func (h *Handler) pseplexLoginRoutes(api func(string, http.HandlerFunc)) {
	logins, ok := h.deps.PlexServers.(psePlexLogins)
	if !ok {
		return
	}
	handle := func(fn func(r *http.Request, login string) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !pseSignedIn(w, r) {
				return
			}
			var body struct {
				Login string `json:"login"`
			}
			if err := decodeJSON(r, &body); err != nil {
				h.plexServerError(w, err)
				return
			}
			out, err := fn(r, body.Login)
			if err != nil {
				h.plexServerError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, out)
		}
	}
	person := func(r *http.Request) (int64, int64, error) {
		id, ok := pmsPathID(r, "id")
		account, ok2 := pmsPathID(r, "account")
		if !ok || !ok2 {
			return 0, 0, core.ErrNotFound
		}
		return id, account, nil
	}
	api("POST /api/plex-servers/plex-login", handle(func(r *http.Request, _ string) (any, error) {
		return logins.StartServerLogin(r.Context())
	}))
	api("POST /api/plex-servers/plex-login/check", handle(func(r *http.Request, login string) (any, error) {
		return logins.CheckServerLogin(r.Context(), login)
	}))
	api("POST /api/plex-servers/{id}/accounts/{account}/plex-login", handle(func(r *http.Request, _ string) (any, error) {
		id, account, err := person(r)
		if err != nil {
			return nil, err
		}
		return logins.StartPlexLogin(r.Context(), id, account)
	}))
	api("POST /api/plex-servers/{id}/accounts/{account}/plex-login/check", handle(func(r *http.Request, login string) (any, error) {
		id, account, err := person(r)
		if err != nil {
			return nil, err
		}
		done, err := logins.FinishPlexLogin(r.Context(), id, account, login)
		return map[string]bool{"done": done}, err
	}))
}
