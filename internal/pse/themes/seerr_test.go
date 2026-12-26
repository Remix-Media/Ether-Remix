package themes

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestSyncSeerrRoutesFallbackToVostfrLibrary(t *testing.T) {
	ctx := context.Background()
	s, cols := newTest(t)
	vfMovie, vostMovie, vostShow := core.MovieKey(1), core.MovieKey(2), core.ShowKey(3)
	if err := s.SyncSeerr(ctx, cols, []core.RatingKey{vfMovie}, []core.RatingKey{vostMovie, vostShow}); err != nil {
		t.Fatal(err)
	}
	byName := map[string]core.CollectionSpec{}
	for _, sp := range cols.specs {
		byName[sp.Name+"/"+sp.MediaType] = sp
	}
	all, ok := byName[SeerrName+"/movie"]
	if !ok || len(all.Sources[0].Keys) != 2 {
		t.Fatalf("SeerrCatalog films : %+v", all)
	}
	vost, ok := byName[SeerrVostfrName+"/movie"]
	if !ok || len(vost.Sources[0].Keys) != 1 || vost.Sources[0].Keys[0] != vostMovie.String() {
		t.Fatalf("SeerrCatalog · VOSTFR films : %+v", vost)
	}
	if _, ok := byName[SeerrVostfrName+"/show"]; !ok {
		t.Fatal("SeerrCatalog · VOSTFR séries absente")
	}
	var lib *Library
	for _, l := range s.Libraries() {
		if l.Name == VostfrName {
			l := l
			lib = &l
		}
	}
	if lib == nil || !lib.AllLanguages {
		t.Fatalf("bibliothèque VOSTFR : %+v", lib)
	}
	for _, c := range lib.Collections {
		if c == all.ID {
			t.Fatal("la collection SeerrCatalog (VF comprise) ne doit pas être dans la bibliothèque VOSTFR")
		}
	}
	if !s.LangFreeCollection(vost.ID) || !s.LangFreeCollection(all.ID) {
		t.Fatal("les collections SeerrCatalog doivent garder leurs titres sans VF")
	}
	if s.LangFreeCollection("1") {
		t.Fatal("une collection ordinaire ne doit pas échapper au filtre VF")
	}

	// Le titre est ensuite trouvé en VF : il quitte la collection VOSTFR,
	// qui est désactivée une fois vide.
	created := len(cols.created)
	if err := s.SyncSeerr(ctx, cols, []core.RatingKey{vfMovie, vostMovie, vostShow}, nil); err != nil {
		t.Fatal(err)
	}
	if len(cols.created) != created {
		t.Fatalf("collections recréées : %d → %d", created, len(cols.created))
	}
	for _, sp := range cols.specs {
		if sp.Name == SeerrVostfrName && !bool(sp.Disabled) {
			t.Fatalf("collection VOSTFR vide encore active : %+v", sp)
		}
	}
}

func TestCommonRequestsLibrary(t *testing.T) {
	ctx := t.Context()
	s, cols := newTest(t)
	a, b, c := core.MovieKey(1), core.MovieKey(2), core.ShowKey(3)
	if err := s.SyncSeerr(ctx, cols, []core.RatingKey{a}, []core.RatingKey{b}); err != nil {
		t.Fatal(err)
	}
	for _, sub := range [][]core.RatingKey{{a, b}, {a, b, c}, {a, b, c}} {
		if err := s.SyncNative(ctx, cols, []core.RatingKey{a, a}, sub); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	for _, l := range s.Libraries() {
		if l.Name != RequestsLibrary {
			continue
		}
		count++
		if !l.AllLanguages || len(l.Collections) != 2 || l.Type != TypeMixed {
			t.Fatal(l)
		}
	}
	sections := 0
	for _, th := range s.Themes() {
		if th.LibraryTitle == RequestsLibrary {
			sections++
			if len(th.Rows) != 1 || !th.AllLanguages {
				t.Fatal(th)
			}
		}
	}
	if sections != 2 {
		t.Fatal(sections)
	}
	if count != 1 {
		t.Fatal(s.Libraries())
	}
	for _, sp := range cols.specs {
		if sp.MediaType != TypeMovie {
			continue
		}
		n := len(sp.Sources[0].Keys)
		switch sp.Name {
		case NativeName, SeerrName:
			if n != 2 {
				t.Fatal(sp)
			}
		case NativeSubName, SeerrVostfrName:
			if n != 1 || sp.Sources[0].Keys[0] != b.String() {
				t.Fatal(sp)
			}
		}
	}

	if err := s.SyncNative(ctx, cols, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, sp := range cols.specs {
		if (sp.Name == NativeName || sp.Name == NativeSubName) != bool(sp.Disabled) {
			t.Fatal(sp)
		}
	}
}
