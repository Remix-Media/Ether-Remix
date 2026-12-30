package requests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

// Watchlists use their own queue. A denied list, a slow page or a requests
// backoff must not stop the other importer from making progress.
func (s *Service) WakeWatchlists() {
	select {
	case s.watchWake <- struct{}{}:
	default:
	}
}

func (s *Service) RunWatchlists(ctx context.Context, selected func() []Requester, changed func(), report func(error)) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	var retry time.Time
	var previous Config
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-s.watchWake:
		}
		c := Load()
		if c.Base != previous.Base || c.Key != previous.Key || c.Enabled != previous.Enabled {
			retry = time.Time{}
			previous = c
		}
		if delay := time.Until(retry); delay > 0 {
			timer.Reset(delay)
			continue
		}
		wait := time.Duration(c.Minutes) * time.Minute
		if c.Enabled {
			run, cancel := context.WithTimeout(ctx, 10*time.Minute)
			delay, err := s.syncWatchlists(run, c, selected, changed)
			cancel()
			if err != nil && ctx.Err() == nil {
				report(err)
			}
			if delay > 0 {
				retry = time.Now().Add(delay)
				wait = max(wait, delay)
			}
		}
		timer.Reset(wait)
	}
}

// Remove only orphaned mirrors. No data in SeerrNG, in the catalogue or in
// the separate request history is changed, even on an empty source list.
func (s *Service) pruneWatchlists(ctx context.Context, c Config, owners []int64) (bool, error) {
	q := ""
	args := []any{}
	if len(owners) == 0 {
		// Most installations do not use watchlists. Avoid taking a write
		// lock on their database every time the regular importer runs.
		var one int
		err := s.db.QueryRowContext(ctx, "SELECT 1 FROM pse_seerr_watchlists LIMIT 1").Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	} else {
		q = " WHERE scope<>? OR owner NOT IN (" + store.Placeholders(len(owners)) + ")"
		args = append(args, c.watchlistScope())
		for _, id := range owners {
			args = append(args, id)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "DELETE FROM pse_seerr_watchlists"+q, args...)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM pse_seerr_watchlist_items"+q, args...); err != nil {
		return false, err
	}
	if Load() != c {
		return false, invalid
	}
	return true, tx.Commit()
}

func (s *Service) syncWatchlists(ctx context.Context, c Config, selected func() []Requester, changed func()) (time.Duration, error) {
	var targets []Requester
	var owners []int64
	for _, r := range selected() {
		if r.matchesWatchlist(c) && !slices.Contains(owners, r.ID) {
			targets = append(targets, r)
			owners = append(owners, r.ID)
		}
	}
	if !c.Enabled || c.Base == "" || c.Key == "" || Load() != c {
		return 0, nil
	}
	pruned, err := s.pruneWatchlists(ctx, c, owners)
	if err != nil {
		return 0, err
	}
	if pruned {
		changed()
	}
	var first error
	for _, r := range targets {
		if Load() != c || ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if !slices.Contains(selected(), r) {
			continue
		}
		keys, readErr := s.readWatchlist(ctx, c, r)
		if Load() != c || ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if !slices.Contains(selected(), r) {
			continue
		}
		updated, err := s.saveWatchlist(ctx, c, r, keys, readErr)
		if err != nil {
			return 0, err
		}
		if updated {
			changed()
		}
		if readErr != nil {
			if first == nil {
				first = fmt.Errorf("SeerrNG #%d: %w", r.ID, readErr)
			}
			var f Failure
			if errors.As(readErr, &f) && (f.Code == 429 || f.Retry > 0) {
				return time.Duration(max(60, f.Retry)) * time.Second, first
			}
		}
	}
	return 0, first
}
