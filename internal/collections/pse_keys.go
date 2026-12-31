package collections

import (
	"context"
	"errors"
	"strconv"

	"github.com/braedonsaunders/ether/internal/core"
)

// PSEKeys renvoie les titres d'une collection visibles par user, pour les
// bibliothèques à thème de PSE — voir docs/pse/FORK.fr.md. La collection
// n'est jamais construite sur le chemin de la requête : tant qu'elle ne
// l'est pas, la construction part en arrière-plan et rien n'est renvoyé.
// Les cibles de publication (onglet Collections, rangées) sont ignorées :
// une collection peut alimenter une bibliothèque sans être affichée
// ailleurs.
func (s *Service) PSEKeys(ctx context.Context, id string, user *core.User) []core.RatingKey {
	row, err := s.rowByID(ctx, id)
	if err != nil || bool(row.spec.Disabled) {
		return nil
	}
	if row.owner != 0 && (user == nil || user.ID != row.owner) {
		return nil
	}
	if row.spec.Users != nil && !row.spec.Users.Includes(user) {
		return nil
	}
	// Sans le filtre de découverte : l'indexeur et les exceptions de langue
	// partent de ces titres, y compris ceux qui ne sont pas encore lisibles.
	keys, err := s.pseServeMembers(context.WithValue(ctx, noDiscoveryKey{}, true), row, user, false)
	if err != nil {
		return nil
	}
	return keys
}

