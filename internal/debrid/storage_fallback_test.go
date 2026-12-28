package debrid

import (
	"context"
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
	if err := submit("other", b, nil); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
		t.Fatal("submitted without persistence", sent, err)
	}
}
