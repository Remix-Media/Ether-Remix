package debrid

import (
	"path"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/releaseparse"
)

func pseClassicPackNumberUncontradicted(filePath string, season int) bool {
	info := releaseparse.Parse(path.Base(strings.ReplaceAll(filePath, "\\", "/")))
	return len(info.Episodes) == 0 && len(info.AbsoluteEpisodes) == 0 &&
		(len(info.Seasons) == 0 || slices.Equal(info.Seasons, []int{season}))
}
