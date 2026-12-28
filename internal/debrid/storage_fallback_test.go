package debrid

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestStorageFallbackReservations(t *testing.T) {
	now := time.Now()
	db := store.OpenTest(t)
	svc := &Service{db: db, now: func() time.Time { return now }}
	ctx := t.Context()
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	sent := 0
	submit := func(key, hash string, outcome error) error {
		run, cancel := context.WithCancel(ctx)
		defer cancel()
		attempt := fallbackAttempt{s: svc, key: key, hash: hash}
		return SubmitStorageFallback(context.WithValue(run, storageFallback{}, attempt), hash, "vpn", func() error {
			// Even a process exit during the call must leave a durable reservation.
			var n int
			if err := db.QueryRow("SELECT COUNT(*) FROM debrid_storage_fallbacks WHERE info_hash=? AND confirmed_until=0", hash).Scan(&n); err != nil || n != 1 {
				t.Fatal("missing reservation before POST", n, err)
			}
			sent++
			cancel()
			return outcome
		})
	}
	if err := submit("title", a, core.ErrDownloadRefused); !errors.Is(err, core.ErrDownloadRefused) {
		t.Fatal(err)
	}
	if err := submit("title", a, nil); err != nil || sent != 2 {
		t.Fatal("definite refusal retained a reservation", sent, err)
	}
	if err := submit("title", b, nil); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 2 {
		t.Fatal("duplicate title", sent, err)
	}
	now = now.Add(queuedTTL + time.Minute)
	if err := submit("title", a, core.ErrSubmissionUncertain); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
		t.Fatal("expired confirmed reservation", sent, err)
	}
	now = now.Add(24 * time.Hour)
	for key, hash := range map[string]string{"title": b, "other": a} {
		if err := submit(key, hash, nil); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
			t.Fatal("lost uncertain transfer", sent, err)
		}
	}
	if _, err, found := svc.recoverFallback(ctx, "title", "", core.Release{Protocol: core.ProtocolUsenet}); !found || !errors.Is(err, core.ErrNotSubmitted) {
		t.Fatal("NZB retry bypassed reserved title", found, err)
	}
	// The legacy playback path and other nodes must honor the same fence.
	source := libnupSourceKey("torrent", a, nil, "")
	if _, _, err := svc.reserveLibnup(ctx, nil, nil, "test", source, "{}", nil); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("Libnup ignored an uncertain native fallback", err)
	}
	if _, err := db.Exec("INSERT INTO libnup_submissions(account,source_key) VALUES(?,?)", "test", libnupSourceKey("torrent", b, nil, "")); err != nil {
		t.Fatal(err)
	}
	if err := submit("other", b, nil); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
		t.Fatal("native fallback ignored a concurrent Libnup reservation", err, sent)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := submit("other", b, nil); !errors.Is(err, core.ErrNotSubmitted) || errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
		t.Fatal("submitted without persistence", sent, err)
	}
}

func TestStorageFallbackPreCommitFailure(t *testing.T) {
	db := store.OpenTest(t)
	attempt := fallbackAttempt{s: &Service{db: db, now: time.Now}, key: "title", hash: strings.Repeat("a", 40)}
	ctx := context.WithValue(t.Context(), storageFallback{}, attempt)
	sent := 0
	submit := func() error {
		return SubmitStorageFallback(ctx, attempt.hash, "vpn", func() error {
			sent++
			return nil
		})
	}
	// Break the INSERT's source check after the transaction and lock succeed.
	if _, err := db.Exec("ALTER TABLE libnup_submissions RENAME TO unavailable_submissions"); err != nil {
		t.Fatal(err)
	}
	if err := submit(); !errors.Is(err, core.ErrNotSubmitted) || errors.Is(err, core.ErrSubmissionUncertain) || sent != 0 {
		t.Fatal("failed reservation must allow a retry without a POST", sent, err)
	}
	if _, err := db.Exec("ALTER TABLE unavailable_submissions RENAME TO libnup_submissions"); err != nil {
		t.Fatal(err)
	}
	if err := submit(); err != nil || sent != 1 {
		t.Fatal("reservation did not recover", sent, err)
	}
}

func TestStorageFallbackRacesBook(t *testing.T) {
	db := store.OpenTest(t)
	ctx := t.Context()
	if _, err := db.Exec(`CREATE TABLE book_claims(source_key TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	svc := &Service{db: db, now: time.Now}
	svc.opts.HydranosBookInUse = func(ctx context.Context, tx *sql.Tx, source string) (bool, error) {
		var n int
		err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM book_claims WHERE source_key=?", source).Scan(&n)
		return n > 0, err
	}
	reserve := func(hash string) error {
		return svc.ReserveBookFallback(ctx, hash, func(tx *sql.Tx, source string) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO book_claims VALUES(?)", source)
			return err
		})
	}
	video := func(hash string) error {
		a := fallbackAttempt{s: svc, key: "video", hash: hash}
		return a.reserve(ctx, "vpn", "playback")
	}
	hash := strings.Repeat("a", 40)
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, f := range []func(string) error{reserve, video} {
		go func() { <-start; done <- f(hash) }()
	}
	close(start)
	a, b := <-done, <-done
	if (a == nil) == (b == nil) {
		t.Fatalf("want exactly one winner, got %v and %v", a, b)
	}
	// The losing node must still be blocked after reconnecting.
	if err := reserve(hash); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal("book retry ignored source", err)
	}
	if err := video(hash); !errors.Is(err, core.ErrDownloadQueued) && !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("native retry ignored source", err)
	}
	other := strings.Repeat("b", 40)
	if _, err := db.Exec("INSERT INTO libnup_submissions(account,source_key) VALUES(?,?)", "account", libnupSourceKey("torrent", other, nil, "")); err != nil {
		t.Fatal(err)
	}
	if err := reserve(other); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal("book ignored competing Libnup submission", err)
	}
}
