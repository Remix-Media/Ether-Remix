package releaseparse

import (
	"regexp"
	"slices"
)

// frenchDub : le nom annonce un doublage français. « FRENCH » seul n'y suffit
// pas à côté de VOSTFR : des addons y écrivent la langue des sous-titres.
var frenchDub = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:truefrench|vff|vfi|vf2|vf|vof|vfq|vo?q)(?:[^a-z0-9]|$)|(?:vostfr|vost|subfrench|stfr)\s*[+&]\s*french|french\s*[+&]\s*(?:vost|subfrench|stfr)|french[ ._-]subs?[ ._-](?:fr|en)`)

// frenchSubbed : le nom dit la version sous-titrée en français, son d'origine.
var frenchSubbed = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:vostfr|vost|subfrench|stfr)(?:[^a-z0-9]|$)`)

// SpokenLanguages retire des langues audio d'une release celle que son nom ne
// donne qu'aux sous-titres. Un addon marque souvent d'un drapeau français une
// VOSTFR ou une SUBFRENCH, dont le son est en version originale. Une MULTi ou
// une DUAL garde tout : une autre piste y est annoncée.
func SpokenLanguages(name string, langs []string) []string {
	if len(langs) == 0 || slices.Contains(langs, LanguageMulti) || slices.Contains(langs, LanguageDual) {
		return langs
	}
	parsed := Parse(name)
	subtitled := func(lang string) bool {
		lang = LanguageName(lang)
		if !slices.Contains(parsed.SubtitleLanguages, lang) {
			return false
		}
		if lang == "french" && (frenchDub.MatchString(name) || !frenchSubbed.MatchString(name) && slices.Contains(parsed.Languages, lang)) {
			return false
		}
		return lang == "french" || !slices.Contains(parsed.Languages, lang)
	}
	if !slices.ContainsFunc(langs, subtitled) {
		return langs
	}
	return slices.DeleteFunc(slices.Clone(langs), subtitled)
}
