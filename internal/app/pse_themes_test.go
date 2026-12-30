package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/pse/themes"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestWatchlistLanguageExemptionsSurviveReadFailure(t *testing.T) {
	const base = "https://seerrng.example.invalid"
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": base, "PSE_REQUESTS_KEY": "fixture"})()
	db := store.OpenTest(t)
	th, err := themes.New(t.Context(), db, nil)
	if err != nil {
		t.Fatal(err)
	}
	user := requests.Requester{ID: 7, Server: fmt.Sprintf("%x", sha256.Sum256([]byte(base)))}
	if _, err := th.Create(t.Context(), themes.Library{
		Name: "Suivi", Type: themes.TypeMixed, ContentMode: themes.ContentSeerrWatchlist, AllLanguages: true,
		Users: &core.UserTargets{IDs: []int64{9}}, Visibility: &themes.VisibilityPolicy{Watchlist: &user},
	}); err != nil {
		t.Fatal(err)
	}
	expired, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	if keys, err := th.ReadExemptKeys(expired); !errors.Is(err, context.DeadlineExceeded) || keys != nil {
		t.Fatal(keys, err)
	}
	a := &App{db: db, log: slog.New(slog.DiscardHandler)}
	defer pseRuntimes.Delete(a)
	defer a.pseQuality().Close()
	run := func(want int) {
		t.Helper()
		ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
		defer stop()
		kick, done := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			a.runPSELangExempt(ctx, th, kick)
		}()
		select {
		case kick <- struct{}{}: // The first pass has completed.
			stop()
		case <-ctx.Done():
			t.Fatal("language refresh did not complete")
		}
		<-done
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM pse_lang_exempt").Scan(&count); err != nil || count != want {
			t.Fatalf("exemptions = %d, want %d, err = %v", count, want, err)
		}
	}
	if _, err := db.Exec("INSERT INTO pse_lang_exempt(title_key) VALUES(?)", core.MovieKey(42)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("ALTER TABLE pse_seerr_watchlist_items RENAME TO unavailable_items"); err != nil {
		t.Fatal(err)
	}
	run(1)
	if _, err := db.Exec("ALTER TABLE unavailable_items RENAME TO pse_seerr_watchlist_items"); err != nil {
		t.Fatal(err)
	}
	run(0) // A successful empty read must remove the old exemption.
}
