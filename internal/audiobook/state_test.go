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
