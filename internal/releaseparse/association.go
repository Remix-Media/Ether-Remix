package releaseparse

import (
	"regexp"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

var associationYearRange = regexp.MustCompile(`(?:19|20)\d{2}[ ._-]*[-–][ ._-]*(?:19|20)\d{2}`)

// AssociationReason validates the identity of a source answer before indexing.
// Query identifiers (including identifiers echoed by addons) are not evidence.
// An empty result means corroborated identity, not playback availability.
func AssociationReason(req core.SearchRequest, r core.Release) string {
	if IsPlaceholderResult(r.Name) {
		return "placeholder"
	}
	names := append([]string{req.Title, req.OriginalTitle, req.EnglishTitle}, req.AlternativeTitles...)
	info := PSETitleWithNumber(Parse(r.Name), names...) // PSE-HOOK: nombre final du titre lu comme une année - voir docs/pse/FORK.fr.md
	same, conflict := CompareTitleIDs(r.ReportedTitleIDs(), req.IDs)
	if conflict {
		return "identifier_conflict"
	}
	if req.Type != core.TypeMovie && req.Type != core.TypeEpisode && req.Type != core.TypeShow {
		return "unknown_media"
	}
	if req.Type == core.TypeMovie {
		if associationYearRange.MatchString(r.Name) {
			return "ambiguous_collection"
		}
		if r.Category/1000 == 5 || ((len(info.Episodes) > 0 || info.FullSeason) && !(r.AlkoAudioCodec && TrustedAlkoAssociation(req, r) && AlkoAudioCodec(req, r))) {
			return "media_type_conflict"
		}
	} else if r.Category/1000 == 2 {
		return "media_type_conflict"
	}
	// PSE-HOOK: un fichier lié à un numéro par la source ne vaut que pour lui,
	// quoi que dise son nom.
	if req.Type == core.TypeEpisode && r.AlkoEpisode > 0 && TrustedAlkoAssociation(req, r) {
		if r.AlkoSeason != req.Season || r.AlkoEpisode != req.Episode {
			return "episode_conflict"
		}
		return ""
	}
	titleOK := false
	for _, name := range names {
		if name != "" && associationTitleMatches(info.Title, name) {
			titleOK = true
			break
		}
	}
	if req.Type == core.TypeMovie {
		// No fuzzy subtitle, region or pack fallback for persistent associations.
		// Bilingual filenames may contain both complete catalogue titles.
		if req.Title != "" && req.OriginalTitle != "" && !TitlesMatch(req.Title, req.OriginalTitle) {
			titleOK = titleOK || associationTitleMatches(info.Title, req.Title+" "+req.OriginalTitle) || associationTitleMatches(info.Title, req.OriginalTitle+" "+req.Title)
		}
	}
	// PSE-HOOK: the Alkodiques API supplies verified TMDB associations.
	// Only this built-in file source may omit filename title/year evidence.
	trustedAlko := TrustedAlkoAssociation(req, r)
	if !titleOK && !trustedAlko {
		return "unconfirmed_title"
	}
	if req.Type == core.TypeMovie {
		if info.Year != 0 && req.Year != 0 && info.Year != req.Year && !(trustedAlko && r.AlkoMovieYear == req.Year && AlkoAdjacentMovie(req, info)) {
			return "year_conflict"
		}
		if !trustedAlko && (info.Year == 0 || req.Year == 0) {
			return "unconfirmed_year"
		}
	} else {
		if !SeriesYearMatches(PSEEpisodeSeriesYear(r.Name, info), req.Year) { // PSE-HOOK: nombre final du titre lu comme une année - voir docs/pse/FORK.fr.md
			return "year_conflict"
		}
		// Yearless episode filenames need a successful local namesake check.
		// A catalogue year alone is not evidence about the source answer.
		if !same && (req.Year == 0 || (PSEEpisodeSeriesYear(r.Name, info) == 0 && (req.Type != core.TypeEpisode || !req.SeriesIdentityChecked))) { // PSE-HOOK: nombre final du titre lu comme une année - voir docs/pse/FORK.fr.md
			return "unconfirmed_series_year"
		}
		if req.Type == core.TypeEpisode && (info.FullSeason || len(info.Episodes) != 1 || !EpisodeMatchesNumbering(info, req.Season, req.Episode, AnimeSearchEpisode(req))) {
			return "episode_conflict"
		}
	}
	return ""
}

// AssociationTitleKey keeps subtitles, territories and sequel numbers while
// ignoring punctuation and spacing. Namesake checks must use the same key.
func AssociationTitleKey(name string) string {
	return strings.ReplaceAll(NormalizeTitle(name), " ", "")
}

func associationTitleMatches(a, b string) bool {
	key := AssociationTitleKey(a)
	return key != "" && key == AssociationTitleKey(b)
}

// TrustedAlkoAssociation is restricted to the built-in verified API source.
// Echoed search identifiers and other HTTP providers are not evidence.
func TrustedAlkoAssociation(req core.SearchRequest, r core.Release) bool {
	return r.IndexerID == "remix-alko" && core.IsVerifiedFile(r) && r.InfoHash == "" && r.MagnetURL == "" &&
		r.ReportedTitleIDs().TMDB > 0 && r.ReportedTitleIDs().TMDB == req.IDs.TMDB
}

// AlkoAdjacentMovie exige le titre normalisé complet et une seule année d’écart.
func AlkoAdjacentMovie(q core.SearchRequest, info core.ReleaseInfo) bool {
	if q.Type != core.TypeMovie || q.Year <= 0 || info.Year <= 0 || (q.Year != info.Year+1 && q.Year != info.Year-1) {
		return false
	}
	n := NormalizeTitle(info.Title)
	return n != "" && (n == NormalizeTitle(q.Title) || n == NormalizeTitle(q.OriginalTitle))
}

// TrustedAlkoNumbering reports the producer methods that establish the episode
// without the number written in the filename. The absolute group method is
// left out until playback confirms its numbering.
func TrustedAlkoNumbering(method string) bool {
	return method == "unified_tmdb_episode_title" || method == "unified_tmdb_alternate_relative_group"
}

// AlkoLabel conserve tous les mots du titre, y compris les articles et les nombres.
func AlkoLabel(s string) string { return strings.Join(normalizeTitleFields(s), " ") }

var audioCodec = regexp.MustCompile(`(?i)\b([57]\.1)x265\b`)

// AlkoAudioCodec vérifie que le seul numéro apparent disparaît en séparant
// les canaux audio du codec. Conserver le nom d'origine pour la lecture.
func AlkoAudioCodec(q core.SearchRequest, r core.Release) bool {
	if q.Type != core.TypeMovie || q.Year <= 0 || !audioCodec.MatchString(r.Name) {
		return false
	}
	info := Parse(r.Name)
	if info.Year != q.Year || len(info.Seasons) != 1 || info.Seasons[0] != 1 || len(info.Episodes) != 1 || info.Episodes[0] != 265 || info.FullSeason {
		return false
	}
	clean := Parse(audioCodec.ReplaceAllString(r.Name, "${1}.x265"))
	t := AlkoLabel(clean.Title)
	return clean.Year == q.Year && t != "" && (t == AlkoLabel(q.Title) || t == AlkoLabel(q.OriginalTitle)) && !clean.FullSeason && len(clean.Episodes) == 0 && len(clean.Seasons) == 0 && len(clean.AbsoluteEpisodes) == 0
}
