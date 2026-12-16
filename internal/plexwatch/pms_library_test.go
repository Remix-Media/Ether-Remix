package plexwatch

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestPMSBackfillWatchedWithoutHistory(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("library", 100, pmsReceive)
	old := h.clock.Now().Add(-30 * 24 * time.Hour)
	// The current library has watched marks but the playback history is empty.
	f.mu.Lock()
	for _, key := range []int64{101, 102, 111} {
		st := f.stateLocked(1, key)
		st.ViewCount, st.LastViewedAt = 1, flexInt(old.Unix())
	}
	// A manually marked episode need not carry a viewing date.
	f.stateLocked(1, 111).LastViewedAt = 0
	f.stateLocked(1, 103).ViewCount = 1 // library-only title without external IDs
	f.mu.Unlock()
	f.addItem(pmsMetadata{RatingKey: 104, Type: "movie", GUID: "tmdb://550"})
	f.mu.Lock()
	f.stateLocked(1, 104).ViewCount = 1 // undated mark against local progress
	f.mu.Unlock()
	// The newer local unwatch must win over the old library mark.
	if err := h.st.Scrobble(h.ctx, pmsViewer, movieB); err != nil {
		t.Fatal(err)
	}
	if err := h.st.Unscrobble(h.ctx, pmsViewer, movieB); err != nil {
		t.Fatal(err)
	}
	if err := h.st.Progress(h.ctx, pmsViewer, movieC, 10*time.Minute, time.Hour, "stopped"); err != nil {
		t.Fatal(err)
	}
	h.pass()
	if h.localWatched(movieA) || h.localWatched(episodeE) {
		t.Fatal("incremental sync scanned old library marks")
	}
	for repeat := 0; repeat < 2; repeat++ {
		if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 1); err != nil {
			t.Fatal(err)
		}
		h.pass()
		got, err := h.svc.Server(h.ctx, srv.ID)
		if err != nil || got.Viewers[0].InBackfill.Running || got.Viewers[0].InBackfill.DoneAt == 0 {
			t.Fatalf("full import did not finish: %+v, %v", got, err)
		}
		if !h.localWatched(movieA) || !h.localWatched(episodeE) || h.localWatched(movieB) || h.localWatched(movieC) {
			t.Fatal("library import lost marks or overwrote newer/unwatched state")
		}
	}
	var events int
	var first int64
	if err := h.svc.db.QueryRow(`SELECT COUNT(*),COALESCE(MIN(viewed_at),0) FROM state_history WHERE user_id=? AND rating_key=? AND imported=1`, pmsViewer, int64(movieA)).Scan(&events, &first); err != nil {
		t.Fatal(err)
	}
	if events != 1 || first != old.UnixNano() {
		t.Fatalf("dated library mark lost its date or duplicated: %d %d", events, first)
	}
	if err := h.svc.db.QueryRow(`SELECT COUNT(*) FROM state_history WHERE user_id=? AND rating_key=?`, pmsViewer, int64(episodeE)).Scan(&events); err != nil || events != 0 {
		t.Fatalf("undated mark fabricated a playback: %d, %v", events, err)
	}
	if writes := f.takeWrites(); len(writes) != 0 {
		t.Fatalf("receive-only import wrote to Plex: %v", writes)
	}
	unmatched, err := h.svc.Unmatched(h.ctx, srv.ID, pmsViewer, "")
	if err != nil || len(unmatched) != 1 || unmatched[0].Ref != "103" {
		t.Fatalf("library-only unmatched title was lost: %+v, %v", unmatched, err)
	}
}

