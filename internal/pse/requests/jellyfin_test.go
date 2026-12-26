package requests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestJellyfinBootstrapAndCatchup(t *testing.T) {
	s, _ := fixture(t)
	secret := strings.Repeat("x", 40)
	settings := func(value string) map[string]string {
		return map[string]string{"PSE_REQUESTS_SCANNER": "jellyfin", "PSE_REQUESTS_JELLYFIN_SECRET": value}
	}
	defer pseenv.Replace(settings(secret))()
	call := func(method, path, token, body string, status int, out any) {
		t.Helper()
		r := httptest.NewRequest(method, JellyPath+path, strings.NewReader(body))
		r.Header.Set("Authorization", fmt.Sprintf(`MediaBrowser Client="Seerr", Token="%s"`, token))
		w := httptest.NewRecorder()
		s.Jellyfin(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d", method, path, w.Code)
		}
		if out != nil {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	type account struct {
		AccessToken string
		User        struct {
			Id     string
			Policy struct{ IsAdministrator bool }
		}
	}
	login := func(pw string, status int) account {
		var a account
		call("POST", "/Users/AuthenticateByName", "", fmt.Sprintf(`{"Username":"remix-index","Pw":"%s"}`, pw), status, &a)
		return a
	}
	call("GET", "/Library/MediaFolders", "", "", 401, nil)
	login("bad", 401)
	a := login(secret, 200)
	if !a.User.Policy.IsAdministrator || len(a.User.Id) != 32 {
		t.Fatal("missing service owner")
	}
	call("POST", "/Auth/Keys?App=Seerr", a.AccessToken, "", 204, nil)
	var keys struct{ Items []account }
	call("GET", "/Auth/Keys", a.AccessToken, "", 200, &keys)
	api := keys.Items[0].AccessToken
	call("GET", "/Auth/Keys", api, "", 404, nil)
	call("GET", "/Items?ids=1", api, "", 503, nil)
	ctx := t.Context()
	if _, err := s.db.Exec("CREATE TABLE IF NOT EXISTS pse_releases(title_key BIGINT,last_seen BIGINT,id TEXT,media_type TEXT,source_id TEXT,source_name TEXT,name TEXT,first_seen INTEGER)"); err != nil {
		t.Fatal(err)
	}
	s.lookup = func(_ context.Context, ks []core.RatingKey) (Index, error) {
		hits := Index{}
		for _, k := range ks {
			hits[Coordinate{Key: k}] = Hit{State: "VF", Standard: true}
		}
		return hits, nil
	}
	if _, err := s.advance(ctx, 10); err != nil {
		t.Fatal(err)
	}
	for i := range 26 {
		if _, err := s.db.Exec("INSERT INTO pse_releases(title_key,last_seen,id,media_type,source_id,source_name,name,first_seen) VALUES(?,11,?,'movie','test','test','test',11)", int64(core.MovieKey(int64(i+1))), fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	restore := pseenv.Replace(map[string]string{"PSE_REQUESTS_SCANNER": "plex"})
	if _, err := s.advance(ctx, 12); err != nil {
		t.Fatal(err)
	}
	restore()
	path := "/Items/Latest?ParentId=" + jellyID(1) + "&Limit=12"
	type item struct{ Id string }
	var batch []item
	call("GET", path, api, "", 200, &batch)
	if len(batch) != 12 {
		t.Fatal(len(batch))
	}
	// Simulate an interrupted delivery and a process restart.
	s = &Service{db: s.db, lookup: s.lookup}
	seen := map[string]bool{}
	for round, want := range []int{12, 12, 2, 0} {
		call("GET", path, api, "", 200, &batch)
		if len(batch) != want {
			t.Fatalf("round %d: %d", round, len(batch))
		}
		for _, v := range batch {
			if seen[v.Id] {
				t.Fatal("duplicate")
			}
			seen[v.Id] = true
			if round%2 == 0 {
				call("GET", "/Items?ids="+v.Id, api, "", 200, nil)
			} else {
				call("GET", "/Users/"+a.User.Id+"/Items/"+v.Id, api, "", 200, nil)
			}
		}
	}
	if len(seen) != 26 || s.scanReport(ctx)["pending"] != 0 {
		t.Fatal("incomplete catch-up")
	}
	show := core.ShowKey(55)
	s.lookup = func(context.Context, []core.RatingKey) (Index, error) {
		return Index{
			{Key: show, Season: 1, Episode: 1}: {State: "VF", Standard: true},
			{Key: show, Season: 2, Episode: 1}: {State: "VF", Standard: true},
		}, nil
	}
	if _, err := s.db.Exec("INSERT INTO pse_releases(title_key,last_seen,id,media_type,source_id,source_name,name,first_seen) VALUES(?,13,'55','show','test','test','test',13)", int64(show)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.advance(ctx, 14); err != nil {
		t.Fatal(err)
	}
	recent := "/Items/Latest?ParentId=" + jellyID(2) + "&Limit=12"
	series := "/Shows/" + jellyID(show)
	first := series + "/Episodes?seasonId=" + jellyID(core.SeasonKey(55, 1))
	for _, step := range []string{"/Items?ids=" + jellyID(show), "/Users/" + a.User.Id + "/Items/" + jellyID(show), series + "/Seasons", first, first} {
		call("GET", step, api, "", 200, nil)
		s = &Service{db: s.db, lookup: s.lookup}
		call("GET", recent, api, "", 200, &batch)
		if len(batch) != 1 || batch[0].Id != jellyID(show) {
			t.Fatal("unfinished series lost", step)
		}
	}
	call("GET", series+"/Episodes?seasonId="+jellyID(core.SeasonKey(55, 2)), api, "", 200, nil)
	if s.scanReport(ctx)["pending"] != 0 {
		t.Fatal("completed series not retired")
	}
	defer pseenv.Replace(settings(strings.Repeat("y", 40)))()
	call("GET", "/Library/MediaFolders", api, "", 401, nil)
	if rotated := login(strings.Repeat("y", 40), 200); rotated.User.Id != a.User.Id || rotated.AccessToken == a.AccessToken {
		t.Fatal("identity or token rotation")
	}
}

func TestOptionalSpecialsDoNotBlockRegularSeason(t *testing.T) {
	s, _ := fixture(t)
	show := core.ShowKey(55)
	data, err := json.Marshal(entry{Title: "Series", Episodes: []episode{{0, 1, 1}, {1, 1, 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("INSERT INTO pse_scan_titles(k,section,changed,recheck,data) VALUES(?,2,1,1,?)", int64(show), string(data)); err != nil {
		t.Fatal(err)
	}
	for _, specials := range []bool{false, true} {
		if _, err = s.db.Exec("INSERT INTO pse_jf_pending(k,section) VALUES(?,2)", int64(show)); err != nil {
			t.Fatal(err)
		}
		for _, season := range []int{0, 1} {
			if season == 0 && !specials {
				continue
			}
			q := url.Values{"seasonid": {jellyID(core.SeasonKey(55, season))}}
			result, ack, err := s.jellyDetail(t.Context(), jellyID(show), "Episodes", q)
			if err != nil || result.(object)["TotalRecordCount"] != 1 {
				t.Fatal(result, err)
			}
			if ack.seq > 0 {
				s.delivered(t.Context(), ack)
			}
			var n int
			if err := s.db.QueryRow("SELECT COUNT(*) FROM pse_jf_pending").Scan(&n); err != nil || n != 1-season {
				t.Fatal(season, n, err)
			}
		}
	}
}
