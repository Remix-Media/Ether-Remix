package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
)

// Suivi des bibliothèques « toutes langues » dans l'onglet Indexation — voir
// docs/pse/ALKODIQUES.fr.md. Lecture seule.

const pseLangPageSize = 50

type pseLangLibrary struct {
	ID   core.LibraryID `json:"id"`
	Name string         `json:"name"`
	// Status : "active", "suspended" (au-delà de la limite) ou "pending"
	// (pas encore relue).
	Status string `json:"status"`
	// Added : titres montrés grâce à l'option.
	Added int `json:"added"`
}

// pseLibraryLangPage liste les titres ajoutés par l'option dans une
// bibliothèque.
func (a *App) pseLibraryLangPage(ctx context.Context, lib core.Library, offset, limit int) ([]catalog.PSELangTitle, int, error) {
	with := libraryScopeFilter(lib, core.Filter{Type: lib.MediaType})
	without := with
	without.PSELangFree = false
	return a.catalog.PSELangAdded(ctx, with, without, offset, limit)
}

func (a *App) pseLibraryLangAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writePSEJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "méthode non prise en charge"})
		return
	}
	if a.libraries == nil || a.catalog == nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	fail := func(err error) {
		writePSEJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	if id := strings.Trim(r.URL.Path, "/"); id != "" {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || !libopts.AllLanguages(core.LibraryID(n)) {
			http.NotFound(w, r)
			return
		}
		lib, err := a.libraries.Get(ctx, core.LibraryID(n))
		if errors.Is(err, core.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fail(err)
			return
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		items, total, err := a.pseLibraryLangPage(ctx, lib, max(offset, 0), pseLangPageSize)
		if err != nil {
			fail(err)
			return
		}
		writePSEJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "limit": pseLangPageSize})
		return
	}
	state := a.pseLangPublished()
	out := []pseLangLibrary{}
	for _, id := range libopts.LangLibraries() {
		lib, err := a.libraries.Get(ctx, id)
		if errors.Is(err, core.ErrNotFound) {
			continue
		}
		if err != nil {
			fail(err)
			return
		}
		row := pseLangLibrary{ID: id, Name: lib.Name, Status: "pending"}
		switch {
		case slices.Contains(state.suspended, id):
			row.Status = "suspended"
		case slices.Contains(state.libs, id):
			row.Status = "active"
		}
		if _, row.Added, err = a.pseLibraryLangPage(ctx, lib, 0, 0); err != nil {
			fail(err)
			return
		}
		out = append(out, row)
	}
	writePSEJSON(w, http.StatusOK, map[string]any{"libraries": out, "indexer": releasedb.LoadSettings().Enabled})
}
