package app

import (
	"slices"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

// Un titre disparu reste exempté quelques relectures ; désactiver la
// bibliothèque le retire aussitôt.
func TestPSELangGrace(t *testing.T) {
	libs := []core.LibraryID{7}
	keys := []core.RatingKey{core.MovieKey(1), core.MovieKey(2)}
	s := pseLangState{}.next(libs, keys)
	for i := 1; i < pseLangGrace; i++ {
		s = s.next(libs, keys[:1])
		if !slices.Equal(s.keys, keys) || s.removals != 0 {
			t.Fatalf("relecture %d : %v, retraits %d", i, s.keys, s.removals)
		}
	}
	if s = s.next(libs, keys[:1]); !slices.Equal(s.keys, keys[:1]) || s.removals != 1 {
		t.Fatalf("après le délai : %v, retraits %d", s.keys, s.removals)
	}
	if s = s.next(nil, nil); len(s.keys) != 0 || s.removals != 2 {
		t.Fatalf("désactivée : %v, retraits %d", s.keys, s.removals)
	}
}

// La console compte comme les applications.
func TestPSELibraryScopeFilterOptions(t *testing.T) {
	f := pseLibraryFilter(core.Filter{PSELangFree: true}, 999)
	if !f.PSELangFree || f.PSESources != "" {
		t.Fatalf("%+v", f)
	}
}
