package catalog

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestLocalOriginsVisibility(t *testing.T) {
	db := store.OpenTest(t)
	ctx := t.Context()
	if _, err := db.Exec(`CREATE TABLE collections_specs(id BIGINT PRIMARY KEY, spec_json TEXT NOT NULL);
		INSERT INTO collections_specs VALUES
		(1,'{"name":"localFiles","sources":[{"kind":"catalog"}]}'),
		(2,'{"sources":[{"kind":"localFiles","label":"a"},{"kind":"localFiles","label":"b"}]}'),
		(3,'{"sources":[{"kind":"localFiles","label":"a"}]}')`); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"local:a", "local:b"} {
		if err := mediaaccess.Create(ctx, db, root, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := mediaaccess.Update(ctx, db, "local:a", 1, mediaaccess.Policy{Viewers: []int64{2}}); err != nil {
		t.Fatal(err)
	}
	c := &Catalog{db: db}
	check := func(spec, viewer int64, origins any, want bool) {
		t.Helper()
		view := core.WithCatalogViewer(ctx, &core.User{ID: viewer})
		query := `WITH cm(spec_id,origins_json) AS (SELECT CAST(? AS BIGINT),CAST(? AS TEXT))
			SELECT EXISTS (SELECT 1 FROM cm WHERE TRUE` + pseLocalOriginsPredicate(c, view) + `)`
		var got bool
		if err := db.QueryRowContext(ctx, query, spec, origins).Scan(&got); err != nil || got != want {
			t.Fatalf("spec=%d viewer=%d origins=%v got=%v want=%v err=%v", spec, viewer, origins, got, want, err)
		}
	}
	for _, legacy := range []string{"null", "[]"} {
		check(1, 2, legacy, true)
		check(2, 1, legacy, true)
		check(2, 2, legacy, false)
		check(3, 2, legacy, true)
		check(3, 3, legacy, false)
	}
	check(2, 2, nil, false)
	check(2, 2, `["local:missing"]`, false)
	check(2, 2, `["local:b"`, false)
	check(2, 2, `["local:b",null]`, false)
	check(2, 2, `[null,"local:a"]`, true)
	check(2, 3, `["",null]`, true)
	check(2, 2, `[null]`, false)
	check(2, 2, `["local:a",42]`, false)
	check(2, 3, `[{},""]`, false)
	check(2, 2, `["local:a",false]`, false)
	check(2, 2, `["local:a",[]]`, false)
	check(2, 2, `"local:a"`, false)
	check(2, 2, `{"origin":"local:a"}`, false)
	check(2, 2, "[\n\t\"local:a\", null\r\n]", true)
	check(2, 2, `["local:b","local:a"]`, true)
	check(2, 3, `["local:b","local:a"]`, false)
	check(2, 3, `["local:b",""]`, true)
	check(2, 0, `["local:a"]`, false)
	check(2, 0, `[""]`, true)
	if err := mediaaccess.Update(ctx, db, "local:a", 1, mediaaccess.Policy{}); err != nil {
		t.Fatal(err)
	}
	check(2, 2, `["local:b","local:a"]`, false)
	check(3, 2, "null", false)
}
