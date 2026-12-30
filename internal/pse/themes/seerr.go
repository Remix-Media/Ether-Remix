package themes

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

// Titres SeerrCatalog : SeerrCatalog trouve la VF quand elle existe, et à
// défaut une version de secours (VOSTFR, VO + sous-titres). Ether-Remix tient
// deux familles de collections (films, séries) :
//   - « SeerrCatalog » : tous les titres disponibles ;
//   - « SeerrCatalog · VOSTFR » : ceux trouvés seulement en version de
//     secours, rangés dans la bibliothèque « VOSTFR ».
// Les deux sont des exceptions de langue : un titre sans VF reste visible
// quand on les ouvre, mais n'apparaît jamais dans Films, Séries ou l'accueil.

const (
	nativeDescription = "Demandes disponibles dans Remix ou SeerrCatalog."
	RequestsLibrary   = "Demandes"
	NativeName        = "Demandes · Seerr et SeerrCatalog"
	NativeSubName     = "Demandes · Seerr et SeerrCatalog · VOSTFR"
	SeerrName         = "SeerrCatalog"
	SeerrVostfrName   = "SeerrCatalog · VOSTFR"
	// maxSeerr suit la limite des collections de titres d'Ether.
	maxSeerr = 5000
)

func seerrSpec(specs []core.CollectionSpec, name, typ string) *core.CollectionSpec {
	for i := range specs {
		sp := &specs[i]
		if (name == NativeName || name == NativeSubName) && sp.Description != nativeDescription {
			continue
		}
		if sp.OwnerUserID == 0 && sp.MediaType == typ && strings.EqualFold(sp.Name, name) &&
			len(sp.Sources) == 1 && sp.Sources[0].Kind == "titles" {
			return sp
		}
	}
	return nil
}

func seerrNewSpec(name, typ string, keys []string) core.CollectionSpec {
	sp := specFor(Entry{Name: name}, typ)
	sp.Description = "Titres disponibles d'après SeerrCatalog, gérés par Ether-Remix."
	if name == SeerrVostfrName {
		sp.Description = "Titres que SeerrCatalog n'a trouvés qu'en VOSTFR (ou VO sous-titrée), gérés par Ether-Remix."
	}
	if name == NativeName || name == NativeSubName {
		sp.Description = nativeDescription
	}
	sp.Sources = []core.CollectionSource{{Kind: "titles", Keys: keys}}
	sp.Refresh = "hourly"
	return sp
}

func seerrKeys(keys []core.RatingKey, kind core.KeyKind) []string {
	out := []string{}
	for _, k := range keys {
		if k.Kind() == kind && len(out) < maxSeerr {
			out = append(out, k.String())
		}
	}
	return out
}

