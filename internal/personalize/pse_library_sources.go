package personalize

import (
	"context"
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/libopts"
)

// Rangées recommandées d'une bibliothèque Ether : elles suivent son choix de
// sources et « toutes langues » (voir docs/pse/ALKODIQUES.fr.md). L'accueil,
// y compris les rangées qu'il demande par bibliothèque, suit le réglage global.

const pseSourcesMark = "|pse-library:"

func pseLibraryOptions(hc core.HubContext) libopts.Options {
	if hc.HomeScoped || hc.SectionID <= 0 {
		return libopts.Options{}
	}
	return libopts.Get(core.LibraryID(hc.SectionID))
}

func pseWithOptions(ctx context.Context, o libopts.Options) context.Context {
	ctx = core.WithPSESources(ctx, o.Sources)
	if o.AllLanguages {
		return core.WithPSELangFree(ctx)
	}
	return core.WithoutPSELangFree(ctx)
}

// pseSourcesContext remplace aussi les choix d'un contexte parent.
func pseSourcesContext(ctx context.Context, section core.MediaType, hc core.HubContext) context.Context {
	if section == "" {
		return pseWithOptions(ctx, libopts.Options{})
	}
	return pseWithOptions(ctx, pseLibraryOptions(hc))
}

// pseSourcesScope sépare en cache les rangées de collections par réglages.
func pseSourcesScope(hc core.HubContext) string {
	o := pseLibraryOptions(hc)
	if o == (libopts.Options{}) {
		return ""
	}
	return pseSourcesMark + o.Sources + ":" + strconv.FormatBool(o.AllLanguages)
}

// pseSourcesFromScope rend les réglages à la construction en arrière-plan.
func pseSourcesFromScope(ctx context.Context, key string) context.Context {
	_, mark, _ := strings.Cut(key, pseSourcesMark)
	sources, lang, _ := strings.Cut(mark, ":")
	return pseWithOptions(ctx, libopts.Options{Sources: sources, AllLanguages: lang == "true"})
}
