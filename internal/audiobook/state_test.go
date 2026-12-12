package audiobook

import (
	"context"
	"errors"
	"github.com/braedonsaunders/ether/internal/store"
	"math"
	"testing"
)

func TestAudiobookStateIsolationResumeAndConflicts(t *testing.T) {
	ctx := context.Background()
	db, e := store.OpenMemory(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Store{db}
	initial, e := s.Get(ctx, 1, "book")
	if e != nil {
		t.Fatal(e)
	}
	initial.Part = 1
	initial.Position = 23
	initial.Speed = 1.25
	initial.Bookmarks = []Bookmark{{ID: "one", Name: "Passage", Part: 0, Position: 7}}
	saved, e := s.Save(ctx, 1, "book", initial)
	if e != nil {
		t.Fatal(e)
	}
	// A new Store models another device/restart on the same persisted database.
	restored, e := (Store{db}).Get(ctx, 1, "book")
	if e != nil || restored.Part != 1 || restored.Position != 23 || restored.Speed != 1.25 || len(restored.Bookmarks) != 1 {
		t.Fatalf("resume: %+v %v", restored, e)
	}
	other, _ := s.Get(ctx, 2, "book")
	if other.Revision != 0 || other.Position != 0 || len(other.Bookmarks) != 0 {
		t.Fatal("viewer state leaked")
	}
	if _, e = s.Save(ctx, 1, "book", initial); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale device accepted: %v", e)
	}
	saved.Part = 2
	saved.Position = 1
	if _, e = s.Save(ctx, 1, "book", saved); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []float64{-1, math.Inf(1), math.NaN()} {
		saved.Position = bad
		if _, e = s.Save(ctx, 1, "book", saved); !errors.Is(e, ErrInvalid) {
			t.Fatal("invalid position accepted")
		}
	}
}
func TestAudiobookGlobalPosition(t *testing.T) {
	n, ok := GlobalPosition([]float64{90, 120, 60}, 2, 11)
	if !ok || n != 221 {
		t.Fatal(n, ok)
	}
	if _, ok = GlobalPosition([]float64{0, 120}, 1, 11); ok {
		t.Fatal("unknown duration fabricated")
	}
	if _, ok = GlobalPosition([]float64{90}, 1, 0); ok {
		t.Fatal("invalid part accepted")
	}
}

func TestAudiobookViewerLifecycle(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	s := Store{db}
	for _, row := range []struct {
		user int64
		book string
		pos  float64
	}{{1, "shared", 10}, {1, "unique", 20}, {2, "shared", 30}, {3, "other", 40}} {
		if _, err := s.Save(ctx, row.user, row.book, State{Speed: 1, Position: row.pos}); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.MergeViewer(ctx, tx, 1, 2); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for book, pos := range map[string]float64{"shared": 30, "unique": 20} {
		got, err := s.Get(ctx, 2, book)
		if err != nil || got.Position != pos {
			t.Fatalf("merged %s: %+v %v", book, got, err)
		}
	}
	old, _ := s.Recent(ctx, 1)
	if len(old) != 0 {
		t.Fatal("source viewer state remained")
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.PurgeViewer(ctx, tx, 2); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	remaining, _ := s.Recent(ctx, 2)
	if len(remaining) != 0 {
		t.Fatal("purged viewer state remained")
	}
	other, _ := s.Get(ctx, 3, "other")
	if other.Position != 40 {
		t.Fatal("unrelated viewer changed")
	}
}
