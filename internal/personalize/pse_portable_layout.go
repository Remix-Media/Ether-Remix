package personalize

import (
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/layouts"
)

// PSE-HOOK: métadonnées des rangées et conversion des anciens modèles — voir docs/pse/FORK.fr.md
func (e *Engine) PortableLayoutHooks() layouts.PortableHooks {
	sources := map[string]core.RowSourceInfo{}
	for _, s := range builtinSources() {
		if s.Kind != SourceShelf && s.Kind != SourceSurface {
			sources[s.Kind] = s
		}
	}
	for _, s := range collectionPageSources() {
		s.Group = "portable-collection-page"
		sources[s.Kind] = s
	}
	return layouts.PortableHooks{LegacyPages: e.prepareLegacyTemplate, Sources: sources}
}
