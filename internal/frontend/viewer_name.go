package frontend

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ViewerDisplayName labels authenticated viewers, including invite and code
// sign-ins that don't yet have a username. It never supplies a credential.
func ViewerDisplayName(v *Viewer) string {
	if name := strings.TrimSpace(v.ProfileName); name != "" {
		return name
	}
	if name := strings.TrimSpace(v.Username); name != "" {
		return name
	}
	if title := strings.TrimSpace(v.Title); title != "" {
		return title
	}
	return strconv.FormatInt(v.ID, 10)
}

// ValidProfileName reports whether a trimmed name may label a profile.
func ValidProfileName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 80 && strings.IndexFunc(name, unicode.IsControl) < 0
}