// PSEMembers donne aux exclusions de l'indexeur tous les membres enregistrés
// d'une collection : sans rotation, limite d'affichage ni droits, et même
// désactivée. Une erreur est rendue, au lieu de passer pour une collection
// vide. Seule une collection jamais construite, ou dont les critères ont changé, est
// lancée en arrière-plan ;
// elle n'a aucun titre en attendant. Les autres ne sont pas reconstruites.
func (s *Service) PSEMembers(ctx context.Context, id string) ([]core.RatingKey, error) {
	row, err := s.rowByID(ctx, id)
	if errors.Is(err, core.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.owner != 0 {
		return nil, nil
	}
	if _, local := localFacetSpec(row.spec); !local && !row.lastBuilt.IsZero() && row.buildHash != "" {
		keys, _, err := s.loadMembers(ctx, row.id)
		return keys, err
	}
	members, err := s.membersFor(ctx, row, false)
	if errors.Is(err, errNotBuilt) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return append([]core.RatingKey(nil), members.keys...), nil
}

// PSEQualityKeys uses the materialized membership before visibility/quality
// filtering. Otherwise rejecting a title could remove it from the scope that
// rejected it, making it reappear on the next refresh. Only shared collections
// participate in a server-wide release policy.
func (s *Service) PSEQualityKeys(ctx context.Context, id string) []core.RatingKey {
	row, err := s.rowByID(ctx, id)
	if err != nil || bool(row.spec.Disabled) || row.owner != 0 {
		return nil
	}
	members, err := s.membersFor(ctx, row, false)
	if err != nil {
		return nil
	}
	return append([]core.RatingKey(nil), members.keys...)
}

// WithPSEDiscovery branche le filtre français et lisible de Remix sur les
// pages et les rangées de collections.
func WithPSEDiscovery(fn func(context.Context, []core.RatingKey) ([]core.RatingKey, error)) Option {
	return func(s *Service) { s.pseDiscovery = fn }
}

// serve renvoie les titres affichés d'une collection. Une collection de
// sorties à venir montre par nature des titres pas encore disponibles :
// elle échappe au filtre.
func (s *Service) serve(ctx context.Context, row *specRow, user *core.User, wait bool) ([]core.RatingKey, error) {
	keys, _, err := s.serveWithMembers(ctx, row, user, wait)
	return keys, err
}

// pseRowID renvoie l'identifiant public d'une collection (celui des
// bibliothèques à thème et des exceptions de langue).
func pseRowID(row *specRow) string {
	if row.builtin {
		return row.slug
	}
	return strconv.FormatInt(row.id, 10)
}

// pseFilterTitles applique le même filtre aux films d'une franchise.
func (s *Service) pseFilterTitles(ctx context.Context, items []core.Title) ([]core.Title, error) {
	if s.pseDiscovery == nil || len(items) == 0 {
		return items, nil
	}
	keys := make([]core.RatingKey, len(items))
	for i := range items {
		keys[i] = items[i].Key
	}
	kept, err := s.pseDiscovery(ctx, keys)
	if err != nil {
		return nil, err
	}
	allowed := make(map[core.RatingKey]bool, len(kept))
	for _, k := range kept {
		allowed[k] = true
	}
	out := make([]core.Title, 0, len(kept))
	for _, t := range items {
		if allowed[t.Key] {
			out = append(out, t)
		}
	}
	return out, nil
}

// pseRowKeys applique le filtre Remix aux rangées qui ne lisent que le début
// d'une collection et ne passent donc pas par serve.
func (s *Service) pseRowKeys(ctx context.Context, row *specRow, keys []core.RatingKey) ([]core.RatingKey, error) {
	if s.pseDiscovery == nil || includesFuture(row.spec) || ctx.Value(noDiscoveryKey{}) != nil {
		return keys, nil
	}
	return s.pseDiscovery(core.WithPSECollection(ctx, pseRowID(row)), keys)
}

// pseMemberPrefix lit les premiers membres enregistrés d'une collection et va
// chercher plus loin quand le filtre Remix en écarte.
func (s *Service) pseMemberPrefix(ctx context.Context, row *specRow, limit int) ([]core.RatingKey, error) {
	for n := limit; ; n *= 4 {
		keys, err := s.mirror.CollectionMemberPrefix(ctx, row.id, n)
		if err != nil {
			return nil, err
		}
		whole := len(keys) < n
		kept, err := s.pseRowKeys(ctx, row, keys)
		if err != nil {
			return nil, err
		}
		if whole || len(kept) >= limit {
			return kept[:min(len(kept), limit)], nil
		}
	}
}

// noDiscoveryKey désactive le filtre de découverte pendant le service : les
// bibliothèques à thème partent de tous les membres (voir PSEKeys).
type noDiscoveryKey struct{}

// discoveryBeforeCut dit si le filtre de découverte (français, lisible) doit
// précéder la limite et la rotation : sans cela, une limite de 4 peut ne
// laisser qu'un titre une fois les titres écartés retirés. Sans limite ni
// rotation, l'ordre est le même avant ou après : le filtre reste en aval.
func (s *Service) discoveryBeforeCut(ctx context.Context, row *specRow, sp core.CollectionSpec) bool {
	if s.pseDiscovery == nil || includesFuture(row.spec) || ctx.Value(noDiscoveryKey{}) != nil {
		return false
	}
	return sp.Limit > 0 || (sp.Rotate != nil && sp.Rotate.Size > 0)
}

// pseDiscoverKeys présélectionne avant la limite ; en cas d'erreur les clés
// restent intactes, le filtre en aval remontant l'erreur comme avant.
func (s *Service) pseDiscoverKeys(ctx context.Context, row *specRow, keys []core.RatingKey) []core.RatingKey {
	out, err := s.pseDiscovery(core.WithPSECollection(ctx, pseRowID(row)), keys)
	if err != nil {
		s.log.Warn("collections: discovery filter", "collection", row.id, "err", err)
		return keys
	}
	return out
}

func (s *Service) serveWithMembers(ctx context.Context, row *specRow, user *core.User, wait bool) ([]core.RatingKey, *memberSet, error) {
	keys, ms, err := s.rawServeWithMembers(ctx, row, user, wait)
	if err != nil || s.pseDiscovery == nil || includesFuture(row.spec) {
		return keys, ms, err
	}
	// Le filtre en amont de la limite n'est qu'une présélection : ce filtre
	// reste l'autorité (rangées dynamiques, erreurs remontées).
	keys, err = s.pseDiscovery(core.WithPSECollection(ctx, pseRowID(row)), keys)
	return keys, ms, err
}
