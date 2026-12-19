package admin

import (
	"context"
	"errors"
	"github.com/braedonsaunders/ether/internal/plexwatch"
	"net/http"
)

type historyRepairer interface {
	RepairHistory(context.Context, int64, int64, plexwatch.RepairRequest) ([]plexwatch.RepairItem, error)
}

func (h *Handler) pseRepairHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if access, ok := RequestAccess(r.Context()); !ok || !access.Owner {
		writeError(w, 403, "owner_required", "owner required")
		return
	}
	srv, ok := h.deps.PlexServers.(historyRepairer)
	id, valid := pmsPathID(r, "id")
	account, mapped := pmsPathID(r, "account")
	var req plexwatch.RepairRequest
	if !ok || !valid || !mapped || decodeJSON(r, &req) != nil || req.User <= 0 {
		writeError(w, 400, "invalid", "invalid review request")
		return
	}
	items, err := srv.RepairHistory(r.Context(), id, account, req)
	switch {
	case errors.Is(err, plexwatch.ErrRepairBusy):
		writeError(w, 409, "sync_active", "pause viewer sync and retry")
	case errors.Is(err, plexwatch.ErrRepairChanged):
		writeError(w, 409, "review_again", "check mapping and review again")
	case err != nil:
		writeError(w, 500, "repair_failed", "history check or transaction failed")
	default:
		writeJSON(w, http.StatusOK, items)
	}
}
