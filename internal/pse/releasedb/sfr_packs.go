package releasedb

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
)

const sfrPackProgress = "sfr_pack_progress"

// PostgreSQL distinguishes an explicit JSON null from an absent field.
const sfrNoEpisodeSQL = `COALESCE((parsed_data->'episodes')::jsonb,'null') IN ('null','[]','""')`

func sfrSeasonOnePack(r sfrRow, info core.ReleaseInfo) bool {
	if !sfrSeasonOnePackName(info) || !slices.Equal(sfrNumbers(r.Seasons), []int{1}) {
		return false
	}
	// sfrFirstEpisode already validated the SFR episode JSON.
	return len(sfrNumbers(r.Episodes)) == 0
}

func sfrSeasonOnePackName(info core.ReleaseInfo) bool {
	return info.FullSeason && slices.Equal(info.Seasons, []int{1}) &&
		len(info.Episodes) == 0 && len(info.AbsoluteEpisodes) == 0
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
