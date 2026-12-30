package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/experience"
)

// A watchlist keeps a copy of each title from the day it was added. The page
// shows the catalogue's current title instead, also for one that is not out yet,
// and falls back on the copy for a title the catalogue doesn't hold.
func TestWatchlistPageShowsCurrentTitles(t *testing.T) {
	a := setupTestAppOwner(t)
	owner, err := a.users.Owner(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(24 * time.Hour)
	want := map[core.RatingKey]string{}
	for id, tt := range map[int64]struct {
		released time.Time
		stored   bool
	}{
		93201: {now.AddDate(-1, 0, 0), true},
		93202: {now.AddDate(0, 0, 40), true},
		93203: {now.AddDate(-1, 0, 0), false},
	} {
		title := core.Title{Key: core.MovieKey(id), Type: core.TypeMovie, IDs: core.IDs{TMDB: id}, Title: "Saved title", Released: tt.released, Year: tt.released.Year()}
		saved, err := json.Marshal(title)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.ExecContext(t.Context(), `INSERT INTO watchlist_items(user_id,item_key,title,added,source) VALUES(?,?,?,?,'local')`, owner.ID, int64(title.Key), string(saved), now.Unix()); err != nil {
			t.Fatal(err)
		}
		want[title.Key] = title.Title
		if tt.stored {
			title.Title, title.PosterPath = "Current title", "/current.jpg"
			if err := a.catalog.UpsertTitle(t.Context(), title, true); err != nil {
				t.Fatal(err)
			}
			want[title.Key] = title.Title
		}
	}
	page, err := a.watchlistPage(experience.Visibility{})(t.Context(), owner, 0, 50, "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Keys) != len(want) {
		t.Fatalf("%d titles, want %d", len(page.Keys), len(want))
	}
	for key, title := range want {
		if got := page.Titles[key]; got.Title != title || (title == "Current title") != (got.PosterPath == "/current.jpg") {
			t.Errorf("%s: %q with poster %q, want %q", key, got.Title, got.PosterPath, title)
		}
	}
}
