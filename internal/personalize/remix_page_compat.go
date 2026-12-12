package personalize

import (
	"maps"

	"github.com/braedonsaunders/ether/internal/core"
)

// Ether 0.3.32 replaces unedited starter sources with automatic slots, while
// retaining their stable IDs. Restore those sources for Remix's ranked pages.
// IDs, placement, audience, overrides and custom rows stay intact. The original
// database document is not rewritten merely by reading it.
func normalizeEtherSlots(p *core.RowPage) {
	for i := range p.Rows {
		row := &p.Rows[i]
		if row.Source.Kind != "picked-by-ether" {
			continue
		}
		restored := false
		for _, template := range [][]templateRow{homeTemplate, moviesTemplate, showsTemplate} {
			for _, candidate := range template {
				if row.ID == starterRowID(p.Key, candidate.kind) {
					row.Source.Kind = candidate.kind
					row.Source.Params = maps.Clone(candidate.params)
					restored = true
					break
				}
			}
			if restored {
				break
			}
		}
		// An owner-added automatic slot has no historic source. Use Remix's
		// personalized selection; keep the owner's visibility and presentation.
		if !restored {
			row.Source.Kind = KindTop10
		}
	}
}
