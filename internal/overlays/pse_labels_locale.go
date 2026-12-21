package overlays

import "strings"

// statusWords holds the poster status words for catalogue languages other
// than English. Each entry maps the English word to its translation.
var statusWords = map[string]map[string]string{
	"fr": {
		"NEW SEASON":  "NOUVELLE SAISON",
		"NEW EPISODE": "NOUVEL ÉPISODE",
		"NEW RELEASE": "NOUVEAUTÉ",
		"LEAVING ROW": "QUITTE LA RANGÉE",
		"PLAYED":      "VU",
	},
}

// localizeLabel translates a status word, keeping any suffix (a date or the
// played quality) as is.
func localizeLabel(label string, words map[string]string) string {
	for en, tr := range words {
		if label == en {
			return tr
		}
		if strings.HasPrefix(label, en+" ") {
			return tr + label[len(en):]
		}
	}
	return label
}

// localizePlan rewrites the poster's status words for lang. Ratings and
// plugin labels carry no translatable word and pass through unchanged.
func localizePlan(plan Presentation, lang string) Presentation {
	base := strings.ToLower(strings.SplitN(strings.TrimSpace(lang), "-", 2)[0])
	words := statusWords[base]
	if len(words) == 0 {
		return plan
	}
	tr := func(in []string) []string {
		if in == nil {
			return nil
		}
		out := make([]string, len(in))
		for i, label := range in {
			out[i] = localizeLabel(label, words)
		}
		return out
	}
	plan.Labels = tr(plan.Labels)
	layers := make([]LayerReport, len(plan.Layers))
	for i, l := range plan.Layers {
		l.Labels = tr(l.Labels)
		l.Overflow = tr(l.Overflow)
		layers[i] = l
	}
	plan.Layers = layers
	return plan
}
