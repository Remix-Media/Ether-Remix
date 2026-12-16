package admin

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// PSEMarkWatchedFunc marque des titres comme vus pour un spectateur et renvoie
// le nombre de titres modifiés.
type PSEMarkWatchedFunc func(ctx context.Context, userID int64, items map[core.RatingKey]time.Time) (int, error)

// handlePSEMarkWatched permet au propriétaire de reporter son historique sur
// un autre profil (par exemple un profil enfant). Rien n'est envoyé aux
// comptes externes du spectateur.
func (h *Handler) handlePSEMarkWatched(w http.ResponseWriter, r *http.Request) {
	if access, _ := RequestAccess(r.Context()); !access.Owner {
		writeError(w, http.StatusForbidden, "owner_required", "sign in with the owner account")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 || h.deps.PSEMarkWatched == nil {
		writeError(w, http.StatusNotFound, "not_found", "viewer not found")
		return
	}
	var body struct {
		Items []struct {
			Key string `json:"key"`
			At  int64  `json:"at"`
		} `json:"items"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "validation", err.Error())
		return
	}
	items := make(map[core.RatingKey]time.Time, len(body.Items))
	for _, it := range body.Items {
		key, err := core.ParseRatingKey(it.Key)
		if err != nil || it.At <= 0 {
			writeError(w, http.StatusBadRequest, "validation", "invalid item "+strconv.Quote(it.Key))
			return
		}
		items[key] = time.Unix(it.At, 0)
	}
	n, err := h.deps.PSEMarkWatched(r.Context(), id, items)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"marked": n})
}
