package releasedb

import (
	"slices"

	"github.com/braedonsaunders/ether/internal/core"
)

// SFRPackRequest lets a season 1 pack of the StreamFusion base pass the search
// admission of an episode request, under the same checks as the import: the
// pack is judged against the show (title, year, identity), never against the
// episode number. The resolver then selects the file by its own episode number.
// ok is false for anything else, which keeps the usual episode rules.
func SFRPackRequest(req core.SearchRequest, r core.Release) (core.SearchRequest, bool) {
	if req.Type != core.TypeEpisode || req.Season != 1 || r.IndexerID != core.SFRSearchIndexerID ||
		r.Protocol != core.ProtocolTorrent || !sfrSeasonOnePackName(r.Name, r.Info) || !slices.Equal(r.Info.Seasons, []int{1}) {
		return req, false
	}
	show := req
	show.Type, show.Season, show.Episode, show.AbsoluteEpisode = core.TypeShow, 0, 0, 0
	if !sfrPackSeriesConfirmed(show, r.Name, r.Info) {
		return req, false
	}
	return show, true
}