// SyncSeerr met les collections SeerrCatalog à jour : vf liste les titres
// trouvés dans la langue principale, fallback ceux trouvés seulement en
// version de secours. Une collection vide est désactivée, pas supprimée.
func (s *Service) SyncSeerr(ctx context.Context, ed Editor, vf, fallback []core.RatingKey) error {
	return s.syncRequests(ctx, ed, vf, fallback, SeerrName, SeerrVostfrName)
}
func (s *Service) SyncNative(ctx context.Context, ed Editor, vf, fallback []core.RatingKey) error {
	seen := map[core.RatingKey]bool{}
	unique := func(keys []core.RatingKey) []core.RatingKey {
		var out []core.RatingKey
		for _, k := range keys {
			if !seen[k] {
				out = append(out, k)
				seen[k] = true
			}
		}
		return out
	}
	main := unique(vf)
	return s.syncRequests(ctx, ed, main, unique(fallback), NativeName, NativeSubName)
}
func (s *Service) syncRequests(ctx context.Context, ed Editor, vf, fallback []core.RatingKey, mainName, subName string) error {
	if ed == nil || s.cols == nil {
		return nil
	}
	specs, err := s.cols.ListSpecs(ctx)
	if err != nil {
		return err
	}
	if mainName == NativeName && len(vf)+len(fallback) == 0 {
		// Disable only collections created by this connector, including after a restart.
		for _, sp := range specs {
			if sp.OwnerUserID == 0 && sp.Description == nativeDescription && (sp.Name == NativeName || sp.Name == NativeSubName) && !bool(sp.Disabled) {
				sp.Disabled = true
				if _, err := ed.UpdateSpec(ctx, sp.ID, sp); err != nil {
					return err
				}
			}
		}
		return nil
	}
	all := append(append([]core.RatingKey{}, fallback...), vf...)
	var free, vostfr, main []string
	for _, typ := range []struct {
		name string
		kind core.KeyKind
	}{{TypeMovie, core.KindMovie}, {TypeShow, core.KindShow}} {
		id, err := s.seerrSet(ctx, ed, specs, mainName, typ.name, seerrKeys(all, typ.kind))
		if err != nil {
			return err
		}
		if id != "" {
			free = append(free, id)
			main = append(main, id)
		}
		id, err = s.seerrSet(ctx, ed, specs, subName, typ.name, seerrKeys(fallback, typ.kind))
		if err != nil {
			return err
		}
		if id != "" {
			free = append(free, id)
			vostfr = append(vostfr, id)
		}
	}
	if err := s.Reload(ctx); err != nil {
		return err
	}
	if err := s.addExceptions(ctx, free); err != nil {
		return err
	}
	for _, id := range vostfr {
		if err := s.vostfrWire(ctx, id); err != nil {
			return err
		}
	}
	if mainName == NativeName && len(main) > 0 {
		found := false
		for _, l := range s.Libraries() {
			if l.watchlistBound() || !slices.ContainsFunc(main, func(id string) bool { return slices.Contains(l.Collections, id) }) {
				continue
			}
			// A second media type can appear months after the first. Keep
			// mixed requester libraries in sync without changing single-type
			// libraries or unrelated custom collections.
			if strings.EqualFold(l.Name, RequestsLibrary) {
				found = true
			} else if l.Type != TypeMixed || l.Visibility == nil || l.Visibility.Requester == nil || l.ContentMode != ContentCollections {
				continue
			}
			if err := s.appendNative(ctx, l, main); err != nil {
				return err
			}
		}
		if found {
			return nil
		}
		_, err = s.Create(ctx, Library{Name: RequestsLibrary, Type: TypeMixed, Collections: main, AllLanguages: true})
		return err
	}
	return nil
}

// appendNative only extends the same collection list. A concurrent console
// edit wins, and a full library does not block the rest of the sync.
func (s *Service) appendNative(ctx context.Context, l Library, main []string) error {
	next := slices.Clone(l.Collections)
	for _, id := range main {
		if !slices.Contains(next, id) {
			next = append(next, id)
		}
	}
	if len(next) == len(l.Collections) || len(next) > maxLibraryCollections {
		return nil
	}
	before, _ := json.Marshal(l.Collections)
	after, _ := json.Marshal(next)
	res, err := s.db.ExecContext(ctx, `UPDATE pse_theme_libraries SET collections=?
		WHERE id=? AND name=? AND type=? AND content_mode=? AND collections=?
		AND (?=1 OR visibility_json=?)`, string(after), l.ID, l.Name, l.Type, l.ContentMode, string(before),
		strings.EqualFold(l.Name, RequestsLibrary), visibilityJSON(l.Visibility))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	return s.Reload(ctx)
}

// seerrSet crée ou met à jour une collection et renvoie son identifiant ;
// vide quand elle n'existe pas et qu'il n'y a rien à y mettre.
func (s *Service) seerrSet(ctx context.Context, ed Editor, specs []core.CollectionSpec, name, typ string, keys []string) (string, error) {
	sp := seerrSpec(specs, name, typ)
	if len(keys) == 0 {
		if sp == nil {
			return "", nil
		}
		if !bool(sp.Disabled) {
			next := *sp
			next.Disabled = true
			if _, err := ed.UpdateSpec(ctx, sp.ID, next); err != nil {
				return "", err
			}
		}
		return sp.ID, nil
	}
	if sp == nil {
		created, err := ed.CreateSpec(ctx, seerrNewSpec(name, typ, keys))
		if err != nil {
			return "", err
		}
		return created.ID, nil
	}
	if !bool(sp.Disabled) && slices.Equal(sp.Sources[0].Keys, keys) {
		return sp.ID, nil
	}
	next := *sp
	next.Disabled = false
	next.Sources = []core.CollectionSource{{Kind: "titles", Keys: keys}}
	if _, err := ed.UpdateSpec(ctx, sp.ID, next); err != nil {
		return "", err
	}
	return sp.ID, nil
}

// addExceptions déclare des collections en exception de langue.
func (s *Service) addExceptions(ctx context.Context, ids []string) error {
	free := s.Exceptions()
	n := len(free)
	for _, id := range ids {
		if !slices.Contains(free, id) {
			free = append(free, id)
		}
	}
	if len(free) == n {
		return nil
	}
	return s.SetExceptions(ctx, free)
}
