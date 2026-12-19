package stremio

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/frontend"
)

// Catalogues des bibliothèques Remix (bibliothèques à thème) : un catalogue
// par rangée, id ether-pse-<identifiant de la collection>. Voir
// docs/pse/FORK.fr.md.

const (
	pseCatalogPrefix = "ether-pse-"
	psePageSize      = 100
	pseMaxSkip       = 10000
)

// pseThemeRows est l'accès du service d'expérience aux rangées Remix : droits,
// contrôle parental et langue y sont appliqués comme pour Jellyfin.
type pseThemeRows interface {
	PSEThemeCatalogs(context.Context, *frontend.Viewer) ([]frontend.PSEThemeCatalog, error)
	PSEThemeCatalogTitles(ctx context.Context, viewer *frontend.Viewer, typ, rowID string) ([]frontend.Title, error)
}

func pseRowFromCatalog(catalogID string) string {
	row, ok := strings.CutPrefix(catalogID, pseCatalogPrefix)
	if !ok {
		return ""
	}
	return row
}

// pseThemeCatalogs liste les catalogues Remix du spectateur, vide si le
// service est coupé ou si aucune rangée n'a de titre visible.
func (i *instance) pseThemeCatalogs(r *http.Request, viewer *frontend.Viewer) []any {
	rows, ok := i.host.Experience.(pseThemeRows)
	if !ok {
		return nil
	}
	list, err := rows.PSEThemeCatalogs(r.Context(), viewer)
	if err != nil {
		return nil
	}
	out := make([]any, 0, len(list))
	for _, c := range list {
		out = append(out, map[string]any{
			"type": c.Type, "id": pseCatalogPrefix + c.ID, "name": c.Name,
			"extra": []any{map[string]any{"name": "skip"}},
		})
	}
	return out
}

// pseCatalog répond à /catalog/<type>/ether-pse-<rangée>[/skip=N].json.
func (i *instance) pseCatalog(w http.ResponseWriter, r *http.Request, credential string, viewer *frontend.Viewer, typ, rowID string) {
	rows, ok := i.host.Experience.(pseThemeRows)
	if !ok || (typ != "movie" && typ != "series") {
		http.NotFound(w, r)
		return
	}
	extra := r.URL.Query()
	if raw := r.PathValue("extra"); raw != "" {
		if !strings.HasSuffix(raw, ".json") {
			http.NotFound(w, r)
			return
		}
		var err error
		if extra, err = url.ParseQuery(strings.TrimSuffix(raw, ".json")); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
	} else if !strings.HasSuffix(r.PathValue("id"), ".json") {
		http.NotFound(w, r)
		return
	}
	offset := 0
	if skip := extra.Get("skip"); skip != "" {
		var err error
		if offset, err = strconv.Atoi(skip); err != nil || offset < 0 || offset > pseMaxSkip {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
	}
	device := deviceFor(credential)
	key := catalogQueryKey{viewerID: viewer.ID, deviceID: device.ID, typ: typ, id: pseCatalogPrefix + rowID + "|g" + strconv.FormatUint(frontend.PSEThemesGeneration(), 10), skip: offset}
	var fresh frontend.PageFreshness
	if i.host.PageFreshness != nil {
		fresh = i.host.PageFreshness()
	}
	if page, ok := i.cachedCatalog(key, fresh); ok {
		i.renderCatalog(w, r, credential, viewer, device, typ, page)
		return
	}
	r = frontend.PSEListRequest(r)
	titles, err := rows.PSEThemeCatalogTitles(r.Context(), viewer, typ, rowID)
	if errors.Is(err, frontend.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Unavailable", http.StatusServiceUnavailable)
		return
	}
	if offset >= len(titles) {
		titles = nil
	} else {
		titles = titles[offset:min(len(titles), offset+psePageSize)]
	}
	cards, err := i.catalogCards(r, viewer, titles)
	if err != nil {
		http.Error(w, "Unavailable", http.StatusServiceUnavailable)
		return
	}
	page := catalogPage{cards: cards}
	i.storeCatalog(key, fresh, page)
	i.renderCatalog(w, r, credential, viewer, device, typ, page)
}

func manifestCatalogs(views []frontend.View) []any {
	catalogs := []any{}
	for _, catalog := range catalogDescriptors(views) {
		extras := make([]any, 0, len(catalog.extras))
		for _, name := range catalog.extras {
			extras = append(extras, map[string]any{"name": name})
		}
		catalogs = append(catalogs, map[string]any{"type": catalog.typ, "id": catalog.id, "name": catalog.name, "extra": extras})
	}
	return catalogs
}
