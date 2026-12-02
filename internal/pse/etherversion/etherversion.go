// Package etherversion finds the Ether release integrated into Ether-Remix.
// Remix builds carry their own release number (0.2.37-remix.N); components
// that check compatibility with Ether, such as the Vela installer, need the
// upstream version instead (voir docs/pse/FORK.fr.md).
package etherversion

import (
	"io/fs"
	"strings"

	"github.com/braedonsaunders/ether/internal/updater"
)

// Latest returns the newest stable version among the v<version>.md release
// notes of fsys, or "" when there is none.
func Latest(fsys fs.FS) string {
	names, _ := fs.Glob(fsys, "v*.md")
	var latest string
	var latestVersion updater.Semver
	for _, name := range names {
		version := strings.TrimSuffix(strings.TrimPrefix(name, "v"), ".md")
		parsed, err := updater.ParseVersion(version)
		if err != nil || len(parsed.Pre) != 0 {
			continue
		}
		if latest == "" || parsed.Compare(latestVersion) > 0 {
			latest, latestVersion = version, parsed
		}
	}
	return latest
}
