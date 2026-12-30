package silo

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontend/frontendtest"
)

func (h householdTestIdentity) HouseholdPhoto(context.Context, int64, string) ([]byte, error) {
	return nil, core.ErrNotFound
}

func (h householdTestIdentity) RenameHouseholdProfile(_ context.Context, actor *frontend.Viewer, target int64, name string) error {
	if actor.ID != target && !actor.IsOwner {
		return frontend.ErrForbidden
	}
	renamed := *h.viewers[target]
	renamed.ProfileName = name
	h.viewers[target] = &renamed
	return nil
}

// The TV sends the whole form when a profile is saved, from the picker or with
// another profile active.
func TestOwnerEditsAnotherHouseholdProfile(t *testing.T) {
	at := time.Unix(10000, 0)
	viewers := map[int64]*frontend.Viewer{
		1:  {ID: 1, Username: "owner", IsOwner: true, CreatedAt: at, UpdatedAt: at},
		11: {ID: 11, Username: "alice", CreatedAt: at, UpdatedAt: at},
		12: {ID: 12, Username: "bruno", CreatedAt: at, UpdatedAt: at},
		20: {ID: 20, Username: "friend", CreatedAt: at, UpdatedAt: at},
	}
	ident := householdTestIdentity{
		Identity: frontendtest.Identity{ResolveFunc: func(context.Context, string) (*frontend.Viewer, error) { return viewers[1], nil }},
		viewers:  viewers, group: []int64{1, 11, 12}, pins: map[int64]string{},
	}
	written := map[int64]int{}
	prefs := profileTestSettings(map[string]json.RawMessage{})
	put := prefs.PutFunc
	prefs.PutFunc = func(ctx context.Context, v *frontend.Viewer, client, key string, raw json.RawMessage) error {
		written[v.ID]++
		return put(ctx, v, client, key, raw)
	}
	inst, err := (Frontend{MachineID: "test"}).Mount(context.Background(), frontend.Host{Identity: ident, Preferences: prefs, TrackPreferences: &testTracks{value: frontend.TrackPreferences{SubtitleMode: "off"}}, Experience: frontendtest.Experience{}})
	if err != nil {
		t.Fatal(err)
	}
	patch := func(id, active, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("PATCH", "/api/v2/profiles/"+id, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer grant")
		if active != "" {
			r.Header.Set("X-Profile-Id", active)
		}
		w := httptest.NewRecorder()
		inst.Handler().ServeHTTP(w, r)
		return w
	}

	w := patch("11", "1", `{"name":" Alice ","quality_preference":"auto"}`)
	var saved struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Primary bool   `json:"is_primary"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil || w.Code != 200 || saved.ID != "11" || saved.Name != "Alice" || saved.Primary {
		t.Fatalf("rename %d %s", w.Code, w.Body.String())
	}
	if written[11] == 0 || written[1] != 0 {
		t.Fatalf("preferences written for %v, want only alice", written)
	}
	if w := patch("1", "", `{"name":"Camille"}`); w.Code != 200 || viewers[1].ProfileName != "Camille" {
		t.Fatalf("own name from the picker %d %s", w.Code, w.Body.String())
	}
	if w := patch("12", "12", `{"name":"Bruno"}`); w.Code != 200 || viewers[12].ProfileName != "Bruno" {
		t.Fatalf("own name %d %s", w.Code, w.Body.String())
	}
	if w := patch("20", "", `{"name":"Ami"}`); w.Code != 404 || viewers[20].ProfileName != "" {
		t.Fatalf("outsider %d %s", w.Code, w.Body.String())
	}
	if w := patch("11", "12", `{"name":"Autre"}`); w.Code != 403 || viewers[11].ProfileName != "Alice" {
		t.Fatalf("member edits another member %d %s", w.Code, w.Body.String())
	}
	for _, name := range []string{`""`, `"   "`, `"a\nb"`, `null`, `"` + strings.Repeat("x", 81) + `"`} {
		if w := patch("11", "", `{"name":`+name+`}`); w.Code != 400 || viewers[11].ProfileName != "Alice" {
			t.Fatalf("name %s: %d %s", name, w.Code, w.Body.String())
		}
	}
}
