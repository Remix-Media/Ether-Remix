package releaseparse

import (
	"regexp"
	"slices"
)

// Les combinaisons "VOSTFR+FRENCH" et "FRENCH Sub FR" distinguent
// explicitement la piste audio de la piste de sous-titres.
var frenchAudioAndSubs = regexp.MustCompile(`(?i)\b(?:(?:vostfr|vost|subfrench|stfr)\s*[+&]\s*french|french\s*[+&]\s*(?:vostfr|vost|subfrench|stfr)|french[ -]subs?[ -](?:fr|en|eng))\b`)

// SpokenLanguages retire des langues audio d'une release celle que son nom ne
// donne qu'aux sous-titres. Un addon marque souvent d'un drapeau français une
// VOSTFR ou une SUBFRENCH, dont le son est en version originale. Une MULTi ou
// une DUAL garde tout : une autre piste y est annoncée.
func SpokenLanguages(name string, langs []string) []string {
	if len(langs) == 0 || slices.Contains(langs, LanguageMulti) || slices.Contains(langs, LanguageDual) {
		return langs
	}
	parsed := Parse(name)
	if len(parsed.SubtitleLanguages) == 0 || slices.Contains(parsed.Languages, LanguageMulti) || slices.Contains(parsed.Languages, LanguageDual) {
		return langs
	}
	subtitled := func(lang string) bool {
		// Un drapeau régional peut lui aussi désigner les sous-titres.
		same := func(tag string) bool { return LanguageMatch(tag, lang) != LanguageNoMatch }
		return slices.ContainsFunc(parsed.SubtitleLanguages, same) && !slices.ContainsFunc(parsed.Languages, same)
	}
	if !slices.ContainsFunc(langs, subtitled) {
		return langs
	}
	return slices.DeleteFunc(slices.Clone(langs), subtitled)
}
