package collections_test

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/themes"
)

// Les collections des modèles de bibliothèques à thème de PSE passent la
// validation d'Ether, apparaissent dans l'onglet Collections, et PSEKeys
// sert aussi une collection masquée partout.
func TestPSEThemePresetsValidate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for _, p := range themes.Presets() {
		specs := themes.PresetSpecs(p.ID)
		if len(specs) == 0 {
			t.Fatalf("modèle %s vide", p.ID)
		}
		for _, sp := range specs {
			got, err := e.svc.CreateSpec(ctx, sp)
			if err != nil {
				t.Fatalf("%s / %s : %v", p.ID, sp.Name, err)
			}
			if !got.BrowseInApps {
				t.Fatalf("%s / %s publiée : %+v", p.ID, sp.Name, got)
			}
			_ = e.svc.PSEKeys(ctx, got.ID, nil)
		}
	}
	hidden := themes.PresetSpecs("services")[0]
	hidden.Name, hidden.Sources = "Tout le catalogue", []core.CollectionSource{{Kind: "catalog"}}
	hidden.BrowseInApps = false
	got, err := e.svc.CreateSpec(ctx, hidden)
	if err != nil {
		t.Fatal(err)
	}
	if keys := e.svc.PSEKeys(ctx, got.ID, nil); len(keys) == 0 {
		t.Fatal("collection masquée : aucun titre servi")
	}
	if keys := e.svc.PSEKeys(ctx, "999999", nil); keys != nil {
		t.Fatalf("collection inconnue : %v", keys)
	}
}

func TestPSEQualityMembershipIgnoresPresentationLimit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	sp := themes.PresetSpecs("services")[0]
	sp.Name = "Quality scope"
	sp.Sources = []core.CollectionSource{{Kind: "catalog"}}
	sp.Limit = 1
	got, err := e.svc.CreateSpec(ctx, sp)
	if err != nil {
		t.Fatal(err)
	}
	visible := e.svc.PSEKeys(ctx, got.ID, nil)
	members := e.svc.PSEQualityKeys(ctx, got.ID)
	if len(visible) != 1 || len(members) <= len(visible) {
		t.Fatalf("visible=%d policy members=%d", len(visible), len(members))
	}
}

// Les exclusions de l'indexeur portent sur tous les membres, même au-delà de
// la limite d'affichage et collection désactivée.
func TestPSEMembersIgnoresPresentation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	sp := themes.PresetSpecs("services")[0]
	sp.Name = "Exclusions"
	sp.Sources = []core.CollectionSource{{Kind: "catalog"}}
	got, err := e.svc.CreateSpec(ctx, sp)
	if err != nil {
		t.Fatal(err)
	}
	all := e.svc.PSEQualityKeys(ctx, got.ID)
	if len(all) < 2 {
		t.Fatalf("membres : %v", all)
	}
	sp = *got
	sp.Limit, sp.Enabled = 1, false
	if _, err := e.svc.UpdateSpec(ctx, got.ID, sp); err != nil {
		t.Fatal(err)
	}
	// La limite modifiée impose une reconstruction, lancée en arrière-plan.
	var members []core.RatingKey
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if members, err = e.svc.PSEMembers(ctx, got.ID); err != nil {
			t.Fatal(err)
		}
		if len(members) > 0 || time.Now().After(deadline) {
			break
		}
	}
	if len(members) != len(all) {
		t.Fatalf("collection désactivée et limitée : %d titres sur %d", len(members), len(all))
	}
	if members, err = e.svc.PSEMembers(ctx, "999999"); err != nil || members != nil {
		t.Fatalf("collection supprimée : %v %v", members, err)
	}
}
