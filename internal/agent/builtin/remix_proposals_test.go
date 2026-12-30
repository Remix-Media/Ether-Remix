package builtin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/braedonsaunders/ether/internal/agent/tools"
	"github.com/braedonsaunders/ether/internal/core"
)

type skinFixture struct {
	ViewerService
	skin string
}

func (s *skinFixture) GetViewer(_ context.Context, id int64) (*core.User, *ViewerSummary, error) {
	return &core.User{ID: id, DefaultVelaSkinID: s.skin}, &ViewerSummary{Title: "Test"}, nil
}
func (s *skinFixture) SetDefaultVelaSkin(_ context.Context, _ int64, skin string) (string, error) {
	s.skin = skin
	return skin, nil
}
func TestRemixSkinUndoRequiresUnchangedSelection(t *testing.T) {
	ctx := t.Context()
	s := &skinFixture{skin: "old"}
	d := Deps{Viewers: s}
	r, err := viewerDefaultVelaSkinSetTool(d).Execute(ctx, tools.Principal{}, map[string]any{"viewerId": float64(42), "defaultVelaSkinId": "new"})
	if err != nil || r.Proposal == nil {
		t.Fatalf("proposition : %v", err)
	}
	applied, err := r.Proposal.Apply(ctx)
	var u curationUndo
	if err != nil || json.Unmarshal(applied.Undo, &u) != nil || s.skin != "new" {
		t.Fatalf("application : %v", err)
	}
	restore, err := prepareCurationUndo(ctx, d, u)
	if err != nil {
		t.Fatal(err)
	}
	s.skin = "other"
	if restore(ctx) == nil || s.skin != "other" {
		t.Fatal("modification concurrente écrasée")
	}
	s.skin = "new"
	if err := restore(ctx); err != nil || s.skin != "old" {
		t.Fatalf("restauration %s : %v", s.skin, err)
	}
}

type rolesFixture struct {
	PluginService
	pluginRoleService
}

func TestRemixRoleApproval(t *testing.T) {
	for _, tc := range []struct {
		off  []string
		want string
	}{{[]string{"screens", "metadata"}, "screens, metadata"}, {[]string{}, "None (enable all roles)"}} {
		r, err := pluginRolesTool(Deps{Plugins: rolesFixture{}}).Execute(t.Context(), tools.Principal{}, map[string]any{"pluginId": "test", "off": tc.off})
		if err != nil || r.Proposal == nil || len(r.Proposal.Details) != 2 || r.Proposal.Details[1].Value != tc.want {
			t.Fatalf("rôles non affichés : %+v (%v)", r.Proposal, err)
		}
	}
}
