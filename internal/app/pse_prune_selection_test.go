package app

import (
	"context"
	"log/slog"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/frenchcat"
	"github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestPruneSelectionOnlyWhenCriteriaChange(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: store.OpenTest(t), cfg: cfg, log: slog.Default()}
	t.Cleanup(frenchcat.Override(frenchcat.Settings{}))
	t.Cleanup(releasedb.OverridePlayable(releasedb.NewPlayable(1, "min=720", false)))
	key := core.MovieKey(42)
	// Simule une référence rejetée restée en base (ancienne écriture sans filtre).
	insertRejected := func() {
		name := "Film.2026.FRENCH.480p.WEB-DL"
		old := a.releaseLibrary()
		old.Accept = nil
		if err := old.Save(ctx, key, []core.Release{{ID: name, Name: name, Protocol: core.ProtocolHTTP, StreamURL: "https://source.test/f", Info: releaseparse.Parse(name)}}); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		var n int
		if err := a.db.QueryRow(`SELECT COUNT(*) FROM pse_release_library`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	insertRejected()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if sig := a.pruneSelectionIfChanged(canceled, "", nil, 0); sig != "" || count() != 1 {
		t.Fatalf("failed pass remembered: sig=%q rows=%d", sig, count())
	}
	sig := a.pruneSelectionIfChanged(ctx, "", nil, 0)
	if sig == "" || count() != 0 {
		t.Fatalf("first pass: sig=%q rows=%d", sig, count())
	}
	insertRejected()
	if again := a.pruneSelectionIfChanged(ctx, sig, nil, 0); again != sig || count() != 1 {
		t.Fatalf("unchanged criteria re-scanned: rows=%d", count())
	}
	changed := a.pruneSelectionIfChanged(ctx, sig, []core.RatingKey{core.MovieKey(7)}, 0)
	if changed == sig || count() != 0 {
		t.Fatalf("changed criteria ignored: rows=%d", count())
	}
	if a.pseSelectionSignature([]core.RatingKey{3, 1}, 0) != a.pseSelectionSignature([]core.RatingKey{1, 3}, 0) {
		t.Fatal("signature depends on exemption order")
	}
}
