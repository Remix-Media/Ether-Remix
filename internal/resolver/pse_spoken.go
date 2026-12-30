package resolver

import (
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

// La langue de l'indexeur ne doit pas réintroduire dans les estimations
// une langue que le nom de la version réserve aux sous-titres.
func pseSpokenAudio(name string, langs []string, source string) ([]string, string) {
	langs = releaseparse.SpokenLanguages(name, langs)
	if len(langs) == 0 && source != "" && len(releaseparse.SpokenLanguages(name, []string{source})) == 0 {
		source = ""
	}
	return langs, source
}

// pseSpokenReleases retire du son annoncé la langue qu'une release ne donne
// qu'à ses sous-titres (releaseparse.SpokenLanguages). Sans cela, une VOSTFR
// qu'un addon marque "français" se classe comme une VF. results n'est pas
// modifié : l'index et le catalogue gardent ce que l'addon a dit.
func pseSpokenReleases(results []core.Release) []core.Release {
	out, copied := results, false
	for i, r := range results {
		langs, source := pseSpokenAudio(r.Name, r.Info.Languages, r.SourceLanguage)
		if len(langs) == len(r.Info.Languages) && source == r.SourceLanguage {
			continue
		}
		if !copied {
			out, copied = slices.Clone(results), true
		}
		out[i].Info.Languages = langs
		out[i].SourceLanguage = source
	}
	return out
}
