package langtag

import (
	"regexp"
	"strings"
)

// Match whole words, keeping bare AD case-sensitive. Bracketed (ad) and
// [ad] are also recognized by TrackRole, regardless of case.
const (
	roleBoundary     = `[^\pL\pN]`
	descriptionLabel = `audio[ ._-]?d[eé]scriptions?|malvoyante?s?`
)

var (
	descriptionTitle = regexp.MustCompile(`(?:^|` + roleBoundary + `)(?:AD|(?i:` + descriptionLabel + `))(?:$|` + roleBoundary + `)`)
	commentaryTitle  = regexp.MustCompile(`(?i)(?:^|` + roleBoundary + `)commentaires?(?:$|` + roleBoundary + `)`)

	// An AD suffix can repeat a negated description, but it is a separate
	// positive cue after "sans commentaires".
	negatedRole = regexp.MustCompile(`(?i)(?:^|` + roleBoundary + `)(?:sans|ni)` + roleBoundary +
		`+(?:commentaires?\b|(?:ad|` + descriptionLabel + `)\b(?:\s*(?:\(ad\)|\[ad\]))?)`)
)

// Remove only the negated cue before checking both French and English
// labels. "AD (French) sans commentaires" still describes an AD track.
func audioRoleTitles(title string) (string, string) {
	lower := strings.ToLower(title)
	if strings.Contains(lower, "sans") || strings.Contains(lower, "ni") {
		title = negatedRole.ReplaceAllString(title, " ")
		lower = strings.ToLower(title)
	}
	return title, lower
}
