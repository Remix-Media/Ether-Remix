package playback

import (
	"strconv"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

// pseSeriesYear est l'année de série lue dans le nom d'une release, sauf
// quand ce nombre termine le titre de la série (« Blade.Runner.2099 » pour
// « Blade Runner 2099 ») : le nom confirme alors la série elle-même, et
// l'année attendue est rendue.
func pseSeriesYear(rel core.Release, title *core.Title) int {
	year := releaseparse.EpisodeSeriesYear(rel.Name, rel.Info.Year)
	if title.ShowYear <= 0 {
		return year
	}
	info := releaseparse.PSETitleWithNumber(rel.Info, title.ShowTitle, title.ShowOriginalTitle, title.ShowEnglishTitle)
	number := year
	if number <= 0 {
		// Ether keeps future four-digit numbers in the parsed title. Only that
		// suffix may borrow the catalogue year; an ordinary yearless title must
		// retain its ambiguity checks.
		words := strings.Fields(info.Title)
		if len(words) == 0 {
			return year
		}
		number, _ = strconv.Atoi(words[len(words)-1])
		if number < 1900 || number > 2099 {
			return year
		}
	}
	if strings.HasSuffix(info.Title, " "+strconv.Itoa(number)) && releaseparse.TitleMatchesAny(info, title.ShowTitle, append([]string{title.ShowOriginalTitle, title.ShowEnglishTitle}, title.ShowAlternativeTitles...)) {
		return title.ShowYear
	}
	return year
}
