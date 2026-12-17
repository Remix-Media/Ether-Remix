package releasedb

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

const sfrPackProgress = "sfr_pack_progress"

// PostgreSQL distinguishes an explicit JSON null from an absent field.
const sfrNoEpisodeSQL = `COALESCE((parsed_data->'episodes')::jsonb,'null') IN ('null','[]','""')`

func sfrSeasonOnePack(r sfrRow, info core.ReleaseInfo) bool {
	if !sfrSeasonOnePackName(r.Name, info) || !slices.Equal(sfrNumbers(r.Seasons), []int{1}) {
		return false
	}
	// sfrFirstEpisode already validated the SFR episode JSON.
	return len(sfrNumbers(r.Episodes)) == 0
}

const sfrSeasonLabel = `(?:S\d{1,4}|(?:Seasons?|Saison|Stagione|Temporada)[ ._-]*\d{1,4}|\d{1,2}(?:st|nd|rd|th)[ ._-]+Season)`

var (
	sfrSeasonTags = regexp.MustCompile(`(?i)\b` + sfrSeasonLabel + `\b`)
	sfrPackRange  = regexp.MustCompile(`(?i)\b(?:S\d{1,4}S\d{1,4}\b|` + sfrSeasonLabel + `\b[ ._()\[\]]*(?:[+&,/][ ._]*S?\d{1,3}|\d{1,3}[ ._]*(?:[-–—~]|to|à)[ ._]*\d{1,3})\b)`)
)

func sfrSeasonOnePackName(name string, info core.ReleaseInfo) bool {
	if !info.FullSeason || !slices.Equal(info.Seasons, []int{1}) ||
		len(info.Episodes) != 0 || len(info.AbsoluteEpisodes) != 0 || info.Cour != 0 || sfrPackRange.MatchString(name) {
		return false
	}
	// The general parser keeps the first recognized season. Inspect every
	// explicit season marker to catch lists such as S01+S02.
	for _, tag := range sfrSeasonTags.FindAllString(name, -1) {
		if !slices.Equal(releaseparse.Parse("Series."+tag).Seasons, []int{1}) {
			return false
		}
	}
	return true
}

func sfrPackSeriesConfirmed(q core.SearchRequest, name string, info core.ReleaseInfo) bool {
	info = releaseparse.PSETitleWithNumber(info, append([]string{q.Title, q.OriginalTitle, q.EnglishTitle}, q.AlternativeTitles...)...)
	return q.SeriesIdentityChecked || releaseparse.PSEEpisodeSeriesYear(name, info) != 0
}

func (p *pgxSFR) packs(ctx context.Context, after string, private bool, limit int) ([]sfrRow, error) {
	query := sfrSelectSQL + ` AND tmdb_media_type='tv'
  AND (parsed_data->'seasons')::jsonb=$2::jsonb
  AND ` + sfrNoEpisodeSQL + sfrFiltersSQL
	return p.read(ctx, limit, query, after, "[1]", private, limit)
}

// Backfill season packs skipped by versions that only indexed S01E01. Reuse
// the normal import checks and leave the incremental cursor in place.
func (s *Service) sfrBackfillPacks(ctx context.Context, reader sfrReader, cfg SFRSettings) error {
	progress, err := s.st.sfrGet(ctx, sfrPackProgress)
	if err != nil || progress == "done" {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sfrTitlesBudget)
	defer cancel()
	after := strings.TrimPrefix(progress, "after:")
	for range sfrTitlesBatches {
		if err := s.sfrIdle(ctx); err != nil {
			return err
		}
		rows, err := reader.packs(ctx, after, cfg.Private, sfrPage)
		if err != nil {
			return fmt.Errorf("lecture impossible: %w", err)
		}
		if err := s.sfrIdle(ctx); err != nil {
			return err
		}
		if _, err := s.sfrSaveRows(ctx, rows, true); err != nil {
			return err
		}
		if len(rows) < sfrPage {
			return s.st.sfrSet(ctx, sfrPackProgress, "done")
		}
		after = rows[len(rows)-1].ID
		if err := s.st.sfrSet(ctx, sfrPackProgress, "after:"+after); err != nil {
			return err
		}
		if !sleepCtx(ctx, sfrPause) {
			return ctx.Err()
		}
	}
	return nil
}
