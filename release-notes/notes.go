// Package releasenotes makes the tagged Markdown available to release builds.
package releasenotes

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/braedonsaunders/ether/internal/updater"
)

//go:embed v*.md
var files embed.FS

// LatestStableVersion reports the newest stable Ether release represented in
// the source tree. Ether requires the corresponding notes for each release.
func LatestStableVersion() string {
	names, _ := fs.Glob(files, "v*.md")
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

// ForVersion looks up the exact tag on disk. An unversioned build has no notes.
func ForVersion(version string) string {
	filename := "v" + strings.TrimPrefix(version, "v") + ".md"
	if strings.ContainsAny(filename, "/\\") {
		return ""
	}
	b, _ := files.ReadFile(filename)
	return string(b)
}
