package layouts

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/store"
)

func TestPreviewApplyUndoAndFailure(t *testing.T) {
	db := store.OpenTest(t)
	ctx := t.Context()
	if _, e := db.Exec(`CREATE TABLE test_layout(id INTEGER PRIMARY KEY,value TEXT,acl TEXT);INSERT INTO test_layout VALUES(1,'A','private')`); e != nil {
		t.Fatal(e)
	}
	fail := false
	notified := 0
	read := func(ctx context.Context, q Querier, key string) (json.RawMessage, error) {
		var v string
		if e := q.QueryRowContext(ctx, `SELECT value FROM test_layout WHERE id=1`).Scan(&v); e != nil {
			return nil, e
		}
		return json.Marshal(v)
	}
	p := Part{Name: "test", Selects: []string{PartHome}, PerViewer: true, Read: read,
		Capture: func(ctx context.Context, _ Options) (json.RawMessage, error) { return read(ctx, db, "1") },
		Plan: func(_ context.Context, d map[string]json.RawMessage, _ Options, plan *Plan) error {
			plan.Items = append(plan.Items, Item{Key: "1", Label: "Accueil", After: d["test"]})
			return nil
		},
		Write: func(ctx context.Context, q Querier, key string, b json.RawMessage) error {
			var v string
			if e := json.Unmarshal(b, &v); e != nil {
				return e
			}
			if _, e := q.ExecContext(ctx, `UPDATE test_layout SET value=? WHERE id=1`, v); e != nil {
				return e
			}
			if fail {
				return errors.New("write failed")
			}
			return nil
		},
		Changed: func(context.Context, []string) { notified++ }}
	s := New(db, p)
	opt := Options{Parts: []string{PartHome}}
	if e := s.Save(ctx, "A", "", opt); e != nil {
		t.Fatal(e)
	}
	entries, _ := s.List(ctx)
	id := entries[0].ID
	if len(entries[0].Parts) != 1 || entries[0].Parts[0] != PartHome {
		t.Fatalf("parts: %+v", entries)
	}
	if e := s.Save(ctx, "Copy", id, Options{}); e != nil {
		t.Fatal(e)
	}
	db.Exec(`UPDATE test_layout SET value='B',acl='changed' WHERE id=1`)
	check := func(want string) {
		t.Helper()
		var v, acl string
		if e := db.QueryRow(`SELECT value,acl FROM test_layout WHERE id=1`).Scan(&v, &acl); e != nil {
			t.Fatal(e)
		}
		if v != want || acl != "changed" {
			t.Fatalf("got %s %s", v, acl)
		}
	}
	plan, e := s.Preview(ctx, id, opt)
	if e != nil {
		t.Fatal(e)
	}
	check("B")
	fail = true
	if e := s.Apply(ctx, id, opt, plan.Token); e == nil {
		t.Fatal("failed apply accepted")
	}
	check("B")
	if h, _ := s.History(ctx); len(h) != 0 || notified != 0 {
		t.Fatal("failed apply left history or notified caches")
	}
	fail = false
	db.Exec(`UPDATE test_layout SET value='C' WHERE id=1`)
	if e := s.Apply(ctx, id, opt, plan.Token); !errors.Is(e, ErrConflict) {
		t.Fatalf("stale preview accepted: %v", e)
	}
	check("C")
	plan, _ = s.Preview(ctx, id, opt)
	if e := s.Apply(ctx, id, opt, plan.Token); e != nil {
		t.Fatal(e)
	}
	check("A")
	h, _ := s.History(ctx)
	if len(h) != 1 {
		t.Fatalf("history: %+v", h)
	}
	db.Exec(`UPDATE test_layout SET value='D' WHERE id=1`)
	if e := s.Undo(ctx, h[0].ID); !errors.Is(e, ErrConflict) {
		t.Fatalf("undo over a later edit: %v", e)
	}
	check("D")
	db.Exec(`UPDATE test_layout SET value='A' WHERE id=1`)
	// The history survives a restart.
	s = New(db, p)
	if e := s.Undo(ctx, h[0].ID); e != nil {
		t.Fatal(e)
	}
	check("C")
	if h, _ := s.History(ctx); len(h) != 0 || notified != 2 {
		t.Fatalf("history %+v, notified %d", h, notified)
	}
	if _, e := s.Preview(ctx, id, Options{}); e == nil {
		t.Fatal("empty selection accepted")
	}
}

func TestProfilesRefuseGlobalParts(t *testing.T) {
	db := store.OpenTest(t)
	p := Part{Name: "libraries", Selects: []string{PartLibraries},
		Capture: func(context.Context, Options) (json.RawMessage, error) { return json.RawMessage(`[]`), nil }}
	s := New(db, p)
	opt := Options{Parts: []string{PartLibraries}}
	if e := s.Save(t.Context(), "L", "", opt); e != nil {
		t.Fatal(e)
	}
	entries, _ := s.List(t.Context())
	opt.Viewers = []int64{7}
	if _, e := s.Preview(t.Context(), entries[0].ID, opt); e == nil {
		t.Fatal("libraries applied to a profile")
	}
}
