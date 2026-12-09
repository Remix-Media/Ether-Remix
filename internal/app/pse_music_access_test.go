package app

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/auth"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/pse/music"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestMusicAccessTokenLifecycle(t *testing.T) {
	db := store.OpenTest(t)
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, cfg: cfg}
	for _, id := range []int{7, 8} {
		if _, err := db.Exec(`INSERT INTO auth_users(id,username,created_at,updated_at) VALUES(?,?,0,0)`, id, fmt.Sprint("viewer", id)); err != nil {
			t.Fatal(err)
		}
	}
	users, err := auth.New(t.Context(), db, auth.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a.users = users
	call := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.pseMusicAccess(w, httptest.NewRequest(method, "/music/access", strings.NewReader(body)))
		return w
	}
	create := func(id int) string {
		w := call("POST", fmt.Sprintf(`{"viewer":%d}`, id))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var v map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if len(v["password"]) != 64 || v["username"] != musicUsername(int64(id)) {
			t.Fatal("bad generated credentials")
		}
		var saved string
		if err := db.QueryRow("SELECT secret FROM pse_music_access WHERE viewer_id=?", id).Scan(&saved); err != nil {
			t.Fatal(err)
		}
		if !config.IsSealed(saved) || strings.Contains(saved, v["password"]) {
			t.Fatal("secret not encrypted")
		}
		listing := call("GET", "")
		if listing.Header().Get("Cache-Control") != "no-store" || strings.Contains(listing.Body.String(), v["password"]) || strings.Contains(listing.Body.String(), saved) {
			t.Fatal("secret leaked by listing")
		}
		return v["password"]
	}
	secret := create(7)
	_ = create(8)
	srv := music.NewServer(music.Options{TokenAuth: a.pseMusicTokenAuth})
	token := func(secret, salt string) string {
		sum := md5.Sum([]byte(secret + salt))
		return hex.EncodeToString(sum[:])
	}
	request := func(user, secret, salt, method string) string {
		q := url.Values{"u": {user}, "t": {token(secret, salt)}, "s": {salt}, "f": {"json"}, "c": {"Arpeggi"}, "v": {"1.16.1"}}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", "/rest/"+method+"?"+q.Encode(), nil))
		return w.Body.String()
	}
	for _, method := range []string{"ping.view", "getLicense.view", "getMusicFolders.view", "getUser.view"} {
		if body := request("music-7", secret, "salt-one", method); !strings.Contains(body, `"status":"ok"`) {
			t.Fatal(method, body)
		}
	}
	if body := request("music-8", secret, "salt-two", "ping.view"); !strings.Contains(body, `"code":40`) {
		t.Fatal("cross-viewer access", body)
	}
	// Same salt/token must be revalidated, not kept in the password cache.
	replacement := create(7)
	if body := request("music-7", secret, "salt-one", "ping.view"); !strings.Contains(body, `"code":40`) {
		t.Fatal("rotated secret accepted", body)
	}
	if body := request("music-7", replacement, "salt-one", "ping.view"); !strings.Contains(body, `"status":"ok"`) {
		t.Fatal(body)
	}
	if _, err := db.Exec("UPDATE auth_users SET active=0 WHERE id=7"); err != nil {
		t.Fatal(err)
	}
	if body := request("music-7", replacement, "salt-one", "ping.view"); !strings.Contains(body, `"code":40`) {
		t.Fatal("inactive accepted", body)
	}
	if _, err := db.Exec("UPDATE auth_users SET active=1 WHERE id=7"); err != nil {
		t.Fatal(err)
	}
	if w := call("DELETE", `{"viewer":7}`); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if body := request("music-7", replacement, "salt-one", "ping.view"); !strings.Contains(body, `"code":40`) {
		t.Fatal("revoked secret accepted", body)
	}
	if w := call("POST", `{"viewer":999}`); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := call("POST", `{"viewer":0}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := call("PATCH", `{"viewer":7}`); w.Code != 405 {
		t.Fatal(w.Code)
	}
	// Copying an encrypted credential across rows must fail its associated data.
	copiedSecret := create(7)
	if _, err := db.Exec("UPDATE pse_music_access SET secret=(SELECT secret FROM pse_music_access WHERE viewer_id=7) WHERE viewer_id=8"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.pseMusicTokenAuth(t.Context(), "music-8", token(copiedSecret, "salt-one"), "salt-one"); err == nil {
		t.Fatal("copied secret accepted")
	}
}

func TestNamedMusicAccessLifecycle(t *testing.T) {
	db := store.OpenTest(t)
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{7, 8} {
		if _, err := db.Exec(`INSERT INTO auth_users(id,username,created_at,updated_at) VALUES(?,?,0,0)`, id, fmt.Sprint("viewer", id)); err != nil {
			t.Fatal(err)
		}
	}
	users, err := auth.New(t.Context(), db, auth.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a := &App{db: db, cfg: cfg, users: users}
	call := func(method string, body any) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		a.pseMusicAccess(w, httptest.NewRequest(method, "/music/access", strings.NewReader(string(raw))))
		return w
	}
	create := func(action, label string) map[string]string {
		t.Helper()
		w := call("POST", map[string]any{"viewer": 7, "action": action, "label": label})
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var result map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	legacy := create("", "")
	first := create("create", "Téléphone")
	second := create("create", "Feishin")
	if first["username"] == second["username"] || first["password"] == second["password"] {
		t.Fatal("credentials must be independent")
	}
	token := func(secret string) string { sum := md5.Sum([]byte(secret + "salt")); return hex.EncodeToString(sum[:]) }
	check := func(cred map[string]string, want bool) {
		t.Helper()
		id, err := a.pseMusicTokenAuth(t.Context(), cred["username"], token(cred["password"]), "salt")
		if (err == nil) != want || (want && id != 7) {
			t.Fatalf("authentication result id=%d err=%v", id, err)
		}
	}
	for _, cred := range []map[string]string{legacy, first, second} {
		check(cred, true)
		w := call("POST", map[string]any{"viewer": 7, "username": cred["username"], "action": "reveal"})
		if w.Code != 200 || !strings.Contains(w.Body.String(), cred["password"]) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("reveal failed", w.Code)
		}
		if w := call("POST", map[string]any{"viewer": 8, "username": cred["username"], "action": "reveal"}); w.Code != 404 {
			t.Fatal("cross-viewer reveal accepted", w.Code)
		}
		if w := call("DELETE", map[string]any{"viewer": 8, "username": cred["username"]}); w.Code != 404 {
			t.Fatal("cross-viewer revoke accepted", w.Code)
		}
		listing := call("GET", nil)
		if listing.Code != 200 || strings.Contains(listing.Body.String(), cred["password"]) || strings.Contains(listing.Body.String(), "ether-sealed:") {
			t.Fatal("listing leaks secret")
		}
	}
	var listing []struct {
		Accesses []musicAccessEntry `json:"accesses"`
	}
	w := call("GET", nil)
	if err := json.Unmarshal(w.Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	if len(listing) != 2 || len(listing[0].Accesses) != 3 {
		t.Fatalf("listing: %s", w.Body.String())
	}
	var sealed string
	if err := db.QueryRow("SELECT secret FROM pse_music_credentials WHERE username=?", first["username"]).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if !config.IsSealed(sealed) || strings.Contains(sealed, first["password"]) {
		t.Fatal("unencrypted credential")
	}
	if _, err := db.Exec("UPDATE pse_music_credentials SET secret=? WHERE username=?", sealed, second["username"]); err != nil {
		t.Fatal(err)
	}
	check(second, false) // Associated data binds each password to its credential.
	if _, err := db.Exec("UPDATE pse_music_credentials SET secret=? WHERE username=?", sealed, first["username"]); err != nil {
		t.Fatal(err)
	}
	if w := call("DELETE", map[string]any{"viewer": 7, "username": second["username"]}); w.Code != 200 {
		t.Fatal(w.Code)
	}
	check(first, true)
	check(legacy, true)
	check(second, false)
	if w := call("DELETE", map[string]any{"viewer": 7, "username": legacy["username"]}); w.Code != 200 {
		t.Fatal(w.Code)
	}
	check(legacy, false)
	check(first, true)
	if _, err := db.Exec("UPDATE auth_users SET active=0 WHERE id=7"); err != nil {
		t.Fatal(err)
	}
	check(first, false)
	if _, err := db.Exec("UPDATE auth_users SET active=1 WHERE id=7"); err != nil {
		t.Fatal(err)
	}
	for _, body := range []any{
		map[string]any{"viewer": 7, "action": "create", "label": ""},
		map[string]any{"viewer": 7, "action": "create", "label": strings.Repeat("é", 81)},
		map[string]any{"viewer": 7, "action": "unknown"},
		map[string]any{"viewer": 7, "action": "reveal"},
	} {
		if w := call("POST", body); w.Code != 400 {
			t.Fatal("invalid body accepted", w.Code)
		}
	}
}

func TestMusicAccessRevealRequiresOwnerAndCSRF(t *testing.T) {
	a := setupTestAppOwner(t)
	for _, tc := range []struct {
		token, csrf string
		code        int
	}{{"", "1", 401}, {"not-owner-token", "1", 401}, {"test-owner", "", 403}} {
		r := httptest.NewRequest("POST", "http://localhost/ether/api/pse/music/access", strings.NewReader(`{"viewer":1,"username":"music-1","action":"reveal"}`))
		r.RemoteAddr = "127.0.0.1:1000"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Plex-Token", tc.token)
		r.Header.Set("X-Ether-Request", tc.csrf)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatalf("got %d want %d: %s", w.Code, tc.code, w.Body.String())
		}
	}
}

func TestMusicAccessOwnerCanRevealThroughConsole(t *testing.T) {
	a := setupTestAppOwner(t)
	owner, err := a.users.Owner(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	w := doAdminAPI(t, a, "POST", "/api/pse/music/access", fmt.Sprintf(`{"viewer":%d,"action":"create","label":"Phone"}`, owner.ID))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var cred map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &cred); err != nil {
		t.Fatal(err)
	}
	w = doAdminAPI(t, a, "POST", "/api/pse/music/access", fmt.Sprintf(`{"viewer":%d,"action":"reveal","username":%q}`, owner.ID, cred["username"]))
	if w.Code != 200 || !strings.Contains(w.Body.String(), cred["password"]) {
		t.Fatal("owner cannot reveal existing secret", w.Code)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("password response can be cached")
	}
	listing := doAdminAPI(t, a, "GET", "/api/pse/music/access", "")
	if listing.Code != 200 || strings.Contains(listing.Body.String(), cred["password"]) {
		t.Fatal("listing leaks secret", listing.Code)
	}
}
