package app

import (
	"os"
	"regexp"
	"testing"

	"github.com/braedonsaunders/ether/internal/extend"
)

// La liste Go des entrées du groupe Remix doit rester identique à REMIX_NAV
// (identifiants, icônes, adresses et ordre) : la console les traduit et les filtre.
func TestPSENavItemsMatchConsole(t *testing.T) {
	src, err := os.ReadFile("../../web/src/pse/navigation.tsx")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`id:\s*"(pse-[a-z]+)",\s*tab:\s*"([a-z]+)",\s*fr:\s*"[^"]*",\s*en:\s*"[^"]*",\s*icon:\s*"([A-Za-z]+)"`)
	got := re.FindAllStringSubmatch(string(src), -1)
	if len(got) != len(pseNavItems) {
		t.Fatalf("%d entrées côté console, %d côté Go", len(got), len(pseNavItems))
	}
	for i, m := range got {
		it := pseNavItems[i]
		if m[1] != it.id || "/remix/"+m[2] != it.route || m[3] != it.icon {
			t.Errorf("entrée %d : console %v, Go %+v", i, m[1:], it)
		}
	}
}

func TestRSSNavigationInBothGroups(t *testing.T) {
	r := extend.New()
	a := &App{}
	if err := a.registerConsoleDescriptors(r); err != nil {
		t.Fatal(err)
	}
	if err := a.registerPSEDescriptors(r); err != nil {
		t.Fatal(err)
	}
	groups := map[string]int{}
	for _, d := range r.List(extend.KindNavItem) {
		meta, err := extend.MetaOf[extend.NavItemMeta](d)
		if err != nil {
			t.Fatal(err)
		}
		if meta.Route == "/rss-catalogues" {
			if meta.Page != "rss-catalogues" || d.Icon != "Rss" {
				t.Fatalf("invalid RSS navigation: %+v", d)
			}
			groups[d.Group]++
		}
	}
	if len(groups) != 2 || groups["remix"] != 1 || groups["library"] != 1 {
		t.Fatalf("RSS groups: %v", groups)
	}
}
