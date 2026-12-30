// Package selection defines the language preference shared by artwork sources.
package selection

import (
	"strings"

	"golang.org/x/text/language"
)

// Locale canonicalizes the request while retaining region and script for text.
func Locale(value string) string {
	if strings.EqualFold(value, "zhtw") {
		value = "zh-Hant-TW"
	}
	tag, err := language.Parse(value)
	if err != nil || tag == language.Und {
		return ""
	}
	return tag.String()
}

func Base(locale string) string {
	if locale == "" {
		return ""
	}
	base, _ := language.Make(locale).Base()
	return base.String()
}

// TMDBLanguage projects a locale to TMDB's language-region parameter.
func TMDBLanguage(locale string) string {
	tag := language.Make(locale)
	base := Base(locale)
	if region, confidence := tag.Region(); confidence == language.Exact {
		return base + "-" + region.String()
	}
	if script, confidence := tag.Script(); base == "zh" && confidence == language.Exact {
		switch script.String() {
		case "Hant":
			return "zh-TW"
		case "Hans":
			return "zh-CN"
		}
	}
	return base
}

type Preference struct {
	Locale, Original string
}

func New(locale, original string) Preference {
	return Preference{Locale: Locale(locale), Original: Locale(original)}
}

// Rank orders candidates by locale, then textless artwork, then the
// original language. The canonical path takes priority over the last two ranks.
func (p Preference) Rank(value string) int {
	if value == "" {
		return 1
	}
	locale := Locale(value)
	if locale != "" {
		if match(p.Locale, locale) {
			return 2
		}
		if match(p.Original, locale) {
			return -1
		}
	}
	return -2
}

func match(want, candidate string) bool {
	if want == "" || Base(want) != Base(candidate) {
		return false
	}
	ws, wc := language.Make(want).Script()
	cs, cc := language.Make(candidate).Script()
	return wc != language.Exact || cc != language.Exact || ws == cs
}

// Pick returns the selected path and its index, or -1 for a pinned or
// canonical path. Scores break ties within a language tier.
func Pick[T any](p Preference, items []T, pin, canonical string, candidate func(T) (path, locale string, score int)) (string, int) {
	if pin != "" {
		return pin, -1
	}
	best, index, rank, score := canonical, -1, 0, 0
	if canonical == "" {
		rank = -2
	}
	for i, item := range items {
		path, locale, weight := candidate(item)
		if path == "" {
			continue
		}
		r := p.Rank(locale)
		if r > rank || (r == rank && index >= 0 && weight > score) {
			best, index, rank, score = path, i, r, weight
		}
	}
	return best, index
}

// PickBackdrop selects a textless backdrop, since apps draw the title or its
// logo over it: the canonical one when it is textless, else the first of
// items, which TMDB lists best rated first. Pick decides when none is textless.
func PickBackdrop[T any](p Preference, items []T, canonical string, candidate func(T) (path, locale string, score int)) string {
	best := ""
	for _, item := range items {
		path, locale, _ := candidate(item)
		if path == "" || locale != "" {
			continue
		}
		if path == canonical {
			return path
		}
		if best == "" {
			best = path
		}
	}
	if best != "" {
		return best
	}
	best, _ = Pick(p, items, "", canonical, candidate)
	return best
}

// PickPoster selects a poster that carries the title, since apps write no
// title under it: one in the viewer's language, then one in the original
// language, then the canonical one. A textless poster is the last resort,
// even when it is the canonical one.
func PickPoster[T any](p Preference, items []T, canonical string, candidate func(T) (path, locale string, score int)) string {
	best, rank, score := "", 0, 0
	if canonical != "" {
		best, rank = canonical, 2
	}
	// The provider names the language of the canonical poster only when it
	// lists it; a poster it does not list carries text in another language.
	for _, item := range items {
		if path, locale, _ := candidate(item); path != "" && path == canonical && locale == "" {
			rank = 1
		}
	}
	for _, item := range items {
		path, locale, weight := candidate(item)
		if path == "" {
			continue
		}
		r := 0
		switch {
		case locale == "":
			r = 1
		case match(p.Locale, Locale(locale)):
			r = 4
		case match(p.Original, Locale(locale)):
			r = 3
		}
		if r > rank || (r == rank && r >= 3 && weight > score) {
			best, rank, score = path, r, weight
		}
	}
	return best
}

// SameRegion accepts the locale's country ("fr" means France), a country
// within its region ("es-419" includes Mexico), or an unspecified country.
func (p Preference) SameRegion(country string) bool {
	if country == "" || p.Locale == "" {
		return true
	}
	region, _ := language.Make(p.Locale).Region()
	image, err := language.ParseRegion(country)
	return err == nil && region.Contains(image)
}

// LogoRank gives the viewer's region priority over an unspecified country,
// then the original language and textless artwork. Negative ranks reject a
// different country's title in the viewer's language, unless it is the original.
func (p Preference) LogoRank(locale, country string) int {
	if locale == "" {
		return 1
	}
	tag := Locale(locale)
	viewer := match(p.Locale, tag)
	switch {
	case viewer && country == "":
		return 3
	case viewer && p.SameRegion(country):
		return 4
	case match(p.Original, tag):
		return 2
	case viewer:
		return -1
	}
	return 0
}

// PickLogo uses the stored path as a last resort unless explicitly rejected.
func PickLogo[T any](p Preference, items []T, canonical string, candidate func(T) (path, locale, country string)) string {
	best, rank := canonical, 0
	for _, item := range items {
		path, locale, country := candidate(item)
		if path == "" {
			continue
		}
		r := p.LogoRank(locale, country)
		if r < 0 && path == canonical && rank == 0 {
			best = ""
		}
		if r > rank {
			best, rank = path, r
		}
	}
	return best
}
