package personalize

import (
	"context"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
)

// Rangées recommandées d'une bibliothèque Ether : elles suivent son choix de
// sources (voir docs/pse/ALKODIQUES.fr.md). L'accueil, y compris les rangées
// qu'il demande par bibliothèque, suit le réglage global.

const pseSourcesMark = "|pse-sources:"

func pseLibrarySources(hc core.HubContext) string {
	if hc.HomeScoped || hc.SectionID <= 0 {
		return libopts.Follow
	}
	return libopts.Sources(core.LibraryID(hc.SectionID))
}

// pseSourcesContext remplace aussi le choix d'un contexte parent.
func pseSourcesContext(ctx context.Context, section core.MediaType, hc core.HubContext) context.Context {
	if section == "" {
		return core.WithPSESources(ctx, libopts.Follow)
	}
	return core.WithPSESources(ctx, pseLibrarySources(hc))
}

// pseSourcesScope sépare en cache les rangées de collections par choix.
func pseSourcesScope(hc core.HubContext) string {
	if sources := pseLibrarySources(hc); sources != libopts.Follow {
		return pseSourcesMark + sources
	}
	return ""
}

// pseSourcesFromScope rend le choix à la construction en arrière-plan.
func pseSourcesFromScope(ctx context.Context, key string) context.Context {
	_, sources, _ := strings.Cut(key, pseSourcesMark)
	return core.WithPSESources(ctx, sources)
}
