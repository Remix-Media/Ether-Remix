package libopts

import (
	"context"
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
	h := Handler(db, func(_ context.Context, id core.LibraryID) (bool, error) { return id == 7, nil }, nil)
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
}
