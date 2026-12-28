// Package trashrules reconnaît, dans un nom de release, un doublage québécois
// ou un doublage de France avec les formats français des TRaSH Guides
// (french.json, licence MIT, voir THIRD_PARTY_NOTICES.md).
package trashrules

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dlclark/regexp2"

	"github.com/braedonsaunders/ether/internal/core"
)

//go:embed french.json
var frenchJSON []byte

type rule struct {
	re               *regexp2.Regexp
	negate, required bool
}

var formats = mustCompile(frenchJSON)

func mustCompile(raw []byte) map[string][]rule {
	out, err := compile(raw)
	if err != nil {
		panic("formats TRaSH français : " + err.Error())
	}
	return out
}

func compile(raw []byte) (map[string][]rule, error) {
	var list []core.CustomFormat
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := map[string][]rule{}
	for _, f := range list {
		for _, s := range f.Specifications {
			var pattern string
			if err := json.Unmarshal(s.Fields["value"], &pattern); err != nil {
				return nil, fmt.Errorf("%s : %w", f.Name, err)
			}
			re, err := regexp2.Compile(pattern, regexp2.IgnoreCase)
			if err != nil {
				return nil, fmt.Errorf("%s : %w", f.Name, err)
			}
			re.MatchTimeout = 50 * time.Millisecond
			out[f.Name] = append(out[f.Name], rule{re: re, negate: s.Negate, required: s.Required})
		}
	}
	return out, nil
}

// match suit la règle de Radarr : toutes les conditions requises, et au moins
// une des facultatives s'il y en a.
func match(format, name string) bool {
	optional, matched := false, false
	for _, r := range formats[format] {
		ok, err := r.re.MatchString(name)
		ok = err == nil && ok != r.negate
		if r.required {
			if !ok {
				return false
			}
			continue
		}
		optional, matched = true, matched || ok
	}
	return len(formats[format]) > 0 && (!optional || matched)
}

func anyOf(name string, wanted ...string) bool {
	return slices.ContainsFunc(wanted, func(f string) bool { return match(f, name) })
}

var (
	// multiFrench : TRaSH lit une VFQ dans « MULTi.FRENCH ». Ce nom ne dit pas
	// de quel français il s'agit : la mention est ôtée avant la recherche.
	multiFrench = regexp.MustCompile(`(?i)(^|[^a-z0-9])(multi)[ .]fr(?:a|ench)([^a-z0-9]|$)`)
	// repeatedVFQ : TRaSH lit deux doublages dans « VFQ.VFQ », qui n'en nomme qu'un.
	repeatedVFQ = regexp.MustCompile(`(?i)(^|[^a-z0-9])(vfq)(?:[ .]vfq)+([^a-z0-9]|$)`)
	// Écritures absentes de TRaSH : codes de langue et autres séparateurs.
	quebecExtra = regexp.MustCompile(`(?i)(^|[^\pL\pN])(fr[-_]?ca|multi[^\pL\pN]+can?)($|[^\pL\pN])`)
	franceExtra = regexp.MustCompile(`(?i)(^|[^\pL\pN])fr[-_]?fr($|[^\pL\pN])`)
)

// Quebec : le nom annonce un doublage québécois, sans doublage de France.
func Quebec(name string) bool {
	spaced := multiFrench.ReplaceAllString(words(name), "$1$2$3")
	return (anyOf(spaced, "VFQ", "VQ") || quebecExtra.MatchString(name)) && !France(name)
}

// France : le nom annonce un doublage de France, seul ou avec le québécois.
func France(name string) bool {
	return anyOf(words(name), "VFF", "VF2", "VFI") || franceExtra.MatchString(name)
}

// words : des sites séparent les mots par « _ », que les expressions de TRaSH
// prennent pour une lettre.
func words(name string) string {
	return repeatedVFQ.ReplaceAllString(strings.ReplaceAll(name, "_", " "), "$1$2$3")
}
