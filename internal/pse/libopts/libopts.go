// Package libopts porte les réglages Ether-Remix d'une bibliothèque Ether :
// pour l'instant, le choix des titres montrés vis-à-vis des Alkodiques.
// Voir docs/pse/ALKODIQUES.fr.md.
package libopts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// Valeurs de Sources.
const (
	Follow = ""     // suivre le réglage global « uniquement les Alkodiques »
	Alko   = "alko" // uniquement les titres Alkodiques
	All    = "all"  // toutes les sources
)

func init() {
	store.Register("pse_library_options", 1, `
CREATE TABLE pse_library_options (
  library_id INTEGER PRIMARY KEY,
  sources TEXT NOT NULL DEFAULT ''
);`)
}

var (
	mu  sync.Mutex
	cur atomic.Pointer[map[core.LibraryID]string]
)

// Sources renvoie le choix d'une bibliothèque, sans accès à la base.
func Sources(id core.LibraryID) string {
	if m := cur.Load(); m != nil {
		return (*m)[id]
	}
	return Follow
}

// Load lit les réglages enregistrés.
func Load(ctx context.Context, db *sql.DB) error {
	mu.Lock()
	defer mu.Unlock()
	return load(ctx, db)
}

func load(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT library_id, sources FROM pse_library_options`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[core.LibraryID]string{}
	for rows.Next() {
		var id int64
		var sources string
		if err := rows.Scan(&id, &sources); err != nil {
			return err
		}
		m[core.LibraryID(id)] = sources
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cur.Store(&m)
	return nil
}

// Save enregistre le choix d'une bibliothèque ; Follow efface le réglage.
func Save(ctx context.Context, db *sql.DB, id core.LibraryID, sources string) error {
	mu.Lock()
	defer mu.Unlock()
	var err error
	if sources == Follow {
		_, err = db.ExecContext(ctx, `DELETE FROM pse_library_options WHERE library_id=?`, int64(id))
	} else {
		_, err = db.ExecContext(ctx, `INSERT INTO pse_library_options(library_id, sources) VALUES(?, ?)
ON CONFLICT(library_id) DO UPDATE SET sources=excluded.sources`, int64(id), sources)
	}
	if err != nil {
		return err
	}
	return load(ctx, db)
}

// Handler sert GET et PUT /{id}. exists indique si la bibliothèque accepte le
// réglage ; changed est appelé après un enregistrement.
func Handler(db *sql.DB, exists func(context.Context, core.LibraryID) (bool, error), changed func()) http.Handler {
	reply := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, code int, message string) {
		reply(w, code, map[string]string{"error": message})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.ParseInt(strings.Trim(r.URL.Path, "/"), 10, 64)
		id := core.LibraryID(n)
		if err != nil || n <= 0 || core.IsBuiltinLibrary(id) {
			fail(w, http.StatusNotFound, "bibliothèque sans réglage Remix")
			return
		}
		ok, err := exists(r.Context(), id)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !ok {
			fail(w, http.StatusNotFound, "bibliothèque sans réglage Remix")
			return
		}
		switch r.Method {
		case http.MethodGet:
		case http.MethodPut:
			var body struct {
				Sources *string `json:"sources"`
			}
			err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body)
			if err != nil || body.Sources == nil || (*body.Sources != Follow && *body.Sources != Alko && *body.Sources != All) {
				fail(w, http.StatusBadRequest, `sources : "", "alko" ou "all"`)
				return
			}
			if err := Save(r.Context(), db, id, *body.Sources); err != nil {
				if !errors.Is(err, context.Canceled) {
					fail(w, http.StatusInternalServerError, err.Error())
				}
				return
			}
			if changed != nil {
				changed()
			}
		default:
			w.Header().Set("Allow", "GET, PUT")
			fail(w, http.StatusMethodNotAllowed, "méthode non prise en charge")
			return
		}
		reply(w, http.StatusOK, map[string]string{"sources": Sources(id)})
	})
}
