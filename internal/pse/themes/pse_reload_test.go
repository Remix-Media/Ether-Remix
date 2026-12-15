package themes

import (
	"errors"
	"testing"
)

func TestReloadKeepsStateWhenCollectionsFail(t *testing.T) {
	s, cols := newTest(t)
	if err := s.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	before := len(s.titles)
	s.mu.RUnlock()
	if before == 0 {
		t.Fatal("pas de collections chargées")
	}
	cols.listErr = errors.New("base occupée")
	if err := s.Reload(t.Context()); err == nil {
		t.Fatal("l'erreur de lecture des collections a été avalée")
	}
	s.mu.RLock()
	after := len(s.titles)
	s.mu.RUnlock()
	if after != before {
		t.Fatalf("état remplacé par une liste vide : %d -> %d", before, after)
	}
}
