package app

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/pse/bookacquisition"
)

func (a *App) pseBookAcquisitionAPI(w http.ResponseWriter, r *http.Request) {
	ctx, actor, admin := a.ownedActor(r)
	if actor <= 0 || !admin {
		http.Error(w, "administrateur requis", http.StatusForbidden)
		return
	}
	s := &bookacquisition.Service{DB: a.db, Sealer: a.cfg, HTTP: egress.Client(egress.CapMetadata, 30*time.Second)}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	var value any
	var err error
	decode := func(v any) error { return json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(v) }
	switch {
	case r.Method == "GET" && r.URL.Path == "/books/settings":
		value, err = s.Settings(ctx)
	case r.Method == "PUT" && r.URL.Path == "/books/settings":
		var c bookacquisition.Settings
		if err = decode(&c); err == nil {
			err = s.Save(ctx, c)
		}
		if err == nil {
			value, err = s.Settings(ctx)
		}
	case r.Method == "POST" && r.URL.Path == "/books/test":
		err = s.Test(ctx)
		value = map[string]bool{"ok": err == nil}
	case r.Method == "GET" && r.URL.Path == "/books/search":
		value, err = s.Search(ctx, r.URL.Query().Get("q"))
	case r.Method == "GET" && r.URL.Path == "/books/requests":
		value, err = s.Requests(ctx)
	case r.Method == "POST" && r.URL.Path == "/books/requests":
		var body struct {
			Ticket string `json:"ticket"`
		}
		if err = decode(&body); err == nil {
			value, err = s.Submit(ctx, body.Ticket, actor)
		}
	case r.Method == "POST" && r.URL.Path == "/books/refresh":
		err = s.Refresh(ctx)
		if err == nil {
			value, err = s.Requests(ctx)
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		w.WriteHeader(400)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "book_acquisition", "message": err.Error()}})
		return
	}
	_ = json.NewEncoder(w).Encode(value)
}
