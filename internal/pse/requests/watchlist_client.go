package requests

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

// A short page may reflect new visibility restrictions on the account.
var errWatchlistIncomplete = errors.New("incomplete watchlist")

// Watchlist returns a complete SeerrNG snapshot in server order. A caller
// reconciling removals must keep the previous snapshot on any error.
func (c Client) Watchlist(ctx context.Context, userID int) ([]core.RatingKey, error) {
	// SeerrNG serves 20 items per page and caps the page parameter at 500.
	const pageSize, maxPages = 20, 500
	if userID < 1 || userID > 1_000_000_000 || c.HTTP == nil {
		return nil, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	keys := []core.RatingKey{}
	seen := map[core.RatingKey]bool{}
	total := -1
	for page := 1; page <= maxPages; page++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var data struct {
			Page, TotalPages int
			TotalResults     *int
			Results          []struct {
				MediaType string
				TMDBID    int64
			}
		}
		path := fmt.Sprintf("user/%d/watchlist?page=%d", userID, page)
		err := c.call(ctx, path, nil, &data)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		if data.Page != page || data.TotalResults == nil || data.Results == nil {
			return nil, invalid
		}
		n := *data.TotalResults
		if n < 0 || n > pageSize*maxPages || (total >= 0 && n != total) {
			return nil, invalid
		}
		total = n
		// SeerrNG applies maturity filters after counting. Missing rows could
		// also be a truncated response, so never interpret them as removals.
		want := min(pageSize, total-(page-1)*pageSize)
		if data.TotalPages != max(1, (total+pageSize-1)/pageSize) || len(data.Results) > want {
			return nil, invalid
		}
		if len(data.Results) < want {
			return nil, errWatchlistIncomplete
		}
		for _, item := range data.Results {
			if item.MediaType == "" {
				return nil, invalid
			}
			if item.MediaType != "movie" && item.MediaType != "tv" {
				continue
			}
			// A local item's id is a watchlist row ID, never a TMDB fallback.
			if item.TMDBID < 1 || item.TMDBID >= 1_000_000_000 {
				return nil, invalid
			}
			key := core.MovieKey(item.TMDBID)
			if item.MediaType == "tv" {
				key = core.ShowKey(item.TMDBID)
			}
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
		if page == data.TotalPages {
			return keys, nil
		}
	}
	return nil, invalid
}
