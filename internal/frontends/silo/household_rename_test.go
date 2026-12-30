package silo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontend/frontendtest"
)

func (h householdTestIdentity) HouseholdPhoto(_ context.Context, id int64, tag string) ([]byte, error) {
	if v := h.viewers[id]; v != nil && v.Thumb == "/ether/api/profile-photo/"+strconv.FormatInt(id, 10)+"/"+tag {
		return []byte("\x89PNG\r\n\x1a\n"), nil
	}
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

func TestHouseholdProfileFormAndAvatar(t *testing.T) {
	at := time.Unix(10000, 0)
	owner := &frontend.Viewer{ID: 1, Username: "owner", IsOwner: true, CreatedAt: at, UpdatedAt: at}
	member := &frontend.Viewer{ID: 11, Username: "alice", CreatedAt: at, UpdatedAt: at,
		AllowedLibraries: []core.LibraryID{core.LibraryMovies, core.LibraryShows}, Thumb: "/ether/api/profile-photo/11/current"}
	ident := householdTestIdentity{
		Identity: frontendtest.Identity{ResolveFunc: func(context.Context, string) (*frontend.Viewer, error) { return owner, nil }},
		viewers:  map[int64]*frontend.Viewer{1: owner, 11: member}, group: []int64{1, 11}, pins: map[int64]string{11: "4321"},
	}
	inst, err := (Frontend{MachineID: "test"}).Mount(t.Context(), frontend.Host{
		Identity: ident, Preferences: profileTestSettings(map[string]json.RawMessage{}),
		TrackPreferences: &testTracks{value: frontend.TrackPreferences{SubtitleMode: "off"}},
		ClientIP:         func(*http.Request) (netip.Addr, bool) { return netip.IPv4Unspecified(), true },
		ViewerCapabilities: func(context.Context, *frontend.Viewer, frontend.Device, netip.Addr) (frontend.ViewerCapabilities, error) {
			rating := "PG"
			return frontend.ViewerCapabilities{MaxRating: &rating}, nil
		},
		Experience: frontendtest.Experience{ViewsFunc: func(context.Context, *frontend.Viewer) ([]frontend.View, error) {
			return []frontend.View{{ID: "1"}, {ID: "2"}}, nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, approval string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if !strings.Contains(path, "profile-avatars") {
			r.Header.Set("Authorization", "Bearer grant")
			r.Header.Set("X-Profile-Token", approval)
		}
		w := httptest.NewRecorder()
		inst.Handler().ServeHTTP(w, r)
		return w
	}
	for _, prefix := range []string{"", "/silo"} {
		w := call("GET", prefix+"/api/v2/profiles", "", "")
		var list struct{ Items []map[string]any }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Items) != 2 {
			t.Fatalf("picker %d %s", w.Code, w.Body)
		}
		profile := list.Items[1]
		photo, _ := profile["avatar_url"].(string)
		if photo != prefix+"/api/v2/profile-avatars/11/current" || profile["avatar_source"] != "upload" || profile["allowed_library_ids"] != nil {
			t.Fatalf("locked member: %v", profile)
		}
		if w := call("GET", photo, "", ""); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("avatar %d %s", w.Code, w.Body)
		}
		if w := call("GET", prefix+"/api/v2/profile-avatars/11/old", "", ""); w.Code != 404 {
			t.Fatalf("old avatar %d", w.Code)
		}
	}
	const path = "/silo/api/v2/profiles/11"
	for _, body := range []string{`{}`, `{"name":"Changed"}`} {
		if w := call("PATCH", path, body, ""); w.Code != 403 || ident.viewers[11].ProfileName != "" {
			t.Fatalf("edit without approval %d %s", w.Code, w.Body)
		}
	}
	approval, _, err := ident.OpenHouseholdProfile(t.Context(), 1, 11, "4321", "tv")
	if err != nil {
		t.Fatal(err)
	}
	for _, ids := range []string{`[]`, `["1"]`, `["1","3"]`, `["1","1"]`} {
		w := call("PATCH", path, `{"name":"Changed","allowed_library_ids":`+ids+`}`, approval)
		if w.Code != 422 || ident.viewers[11].ProfileName != "" {
			t.Fatalf("changed libraries %s: %d %s", ids, w.Code, w.Body)
		}
	}
	w := call("PATCH", path, `{"name":"Alice","allowed_library_ids":["2","1"],"library_restrictions_enabled":true,"max_content_rating":"PG"}`, approval)
	if w.Code != 200 || ident.viewers[11].ProfileName != "Alice" || !strings.Contains(w.Body.String(), `"avatar_url":"/silo/api/v2/profile-avatars/11/current"`) {
		t.Fatalf("unchanged limits %d %s", w.Code, w.Body)
	}
	ident.pins[11] = "1234"
	if w := call("PATCH", path, `{}`, approval); w.Code != 403 {
		t.Fatalf("stale approval %d %s", w.Code, w.Body)
	}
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
