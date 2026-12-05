package app

import (
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestBookAcquisitionRejectsViewerAPI(t *testing.T) {
	a := setupTestApp(t, true)
	r := httptest.NewRequest("GET", "/books/settings", nil)
	r = r.WithContext(core.WithCatalogViewer(r.Context(), &core.User{ID: 99}))
	w := httptest.NewRecorder()
	a.pseBookAcquisitionAPI(w, r)
	if w.Code != 403 {
		t.Fatalf("viewer accessed administrator credentials: %d", w.Code)
	}
}
