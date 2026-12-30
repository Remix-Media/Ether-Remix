package resolver

import (
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

// pseSpokenReleases retire du son annoncé la langue qu'une release ne donne
// qu'à ses sous-titres (releaseparse.SpokenLanguages). Sans cela, une VOSTFR
// qu'un addon marque « français » se classe comme une VF. results n'est pas
// modifié : l'index et le catalogue gardent ce que l'addon a dit.
func pseSpokenReleases(results []core.Release) []core.Release {
	out, copied := results, false
	for i, r := range results {
		langs := releaseparse.SpokenLanguages(r.Name, r.Info.Languages)
		if len(langs) == len(r.Info.Languages) {
			continue
		}
		if !copied {
			out, copied = slices.Clone(results), true
		}
		out[i].Info.Languages = langs
	}
	return out
}
