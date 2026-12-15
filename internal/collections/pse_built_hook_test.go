package collections_test

import (
	"sync/atomic"
	"testing"
)

func TestBuiltHookSkipsUnchangedRebuild(t *testing.T) {
	e := newEnv(t)
	var calls atomic.Int32
	e.svc.SetBuiltHook(func() { calls.Add(1) })
	saved, err := e.svc.CreateSpec(e.ctx, spec("Hook", "movie", catalogSource()))
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() == 0 {
		t.Fatal("la première construction n'a pas invalidé les caches")
	}
	before := calls.Load()
	if _, err := e.svc.Rebuild(e.ctx, saved.ID); err != nil {
		t.Fatal(err)
	}
	if got := calls.Load(); got != before {
		t.Fatalf("reconstruction à membres identiques : %d invalidations de plus", got-before)
	}
}
