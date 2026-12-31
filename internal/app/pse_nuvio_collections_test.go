package app

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestNuvioShelvesFrom(t *testing.T) {
	col := func(n int64, title, group, folder string, typ core.MediaType) core.Collection {
		return core.Collection{Key: core.SmartKey(n), Title: title, NavigationGroup: group, Folder: folder, Type: typ}
	}
	got := nuvioShelvesFrom([]core.Collection{
		col(1, "Sans thème", "", "", core.TypeMovie),
		col(2, "Sagas", "", "Mes listes", core.TypeMovie),
		col(3, "Netflix · Séries", "services", "", core.TypeShow),
		col(4, "Action · Films", "genres", "", core.TypeMovie),
	}, map[core.RatingKey]string{core.SmartKey(3): "https://ether.example/stremio/image/x"})
	if len(got) != 3 || got[0].Tile != "Netflix" || got[0].Type != "series" || got[1].Tile != "Action" || got[2].Theme != "Mes listes" || got[0].Cover == "" || got[1].Cover != "" {
		t.Fatalf("%+v", got)
	}
}
