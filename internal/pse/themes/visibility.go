package themes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/libraryfilter"
	"github.com/braedonsaunders/ether/internal/pse/alko"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_themes", 6, `ALTER TABLE pse_theme_libraries ADD COLUMN visibility_json TEXT NOT NULL DEFAULT 'null';`)
}

// VisibilityPolicy is local to a Remix library. It never changes catalogue metadata,
// the source collections, another library, or the viewer's parental controls.
type VisibilityPolicy struct {
	Requester    *requests.Requester     `json:"requester,omitempty"`
	Watchlist    *requests.Requester     `json:"watchlist,omitempty"`
	Availability string                  `json:"availability,omitempty"`
	Rules        []core.LibraryExclusion `json:"rules"`
	Default      string                  `json:"default"`
}

func visibilityJSON(p *VisibilityPolicy) string { b, _ := json.Marshal(p); return string(b) }
func cloneVisibility(p *VisibilityPolicy) *VisibilityPolicy {
	if p == nil {
		return nil
	}
	var out VisibilityPolicy
	_ = json.Unmarshal([]byte(visibilityJSON(p)), &out)
	if out.Watchlist != nil && out.Rules == nil {
		out.Rules = []core.LibraryExclusion{}
	}
	return &out
}
func compileVisibility(p *VisibilityPolicy) (*libraryfilter.Filter, error) {
	if p == nil {
		return libraryfilter.CompilePolicy(nil, "show")
	}
	if r := p.Requester; r != nil && (r.ID < 1 || len(r.Server) != 64) {
		return nil, fmt.Errorf("demandeur Seerr invalide")
	}
	if r := p.Watchlist; r != nil && (r.ID < 1 || r.ID > 1_000_000_000 || len(r.Server) != 64 || p.Requester != nil) {
		return nil, fmt.Errorf("compte de liste de suivi SeerrNG invalide")
	}
	if p.Availability != "" && p.Availability != "alko" {
		return nil, fmt.Errorf("disponibilité inconnue")
	}
	// Scopes elsewhere in Ether have different meanings. A Remix policy is always
	// scoped to this library, including its rows, scoped search and membership grants.
	for _, r := range p.Rules {
		if r.Scope != "" && r.Scope != core.VisibilityLibrary {
			return nil, fmt.Errorf("portée limitée à cette bibliothèque requise")
		}
	}
	return libraryfilter.CompilePolicy(p.Rules, p.Default)
}

func (s *Service) filterKeys(ctx context.Context, keys []core.RatingKey, p *VisibilityPolicy) ([]core.RatingKey, error) {
	f, err := compileVisibility(p)
	if err != nil {
		return nil, err
	}
	if p != nil && p.Requester != nil && len(keys) > 0 {
		keys, err = p.Requester.Filter(ctx, s.db, keys)
		if err != nil {
			return nil, err
		}
	}
	if (f.Passive() && (p == nil || p.Availability == "")) || len(keys) == 0 {
		return keys, nil
	}
	hidden, params := f.SQLHidden()
	if p != nil && p.Availability == "alko" {
		if !alko.LoadSettings().Enabled {
			return []core.RatingKey{}, nil
		}
		hidden = "(" + hidden + ") OR NOT EXISTS (SELECT 1 FROM pse_alko_titles a WHERE a.title_key=t.key)"
	}
	allowed := make(map[core.RatingKey]bool, len(keys))
	for batch := range store.Chunks(keys, 200) {
		args := append([]any(nil), params...)
		for _, k := range batch {
			args = append(args, int64(k))
		}
		// Evaluate missing metadata with the configured fallback, without silently
		// dropping unmatched local files in an otherwise permissive library.
		rows, err := s.db.QueryContext(ctx, `SELECT t.key, (`+hidden+`) FROM catalog_titles t WHERE t.key IN (`+store.Placeholders(len(batch))+`)`, args...)
		if err != nil {
			return nil, err
		}
		known := map[core.RatingKey]bool{}
		for rows.Next() {
			var k core.RatingKey
			var hide bool
			if err := rows.Scan(&k, &hide); err != nil {
				rows.Close()
				return nil, err
			}
			known[k] = true
			allowed[k] = !hide
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		for _, k := range batch {
			if !known[k] {
				typ := core.TypeMovie
				if k.Kind() == core.KindShow {
					typ = core.TypeShow
				}
				allowed[k] = (p == nil || p.Availability == "") && !f.Hidden(ctx, &core.Title{Key: k, Type: typ})
			}
		}
	}
	out := make([]core.RatingKey, 0, len(keys))
	for _, k := range keys {
		if allowed[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

func (s *Service) visibilityPreview(w http.ResponseWriter, r *http.Request) {
	var l Library
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&l); err != nil {
		apiJSON(w, http.StatusBadRequest, map[string]string{"error": "requête illisible"})
		return
	}
	// Preview must never attach/create sources or write a draft library.
	if len(l.Collections) > maxLibraryCollections || (l.Type != TypeMovie && l.Type != TypeShow && l.Type != TypeMixed) {
		apiJSON(w, http.StatusBadRequest, map[string]string{"error": "bibliothèque invalide"})
		return
	}
	if err := l.validateContent(); err != nil {
		apiJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	seen := map[core.RatingKey]bool{}
	keys := []core.RatingKey{}
	switch l.ContentMode {
	case ContentSeerrWatchlist:
		if s.watchlistPreview == nil {
			apiJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "aperçu SeerrNG indisponible"})
			return
		}
		var err error
		keys, err = s.watchlistPreview(r.Context(), *l.Visibility.Watchlist, l.Type)
		if err != nil {
			apiJSON(w, http.StatusBadGateway, map[string]string{"error": "aperçu SeerrNG indisponible"})
			return
		}
	case ContentAlko:
		var err error
		keys, err = s.AlkoKeys(r.Context(), l.Type)
		if err != nil {
			apiJSON(w, http.StatusInternalServerError, map[string]string{"error": "aperçu indisponible"})
			return
		}
	default:
		for _, id := range l.Collections {
			for _, k := range s.RowKeys(r.Context(), id, nil) {
				if l.Type == TypeMovie && k.Kind() != core.KindMovie && (k.Kind() != core.KindLocal || k.IsPluginKey()) || l.Type == TypeShow && k.Kind() != core.KindShow {
					continue
				}
				if !seen[k] {
					seen[k] = true
					keys = append(keys, k)
				}
			}
		}
	}
	visible, err := s.filterKeys(r.Context(), keys, l.Visibility)
	if err != nil {
		apiJSON(w, http.StatusInternalServerError, map[string]string{"error": "aperçu indisponible"})
		return
	}
	apiJSON(w, http.StatusOK, map[string]int{"total": len(keys), "visible": len(visible), "hidden": len(keys) - len(visible)})
}
