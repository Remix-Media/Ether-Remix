package catalog

import (
	"context"
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/alkoonly"
)

// Recherche limitée aux titres Alkodiques — voir docs/pse/FORK.fr.md.

// pseAlkoSearching : la recherche d'un utilisateur porte sur un type limité
// (types vide : tous).
func pseAlkoSearching(ctx context.Context, types ...core.MediaType) bool {
	if !core.PSEUserSearch(ctx) {
		return false
	}
	if len(types) == 0 {
		types = []core.MediaType{core.TypeMovie, core.TypeShow}
	}
	return slices.ContainsFunc(types, func(t core.MediaType) bool {
		return (t == core.TypeMovie || t == core.TypeShow || t == core.TypeSeason || t == core.TypeEpisode) && alkoonly.SearchActive(t)
	})
}

// pseAlkoSearch retire des résultats les films et séries (et leurs saisons et
// épisodes) sans source Alkodiques, pour les types dont la recherche est
// limitée. En cas d'erreur, rien n'est rendu.
func (c *Catalog) pseAlkoSearch(ctx context.Context, items []core.Title, limit int) ([]core.Title, error) {
	titleKey := func(t core.Title) (core.RatingKey, bool) {
		switch t.Type {
		case core.TypeMovie:
			return t.Key, alkoonly.SearchActive(core.TypeMovie)
		case core.TypeShow:
			return t.Key, alkoonly.SearchActive(core.TypeShow)
		case core.TypeSeason, core.TypeEpisode:
			return core.ShowKey(t.Key.TMDB()), alkoonly.SearchActive(core.TypeShow)
		}
		return 0, false
	}
	var keys []core.RatingKey
	for _, t := range items {
		if k, ok := titleKey(t); ok {
			keys = append(keys, k)
		}
	}
	hidden, err := c.pseAlkoHidden(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make([]core.Title, 0, min(len(items), limit))
	for _, t := range items {
		if k, ok := titleKey(t); ok && hidden[k] {
			continue
		}
		if out = append(out, t); len(out) == limit {
			break
		}
	}
	return out, nil
}
