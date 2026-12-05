// Package libopts porte les réglages Ether-Remix d'une bibliothèque Ether :
// le choix des titres montrés vis-à-vis des Alkodiques et « toutes langues ».
// Voir docs/pse/ALKODIQUES.fr.md.
package libopts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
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

// MaxLangTitles borne une bibliothèque « toutes langues » : chacun de ses
// titres devient une exception de langue, cherchée en priorité par l'indexeur.
const MaxLangTitles = 20000

// Options sont les réglages d'une bibliothèque.
type Options struct {
	Sources      string `json:"sources"`
	AllLanguages bool   `json:"allLanguages"`
	// IndexingOff : l'indexeur ne cherche plus les titres de la
	// bibliothèque ; n'existe qu'avec « toutes langues ».
	IndexingOff bool `json:"indexingOff"`
}

const schemaV1 = `
CREATE TABLE pse_library_options (
  library_id INTEGER PRIMARY KEY,
  sources TEXT NOT NULL DEFAULT '',
  all_languages INTEGER NOT NULL DEFAULT 0
);`

const schemaV2 = `ALTER TABLE pse_library_options ADD COLUMN indexing_off INTEGER NOT NULL DEFAULT 0;`

func init() {
	store.Register("pse_library_options", 1, schemaV1)
	store.Register("pse_library_options", 2, schemaV2)
}

var (
	mu  sync.Mutex
	cur atomic.Pointer[map[core.LibraryID]Options]
)

// Get renvoie les réglages d'une bibliothèque, sans accès à la base.
func Get(id core.LibraryID) Options {
	if m := cur.Load(); m != nil {
		return (*m)[id]
	}
	return Options{}
}

// Sources renvoie le choix de sources d'une bibliothèque.
func Sources(id core.LibraryID) string { return Get(id).Sources }

// AllLanguages indique si la bibliothèque montre aussi les titres sans VF.
func AllLanguages(id core.LibraryID) bool { return Get(id).AllLanguages }

// IndexingOffLibraries liste les bibliothèques dont la recherche est coupée.
func IndexingOffLibraries() []core.LibraryID {
	var out []core.LibraryID
	for _, id := range LangLibraries() {
		if Get(id).IndexingOff {
			out = append(out, id)
		}
	}
	return out
}

// LangLibraries liste les bibliothèques « toutes langues ».
func LangLibraries() []core.LibraryID {
	var out []core.LibraryID
	if m := cur.Load(); m != nil {
		for id, o := range *m {
			if o.AllLanguages {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Load lit les réglages enregistrés.
func Load(ctx context.Context, db *sql.DB) error {
	mu.Lock()
	defer mu.Unlock()
	return load(ctx, db)
}

func load(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT library_id, sources, all_languages, indexing_off FROM pse_library_options`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[core.LibraryID]Options{}
	for rows.Next() {
		var id int64
		var o Options
		if err := rows.Scan(&id, &o.Sources, &o.AllLanguages, &o.IndexingOff); err != nil {
			return err
		}
		m[core.LibraryID(id)] = o
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cur.Store(&m)
	return nil
}

// Save enregistre les réglages d'une bibliothèque ; des réglages vides les
// effacent.
func Save(ctx context.Context, db *sql.DB, id core.LibraryID, o Options) error {
	mu.Lock()
	defer mu.Unlock()
	var err error
	if o == (Options{}) {
		_, err = db.ExecContext(ctx, `DELETE FROM pse_library_options WHERE library_id=?`, int64(id))
	} else {
		_, err = db.ExecContext(ctx, `INSERT INTO pse_library_options(library_id, sources, all_languages, indexing_off) VALUES(?, ?, ?, ?)
ON CONFLICT(library_id) DO UPDATE SET sources=excluded.sources, all_languages=excluded.all_languages, indexing_off=excluded.indexing_off`, int64(id), o.Sources, o.AllLanguages, o.IndexingOff)
	}
	if err != nil {
		return err
	}
	return load(ctx, db)
}

// Indexer décrit la recherche automatique de releases, pour expliquer ce
// qu'implique « toutes langues ».
type Indexer struct {
	Enabled bool `json:"enabled"`
	// Daily : requêtes par jour et par source.
	Daily int `json:"daily"`
}

// Deps relie les réglages à l'application. Changed est facultatif.
type Deps struct {
	DB *sql.DB
	// Exists indique si la bibliothèque accepte les réglages.
	Exists func(context.Context, core.LibraryID) (bool, error)
	// Count compte les titres de la bibliothèque avec ce choix de sources,
	// quelle que soit leur langue.
	Count   func(context.Context, core.LibraryID, string) (int, error)
	Indexer func() Indexer
	Changed func()
}

type state struct {
	Options
	// Count n'est rempli que si « toutes langues » est actif ou sur demande
	// (?count=1) ; au-delà de la limite, ce n'est qu'un minimum.
	Count   *int    `json:"count,omitempty"`
	Limit   int     `json:"limit"`
	Indexer Indexer `json:"indexer"`
}

// Handler sert GET et PUT /{id}. Un champ absent d'un PUT reste inchangé.
func Handler(d Deps) http.Handler {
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
		ok, err := d.Exists(r.Context(), id)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !ok {
			fail(w, http.StatusNotFound, "bibliothèque sans réglage Remix")
			return
		}
		o := Get(id)
		switch r.Method {
		case http.MethodGet:
		case http.MethodPut:
			var body struct {
				Sources      *string `json:"sources"`
				AllLanguages *bool   `json:"allLanguages"`
				IndexingOff  *bool   `json:"indexingOff"`
			}
			err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body)
			if err != nil || body.Sources == nil && body.AllLanguages == nil && body.IndexingOff == nil ||
				body.Sources != nil && *body.Sources != Follow && *body.Sources != Alko && *body.Sources != All {
				fail(w, http.StatusBadRequest, `sources : "", "alko" ou "all" ; allLanguages, indexingOff : booléens`)
				return
			}
			if body.Sources != nil {
				o.Sources = *body.Sources
			}
			enable := body.AllLanguages != nil && *body.AllLanguages && !o.AllLanguages
			if body.AllLanguages != nil {
				o.AllLanguages = *body.AllLanguages
			}
			if body.IndexingOff != nil {
				o.IndexingOff = *body.IndexingOff
			}
			o.IndexingOff = o.IndexingOff && o.AllLanguages
			if enable {
				count, err := d.Count(r.Context(), id, o.Sources)
				if err != nil {
					fail(w, http.StatusInternalServerError, err.Error())
					return
				}
				if count > MaxLangTitles {
					fail(w, http.StatusConflict, fmt.Sprintf("« Toutes langues » est limité à %d titres : cette bibliothèque en a davantage.", MaxLangTitles))
					return
				}
			}
			if err := Save(r.Context(), d.DB, id, o); err != nil {
				if !errors.Is(err, context.Canceled) {
					fail(w, http.StatusInternalServerError, err.Error())
				}
				return
			}
			if d.Changed != nil {
				d.Changed()
			}
		default:
			w.Header().Set("Allow", "GET, PUT")
			fail(w, http.StatusMethodNotAllowed, "méthode non prise en charge")
			return
		}
		out := state{Options: Get(id), Limit: MaxLangTitles}
		if out.AllLanguages || r.URL.Query().Get("count") == "1" {
			count, err := d.Count(r.Context(), id, out.Sources)
			if err != nil {
				fail(w, http.StatusInternalServerError, err.Error())
				return
			}
			out.Count = &count
		}
		if d.Indexer != nil {
			out.Indexer = d.Indexer()
		}
		reply(w, http.StatusOK, out)
	})
}
