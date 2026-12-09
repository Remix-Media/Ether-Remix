package music

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/store"
)

func subsonicTestCall(t *testing.T, s *Server, user, method string, params url.Values) (map[string]any, string) {
	t.Helper()
	if params == nil {
		params = url.Values{}
	}
	params.Set("u", user)
	params.Set("p", "test")
	params.Set("f", "json")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/rest/"+method+".view", strings.NewReader(params.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	s.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err, rec.Body.String())
	}
	return body["subsonic-response"].(map[string]any), rec.Body.String()
}
func subsonicTestServer(t *testing.T) *Server {
	t.Helper()
	return NewServer(Options{Source: trackSource{}, Library: NewLibrary(store.OpenTest(t)), Auth: func(_ context.Context, user, _ string) (int64, error) {
		if user == "b" {
			return 8, nil
		}
		return 7, nil
	}})
}
func TestSubsonicRadioPersistenceAndIsolation(t *testing.T) {
	s := subsonicTestServer(t)
	params := url.Values{"name": {"Radio & Jazz"}, "streamUrl": {"https://radio.example/live?a=1&b=2"}, "homepageUrl": {"https://radio.example/"}}
	r, _ := subsonicTestCall(t, s, "a", "createInternetRadioStation", params)
	if r["status"] != "ok" {
		t.Fatal(r)
	}
	// A new server instance reads persisted rows, not process memory.
	restarted := NewServer(s.o)
	r, _ = subsonicTestCall(t, restarted, "a", "getInternetRadioStations", nil)
	stations := r["internetRadioStations"].(map[string]any)["internetRadioStation"].([]any)
	if len(stations) != 1 {
		t.Fatal(r)
	}
	station := stations[0].(map[string]any)
	id := station["id"].(string)
	if station["streamUrl"] != params.Get("streamUrl") || station["homePageUrl"] != params.Get("homepageUrl") {
		t.Fatal(station)
	}
	r, _ = subsonicTestCall(t, s, "b", "getInternetRadioStations", nil)
	if len(r["internetRadioStations"].(map[string]any)["internetRadioStation"].([]any)) != 0 {
		t.Fatal("station leaked", r)
	}
	params.Set("id", id)
	params.Set("name", "Updated")
	for _, method := range []string{"updateInternetRadioStation", "deleteInternetRadioStation"} {
		r, _ = subsonicTestCall(t, s, "b", method, params)
		if r["status"] != "failed" {
			t.Fatal("cross-viewer mutation", r)
		}
	}
	r, _ = subsonicTestCall(t, s, "a", "updateInternetRadioStation", params)
	if r["status"] != "ok" {
		t.Fatal(r)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/rest/getInternetRadioStations.view?u=a&p=test", nil))
	var doc struct {
		Stations struct {
			Items []struct {
				Name string `xml:"name,attr"`
				URL  string `xml:"streamUrl,attr"`
			} `xml:"internetRadioStation"`
		} `xml:"internetRadioStations"`
	}
	if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil || len(doc.Stations.Items) != 1 || doc.Stations.Items[0].Name != "Updated" || doc.Stations.Items[0].URL != params.Get("streamUrl") {
		t.Fatal(err, rec.Body.String())
	}
	r, _ = subsonicTestCall(t, s, "a", "deleteInternetRadioStation", url.Values{"id": {id}})
	if r["status"] != "ok" {
		t.Fatal(r)
	}
	r, _ = subsonicTestCall(t, restarted, "a", "getInternetRadioStations", nil)
	if len(r["internetRadioStations"].(map[string]any)["internetRadioStation"].([]any)) != 0 {
		t.Fatal(r)
	}
}
func TestSubsonicRadioValidation(t *testing.T) {
	s := subsonicTestServer(t)
	for _, bad := range []string{"file:///etc/passwd", "ftp://radio.example/a", "javascript:alert(1)", "https://user:pass@radio.example/live", "https://radio.example/a#secret", "https://radio.example/a\n"} {
		p := url.Values{"name": {"Radio"}, "streamUrl": {bad}}
		// Whitespace around a normal URL is deliberately trimmed; controls inside are rejected.
		if strings.HasSuffix(bad, "\n") {
			p.Set("streamUrl", "https://radio.example/a\nb")
		}
		r, _ := subsonicTestCall(t, s, "a", "createInternetRadioStation", p)
		if r["status"] != "failed" {
			t.Fatal("accepted", bad)
		}
	}
	for _, p := range []url.Values{{"name": {"Radio"}}, {"name": {strings.Repeat("é", 121)}, "streamUrl": {"https://radio.example/a"}}, {"name": {"Radio"}, "streamUrl": {"https://radio.example/a"}, "homepageUrl": {"file:///tmp/x"}}} {
		r, _ := subsonicTestCall(t, s, "a", "createInternetRadioStation", p)
		if r["status"] != "failed" {
			t.Fatal(r)
		}
	}
	_, err := s.o.Library.db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<200) INSERT INTO pse_music_radio(viewer_id,id,name,stream_url) SELECT 7,CAST(i AS TEXT),'Radio','https://radio.example/a' FROM n`)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := subsonicTestCall(t, s, "a", "createInternetRadioStation", url.Values{"name": {"Overflow"}, "streamUrl": {"https://radio.example/a"}})
	if r["status"] != "failed" {
		t.Fatal("unbounded stations", r)
	}
	r, _ = subsonicTestCall(t, s, "b", "createInternetRadioStation", url.Values{"name": {"Other"}, "streamUrl": {"https://radio.example/a"}})
	if r["status"] != "ok" {
		t.Fatal("quota crosses viewers", r)
	}
}

func TestSubsonicSonicAudioMuseContract(t *testing.T) {
	a, _ := flowHarness(t)
	tracks := localFlowTracks(t, a)
	s := subsonicTestServer(t)
	s.o.Library = NewLibrary(a.Sync.Store.DB)
	var calls atomic.Int32
	var fail atomic.Bool
	var badPath atomic.Bool
	var badScore atomic.Bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("server") != "Remix" || r.Header.Get("Authorization") != "Bearer test-only-token" {
			t.Error("lost server scope or token")
		}
		if fail.Load() {
			http.Error(w, "private upstream configuration", 503)
			return
		}
		switch r.URL.Path {
		case "/api/similar_tracks":
			if (r.URL.Query().Get("item_id") != trackID(tracks[0].ID) && r.URL.Query().Get("item_id") != trackID(tracks[1].ID)) || r.URL.Query().Get("eliminate_duplicates") != "true" {
				t.Error("wrong similar contract")
			}
			distance := 0.25
			if badScore.Load() {
				distance = -1
			}
			_ = json.NewEncoder(w).Encode([]any{map[string]any{"item_id": trackID(tracks[1].ID), "title": "Neighbor", "author": "Artist", "distance": distance}, map[string]any{"item_id": trackID(tracks[0].ID), "title": "Seed", "author": "Artist", "distance": 0}, map[string]any{"item_id": "tr-999", "title": "Secret", "author": "Artist", "distance": 0.01}})
		case "/api/max_distance":
			_ = json.NewEncoder(w).Encode(map[string]any{"max_distance": 1})
		case "/api/find_path":
			if r.URL.Query().Get("start_song_id") == "" || r.URL.Query().Get("end_song_id") == "" || r.URL.Query().Get("path_space") != "audio" {
				t.Error("wrong path contract")
			}
			start, end := r.URL.Query().Get("start_song_id"), r.URL.Query().Get("end_song_id")
			firstTitle, lastTitle := "Seed", "Neighbor"
			if start == trackID(tracks[1].ID) {
				firstTitle, lastTitle = lastTitle, firstTitle
			}
			if badPath.Load() {
				end = "tr-999"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"path": []any{map[string]any{"item_id": start, "title": firstTitle, "author": "Artist", "embedding_vector": []float64{1, 0}}, map[string]any{"item_id": end, "title": lastTitle, "author": "Artist", "embedding_vector": []float64{0, 1}}}})
		default:
			t.Error("unexpected upstream endpoint", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()
	s.o.AudioMuse = func() AudioMuseConfig { return AudioMuseConfig{remote.URL, "test-only-token", "Remix"} }
	r, body := subsonicTestCall(t, s, "a", "getOpenSubsonicExtensions", nil)
	if !strings.Contains(body, "sonicSimilarity") || !strings.Contains(body, "songLyrics") {
		t.Fatal(r)
	}
	if _, ok := r["openSubsonicExtensions"].([]any); !ok {
		t.Fatal("extensions not top-level array", r)
	}
	r, body = subsonicTestCall(t, s, "a", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}})
	matches := r["sonicMatch"].([]any)
	if len(matches) != 1 || matches[0].(map[string]any)["similarity"] != 0.75 || strings.Contains(body, "Secret") || strings.Contains(body, "test-only-token") {
		t.Fatal(r)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/rest/getSonicSimilarTracks.view?u=a&p=test&id="+trackID(tracks[0].ID), nil))
	var doc struct {
		Matches []struct {
			Similarity float64 `xml:"similarity,attr"`
			Entry      struct {
				ID string `xml:"id,attr"`
			} `xml:"entry"`
		} `xml:"sonicMatch"`
	}
	if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil || len(doc.Matches) != 1 || doc.Matches[0].Entry.ID != trackID(tracks[1].ID) {
		t.Fatal(err, rec.Body.String())
	}
	r, _ = subsonicTestCall(t, s, "a", "findSonicPath", url.Values{"startSongId": {trackID(tracks[0].ID)}, "endSongId": {trackID(tracks[1].ID)}})
	matches = r["sonicMatch"].([]any)
	if len(matches) != 2 || matches[0].(map[string]any)["similarity"] != 1.0 || matches[1].(map[string]any)["similarity"] != 0.5 {
		t.Fatal(r)
	}
	before := calls.Load()
	r, _ = subsonicTestCall(t, s, "b", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}})
	if r["status"] != "failed" || calls.Load() != before {
		t.Fatal("private seed sent upstream", r)
	}
	_, body = subsonicTestCall(t, s, "b", "getOpenSubsonicExtensions", nil)
	if strings.Contains(body, "sonicSimilarity") || calls.Load() != before {
		t.Fatal("extension leaked across viewers")
	}
	badPath.Store(true)
	r, _ = subsonicTestCall(t, s, "a", "findSonicPath", url.Values{"startSongId": {trackID(tracks[0].ID)}, "endSongId": {trackID(tracks[1].ID)}})
	if r["status"] != "failed" {
		t.Fatal("invalid path accepted", r)
	}
	_, body = subsonicTestCall(t, s, "a", "getOpenSubsonicExtensions", nil)
	if strings.Contains(body, "sonicSimilarity") {
		t.Fatal("broken path advertised")
	}
	badPath.Store(false)
	badScore.Store(true)
	r, _ = subsonicTestCall(t, s, "a", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}})
	if len(r["sonicMatch"].([]any)) != 0 {
		t.Fatal("invalid score accepted")
	}
	badScore.Store(false)
	fail.Store(true)
	r, body = subsonicTestCall(t, s, "a", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}})
	if r["status"] != "failed" || strings.Contains(body, "private") || strings.Contains(body, remote.URL) {
		t.Fatal(r)
	}
	_, body = subsonicTestCall(t, s, "a", "getOpenSubsonicExtensions", nil)
	if strings.Contains(body, "sonicSimilarity") {
		t.Fatal("unavailable service advertised")
	}
	fail.Store(false)
	// Revoke source access after a successful probe; there must be no stale grant.
	if _, err := s.o.Library.db.Exec("DELETE FROM pse_media_sources WHERE id='local:flow'"); err != nil {
		t.Fatal(err)
	}
	before = calls.Load()
	_, body = subsonicTestCall(t, s, "a", "getOpenSubsonicExtensions", nil)
	if strings.Contains(body, "sonicSimilarity") || calls.Load() != before {
		t.Fatal("revoked source advertised")
	}
}

func TestSubsonicSonicDisabledAndRedirects(t *testing.T) {
	s := subsonicTestServer(t)
	s.o.AudioMuse = func() AudioMuseConfig { return AudioMuseConfig{} }
	_, body := subsonicTestCall(t, s, "a", "getOpenSubsonicExtensions", nil)
	if strings.Contains(body, "sonicSimilarity") {
		t.Fatal(body)
	}
	for _, method := range []string{"getSonicSimilarTracks", "findSonicPath"} {
		r, _ := subsonicTestCall(t, s, "a", method, nil)
		if r["status"] != "failed" {
			t.Fatal(r)
		}
	}
	var leaked atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer redirect.Close()
	var dst any
	if err := audioMuseGet(t.Context(), AudioMuseConfig{redirect.URL, "private-token", "Remix"}, "similar_tracks", url.Values{}, &dst); err == nil || leaked.Load() {
		t.Fatal("redirect followed or token leaked")
	}
	for _, cfg := range []AudioMuseConfig{{"https://user:pass@host", "", "Remix"}, {"https://host?key=private", "", "Remix"}, {"https://host", "", ""}} {
		if validAudioMuseConfig(cfg) {
			t.Fatal("invalid config accepted")
		}
	}
	for _, v := range []struct{ a, b []float64 }{{[]float64{0, 0}, []float64{1, 0}}, {[]float64{1}, []float64{1, 0}}} {
		if _, ok := angularSimilarity(v.a, v.b); ok {
			t.Fatal("invalid vector accepted")
		}
	}
}

func TestSubsonicSonicRevocationDuringRequest(t *testing.T) {
	a, _ := flowHarness(t)
	tracks := localFlowTracks(t, a)
	s := subsonicTestServer(t)
	s.o.Library = NewLibrary(a.Sync.Store.DB)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/max_distance" {
			if _, err := a.Sync.Store.DB.Exec("DELETE FROM pse_media_sources WHERE id='local:flow'"); err != nil {
				t.Error(err)
			}
			fmt.Fprint(w, `{"max_distance":1}`)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"item_id": trackID(tracks[1].ID), "title": "Neighbor", "author": "Artist", "distance": 0.2}})
	}))
	defer remote.Close()
	s.o.AudioMuse = func() AudioMuseConfig { return AudioMuseConfig{remote.URL, "", "Remix"} }
	r, body := subsonicTestCall(t, s, "a", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}})
	if r["status"] != "failed" || strings.Contains(body, "Neighbor") {
		t.Fatal("revoked result leaked", r)
	}
}

func TestSubsonicRadioViewerMergeAndPurge(t *testing.T) {
	s := subsonicTestServer(t)
	db := s.o.Library.db
	_, err := db.Exec(`INSERT INTO pse_music_radio(viewer_id,id,name,stream_url) VALUES(7,'shared','Source','https://radio.example/a'),(8,'shared','Target','https://radio.example/b'),(7,'unique','Move','https://radio.example/c')`)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.MergeViewer(t.Context(), tx, 7, 8); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	r, body := subsonicTestCall(t, s, "b", "getInternetRadioStations", nil)
	if strings.Contains(body, "Source") || !strings.Contains(body, "Target") || !strings.Contains(body, "Move") || len(r["internetRadioStations"].(map[string]any)["internetRadioStation"].([]any)) != 2 {
		t.Fatal(r)
	}
	tx, err = db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.PurgeViewer(t.Context(), tx, 8); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM pse_music_radio").Scan(&count); err != nil || count != 0 {
		t.Fatal("radio data survives purge", count, err)
	}
}

func TestSubsonicSonicParametersAndResponseLimits(t *testing.T) {
	s := subsonicTestServer(t)
	a, _ := flowHarness(t)
	tracks := localFlowTracks(t, a)
	s.o.Library = NewLibrary(a.Sync.Store.DB)
	var calls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, strings.Repeat(" ", 4<<20)+"[]")
	}))
	defer remote.Close()
	s.o.AudioMuse = func() AudioMuseConfig { return AudioMuseConfig{remote.URL, "", "Remix"} }
	for _, count := range []string{"-1", "NaN", "9999999999999999999999999999"} {
		r, _ := subsonicTestCall(t, s, "a", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}, "count": {count}})
		if r["status"] != "failed" {
			t.Fatal(r)
		}
	}
	r, _ := subsonicTestCall(t, s, "a", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}, "count": {"0"}})
	if r["status"] != "ok" || len(r["sonicMatch"].([]any)) != 0 || calls.Load() != 0 {
		t.Fatal("zero count contacted service", r)
	}
	r, _ = subsonicTestCall(t, s, "a", "findSonicPath", url.Values{"startSongId": {trackID(tracks[0].ID)}, "endSongId": {trackID(tracks[1].ID)}, "count": {"1"}})
	if r["status"] != "failed" || calls.Load() != 0 {
		t.Fatal(r)
	}
	r, _ = subsonicTestCall(t, s, "a", "getSonicSimilarTracks", url.Values{"id": {trackID(tracks[0].ID)}})
	if r["status"] != "failed" || calls.Load() != 1 {
		t.Fatal("oversized response accepted", r)
	}
	r, _ = subsonicTestCall(t, s, "a", "findSonicPath", url.Values{"startSongId": {trackID(tracks[0].ID)}, "endSongId": {trackID(tracks[0].ID)}, "count": {"1"}})
	if r["status"] != "ok" || len(r["sonicMatch"].([]any)) != 1 {
		t.Fatal(r)
	}
}
