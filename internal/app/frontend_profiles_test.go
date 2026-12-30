package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/plextv"
)

func TestRenameHouseholdProfile(t *testing.T) {
	a := setupTestApp(t, true)
	ctx := t.Context()
	local, err := identity.NewLocal(a.db)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, name := range []string{"alice", "bruno", "friend"} {
		if ids[name], err = local.CreateViewer(ctx, name, "password-1234"); err != nil {
			t.Fatal(err)
		}
	}
	if err = a.users.RefreshViewers(ctx); err != nil {
		t.Fatal(err)
	}
	if err = a.users.SetOwner(ctx, plextv.Account{ID: 42, Username: "owner"}, "server-token"); err != nil {
		t.Fatal(err)
	}
	owner, err := a.users.Owner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	grants, err := identity.NewGrants(a.db, a.users, time.Hour, time.Now, a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	pin := "4321"
	if err = grants.SetProfilePIN(ctx, owner.ID, &pin); err != nil {
		t.Fatal(err)
	}
	if _, err = grants.SaveProfileGroup(ctx, identity.ProfileGroup{Name: "Group", ViewerIDs: []int64{owner.ID, ids["alice"], ids["bruno"]}}); err != nil {
		t.Fatal(err)
	}
	s := surfaceIdentity{app: a, surface: "silo", grants: grants}
	name := func(id int64) string {
		u, err := a.users.ActiveUser(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return frontend.ViewerDisplayName(u)
	}
	if err = s.RenameHouseholdProfile(ctx, owner, ids["alice"], "Alice"); err != nil || name(ids["alice"]) != "Alice" {
		t.Fatalf("owner renames a member: %v, %q", err, name(ids["alice"]))
	}
	bruno, err := a.users.ActiveUser(ctx, ids["bruno"])
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RenameHouseholdProfile(ctx, bruno, bruno.ID, "Bruno"); err != nil || name(bruno.ID) != "Bruno" {
		t.Fatalf("own name: %v, %q", err, name(bruno.ID))
	}
	if err = s.RenameHouseholdProfile(ctx, bruno, ids["alice"], "Autre"); !errors.Is(err, frontend.ErrForbidden) {
		t.Fatalf("member renames another: %v", err)
	}
	delegated := *owner
	delegated.Delegated = true
	if err = s.RenameHouseholdProfile(ctx, &delegated, ids["alice"], "Autre"); !errors.Is(err, frontend.ErrForbidden) {
		t.Fatalf("delegated owner: %v", err)
	}
	if err = s.RenameHouseholdProfile(ctx, owner, ids["friend"], "Autre"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("outside the household: %v", err)
	}
	if name(ids["alice"]) != "Alice" || name(ids["friend"]) != "friend" {
		t.Fatalf("refused renames changed a name")
	}
	if err := a.users.SetDisplayName(ctx, bruno.ID, "Console alias"); err != nil {
		t.Fatal(err)
	}
	newName := strings.Repeat("é", 80)
	if err := s.RenameHouseholdProfile(ctx, bruno, bruno.ID, newName); err != nil {
		t.Fatal(err)
	}
	updated, err := a.users.ActiveUser(ctx, bruno.ID)
	if err != nil {
		t.Fatal(err)
	}
	if frontend.ViewerDisplayName(updated) != newName || updated.CustomName != "Console alias" {
		t.Fatalf("profile name %q, console alias %q", frontend.ViewerDisplayName(updated), updated.CustomName)
	}
}
