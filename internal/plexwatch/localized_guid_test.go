package plexwatch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	_ "github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/plexguid"
)

func TestLocalizedGUIDRetryWithoutReimport(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, 42)
	h.connect(t, 2, 42, 1)
	key := core.MovieKey(101)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"MediaContainer":{"Metadata":[{"guid":"plex://movie/%s","type":"movie","title":"Léon: The Professional","year":1994,"Guid":[{"id":"tmdb://101"}]}]}}`, hexA)
	}))
	defer srv.Close()
	resolver := plexguid.New(h.db, plexguid.Options{BaseURL: srv.URL, Token: func() string { return "fixture" }})
	defer resolver.Close()
	h.svc.guid = resolver
	if _, err := h.db.Exec(`INSERT INTO catalog_titles(key,type,tmdb_id,title,year) VALUES(?,'movie',101,'Léon',1994)`, int64(key)); err != nil {
		t.Fatal(err)
	}
	if err := h.st.Scrobble(ctx, 2, key); err != nil {
		t.Fatal(err)
	}
	h.deliverAll(t)
	wantWrites(t, h)
	var next int64
	if err := h.db.QueryRow("SELECT next_attempt FROM state_sync_journal WHERE last_error='missing_guid'").Scan(&next); err != nil || next != h.clock.Now().Add(plexguid.WatchSyncMissTTL).UnixNano() {
		t.Fatalf("next=%d err=%v", next, err)
	}
	if _, err := h.db.Exec(`UPDATE catalog_titles SET english_title='Léon: The Professional' WHERE key=?`, int64(key)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec("UPDATE state_sync_journal SET dead=1 WHERE last_error='missing_guid'"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.Retry(ctx, 2, 42); err != nil {
		t.Fatal(err)
	}
	h.deliverAll(t)
	wantWrites(t, h)
	if _, err := h.db.Exec("UPDATE plexguid_mappings SET checked_at=? WHERE rating_key=?", time.Now().Add(-plexguid.WatchSyncMissTTL).Unix(), int64(key)); err != nil {
		t.Fatal(err)
	}
	if got, err := resolver.Resolve(ctx, key); err != nil || got != "" {
		t.Fatalf("regular cache=%q err=%v", got, err)
	}
	h.clock.Add(plexguid.WatchSyncMissTTL)
	h.deliverAll(t)
	wantWrites(t, h, "scrobble "+hexA+" ")
}

func TestRecoveredGUIDPreservesNewerPlexPosition(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, 42)
	h.connect(t, 2, 42, 1)
	key := core.MovieKey(101)
	if err := h.st.Progress(ctx, 2, key, 10*time.Minute, time.Hour, "paused"); err != nil {
		t.Fatal(err)
	}
	h.deliverAll(t)
	wantWrites(t, h)
	h.clock.Add(time.Minute)
	h.plex.play(hexA, "movie", 1200000, h.clock.Now())
	h.guid.add(key, hexA)
	if _, err := h.svc.Retry(ctx, 2, 42); err != nil {
		t.Fatal(err)
	}
	h.deliverAll(t)
	wantWrites(t, h)
	var delivered int
	if err := h.db.QueryRow("SELECT count(*) FROM state_sync_journal WHERE delivered_at>0").Scan(&delivered); err != nil || delivered != 1 {
		t.Fatalf("delivered=%d err=%v", delivered, err)
	}
}
