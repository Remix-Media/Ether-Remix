package libopts

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestHandler(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := Load(ctx, db); err != nil {
		t.Fatal(err)
	}
	count := 10
	h := Handler(Deps{
		DB:     db,
		Exists: func(_ context.Context, id core.LibraryID) (bool, error) { return id == 7, nil },
		Count:  func(context.Context, core.LibraryID, string) (int, error) { return count, nil },
	})
	call := func(method, path, body string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	for _, c := range []struct {
		method, path, body string
		code               int
		sources            string
	}{
		{http.MethodGet, "/7", "", 200, Follow},
		{http.MethodPut, "/7", `{"sources":"all"}`, 200, All},
		{http.MethodPut, "/7", `{"sources":"alko"}`, 200, Alko},
		{http.MethodPut, "/7", `{"sources":"autre"}`, 400, Alko},
		{http.MethodPut, "/7", `{}`, 400, Alko},
		{http.MethodPut, "/1", `{"sources":"all"}`, 404, Alko}, // bibliothèque intégrée
		{http.MethodPut, "/8", `{"sources":"all"}`, 404, Alko}, // inconnue
		{http.MethodPut, "/7", `{"sources":""}`, 200, Follow},
	} {
		code, body := call(c.method, c.path, c.body)
		if code != c.code || Sources(7) != c.sources {
			t.Errorf("%s %s %s : %d %s, choix %q", c.method, c.path, c.body, code, body, Sources(7))
		}
	}

	// « Toutes langues » : refusé au-delà de la limite, sans toucher aux sources.
	count = MaxLangTitles + 1
	if code, body := call(http.MethodPut, "/7", `{"allLanguages":true}`); code != 409 || AllLanguages(7) {
		t.Errorf("trop grande : %d %s", code, body)
	}
	count = MaxLangTitles
	call(http.MethodPut, "/7", `{"sources":"all"}`)
	if code, body := call(http.MethodPut, "/7", `{"allLanguages":true}`); code != 200 || Get(7) != (Options{Sources: All, AllLanguages: true}) {
		t.Errorf("activation : %d %s %+v", code, body, Get(7))
	}
	if code, _ := call(http.MethodPut, "/7", `{"allLanguages":false}`); code != 200 || Get(7) != (Options{Sources: All}) {
		t.Errorf("désactivation : %+v", Get(7))
	}
}

// La version 2 garde les réglages déjà enregistrés.
func TestSchemaUpgrade(t *testing.T) {
	db, err := sql.Open("sqlite", "file::memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{schemaV1, `INSERT INTO pse_library_options VALUES(7,'all',1)`, schemaV2} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Load(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if Get(7) != (Options{Sources: All, AllLanguages: true}) {
		t.Fatalf("%+v", Get(7))
	}
}