func TestPMSBackfillLibraryUsesViewerToken(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("accounts", 100, 0)
	f.tokens["kid-library"] = 2
	f.view(2, 111, h.clock.Now()) // PSE-HOOK: le jeton est prouvé par une lecture de ce compte — voir docs/pse/FORK.fr.md
	f.mu.Lock()
	f.stateLocked(1, 101).ViewCount = 1 // owner's mark must never reach the kid
	f.stateLocked(2, 111).ViewCount = 1
	f.mu.Unlock()
	in := PMSMappingInput{UserID: pmsViewer, Direction: pmsReceive, Interval: 5}
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, in); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 2); !errors.Is(err, ErrPMSNeedsToken) {
		t.Fatalf("full import without viewer token = %v", err)
	}
	token := "kid-library"
	in.Token = &token
	if _, err := h.svc.MapAccount(h.ctx, srv.ID, 2, in); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 2); err != nil {
		t.Fatal(err)
	}
	h.pass()
	if !h.localWatched(episodeE) || h.localWatched(movieA) {
		t.Fatal("library watch states were not isolated by account token")
	}
	// A revoked personal token must stop the import rather than report done
	// or silently fall back to the owner's watched library.
	f.mu.Lock()
	delete(f.tokens, token)
	f.mu.Unlock()
	if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 2); err != nil {
		t.Fatal(err)
	}
	h.pass()
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil || got.Problem != "" || got.Viewers[0].Problem != "account_token" || !got.Viewers[0].InBackfill.Running || got.Viewers[0].InBackfill.DoneAt != 0 {
		t.Fatalf("revoked personal token: %+v, %v", got, err)
	}
}

func TestPMSBackfillLibraryResumesAfterRestartAndRateLimit(t *testing.T) {
	h := newPMSHarness(t)
	f, srv := h.server("large-library", 100, pmsReceive)
	for i := 0; i < 510; i++ {
		key := core.MovieKey(int64(100000 + i))
		guid := fmt.Sprintf("tmdb://%d", 100000+i)
		h.guid.forward[key] = guid
		h.catalog.titles[key] = core.Title{Key: key, Type: core.TypeMovie}
		remote := int64(1000 + i)
		f.addItem(pmsMetadata{RatingKey: flexInt(remote), Type: "movie", GUID: guid})
		f.mu.Lock()
		f.stateLocked(1, remote).ViewCount = 1
		f.mu.Unlock()
	}
	// Also exercise the transition from movie to episode sections.
	f.mu.Lock()
	f.stateLocked(1, 111).ViewCount = 1
	f.mu.Unlock()
	if _, err := h.svc.BackfillIn(h.ctx, srv.ID, 1); err != nil {
		t.Fatal(err)
	}
	h.pass()
	got, err := h.svc.Server(h.ctx, srv.ID)
	if err != nil || !got.Viewers[0].InBackfill.Running || got.Viewers[0].InBackfill.Processed != 400 || got.Viewers[0].InBackfill.DoneAt != 0 {
		t.Fatalf("first bounded pass = %+v, %v", got, err)
	}
	// Recreate the service against the same DB, discarding all in-memory state.
	old := h.svc
	h.svc, err = NewServers(ServersOptions{DB: old.db, State: h.st, Sealer: prefixSealer{}, GUID: h.guid, Catalog: h.catalog, Now: h.clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.libraryLimitFor = 1
	f.mu.Unlock()
	h.pass()
	got, err = h.svc.Server(h.ctx, srv.ID)
	if err != nil || got.Viewers[0].Problem != "rate_limited" || !got.Viewers[0].InBackfill.Running || got.Viewers[0].InBackfill.Processed != 400 {
		t.Fatalf("rate-limited import reported success or lost its cursor: %+v %v", got, err)
	}
	h.pass()
	got, err = h.svc.Server(h.ctx, srv.ID)
	if err != nil || got.Viewers[0].InBackfill.Running || got.Viewers[0].InBackfill.Processed != 511 || got.Viewers[0].InBackfill.DoneAt == 0 {
		t.Fatalf("resumed import = %+v, %v", got, err)
	}
	for i := 0; i < 510; i++ {
		if !h.localWatched(core.MovieKey(int64(100000 + i))) {
			t.Fatalf("missing movie %d after restart", i)
		}
	}
	if !h.localWatched(episodeE) {
		t.Fatal("episode section was skipped")
	}
}
