package personalize

import (
	"github.com/braedonsaunders/ether/internal/core"
	"testing"
)

func TestRemixImportedRowsRespectLaterOwnerRemoval(t *testing.T) {
	h := newHarness(t, nil)
	sp := core.CollectionSpec{ID: "42", Name: "Selection", MediaType: "movie", Enabled: true}
	if err := h.e.PublishRemixRows(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, ok := h.e.Page(t.Context(), core.PageHome)
	if !ok || len(page.Offered) != 1 {
		t.Fatalf("import not placed: %+v", page)
	}
	page.Rows = nil
	if _, err := h.e.SavePage(t.Context(), page); err != nil {
		t.Fatal(err)
	}
	if err := h.e.PublishRemixRows(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, _ = h.e.Page(t.Context(), core.PageHome)
	if len(page.Rows) != 0 {
		t.Fatal("import restored a row removed by the owner")
	}
}

func TestRSSHomePlacementRespectsRemovalAndToggle(t *testing.T) {
	h := newHarness(t, nil)
	sp := core.CollectionSpec{ID: "42", Name: "New on sites", MediaType: "mixed", Enabled: true, RSSHome: true}
	if err := h.e.SetRSSHome(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, _ := h.e.Page(t.Context(), core.PageHome)
	if len(page.Rows) == 0 || len(page.Offered) == 0 {
		t.Fatal("RSS row not offered")
	}
	page.Rows = nil
	if _, err := h.e.SavePage(t.Context(), page); err != nil {
		t.Fatal(err)
	}
	if err := h.e.SetRSSHome(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, _ = h.e.Page(t.Context(), core.PageHome)
	if len(page.Rows) != 0 {
		t.Fatal("restored manually removed row")
	}
	sp.RSSHome = false
	if err := h.e.SetRSSHome(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	sp.RSSHome = true
	if err := h.e.SetRSSHome(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, _ = h.e.Page(t.Context(), core.PageHome)
	if len(page.Rows) != 1 {
		t.Fatal("explicit re-enable failed")
	}
}
