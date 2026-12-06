package personalize

import (
	"github.com/braedonsaunders/ether/internal/core"
	"testing"
)

func TestRemixImportedRowsRespectLaterOwnerRemoval(t *testing.T) {
	h := newHarness(t, nil)
	sp := core.CollectionSpec{ID: "42", Name: "Selection", MediaType: "movie", Disabled: false}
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
	sp := core.CollectionSpec{ID: "42", Name: "New on sites", MediaType: "mixed", Disabled: false, RSSHome: true}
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

func TestRSSLibraryRecommendations(t *testing.T) {
	h := newHarness(t, nil)
	sp := core.CollectionSpec{ID: "42", Name: "RSS news", MediaType: "mixed", Disabled: false, RSSCatalog: &core.RSSDestinations{Movies: true, Shows: true}}
	if err := h.e.SetRSSHome(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	for _, id := range []core.LibraryID{1, 2} {
		page, _ := h.e.Page(t.Context(), core.LibraryPage(id, "recommended"))
		if len(page.Offered) == 0 {
			t.Fatalf("RSS not offered in library %d", id)
		}
	}
	sp.MediaType = "movie"
	if err := h.e.SetRSSHome(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, _ := h.e.Page(t.Context(), core.LibraryPage(2, "recommended"))
	for _, offer := range page.Offered {
		if offer == "rss:collection:42" {
			t.Fatal("movie feed remains in shows")
		}
	}
	sp.Disabled = true
	if err := h.e.SetRSSHome(t.Context(), sp); err != nil {
		t.Fatal(err)
	}
	page, _ = h.e.Page(t.Context(), core.LibraryPage(1, "recommended"))
	for _, offer := range page.Offered {
		if offer == "rss:collection:42" {
			t.Fatal("disabled RSS remains offered")
		}
	}
}
