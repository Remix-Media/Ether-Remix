package requests

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestScannerDelta(t *testing.T) {
	s, _ := fixture(t)
	token := "isolated-plex-fixture"
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_PLEX_SHA256": fmt.Sprintf("%x", sha256.Sum256([]byte(token)))})()
	read := func(path, key string) string {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("X-Plex-Token", key)
		if s.ServeScanner(w, r) {
			t.Fatal("intercepted unrelated client")
		}
		r.Header.Set("X-Plex-Product", "SeerrNG")
		if !s.ServeScanner(w, r) {
			t.Fatal("not handled")
		}
		if key != token {
			if w.Code != 404 {
				t.Fatal(w.Code)
			}
			return ""
		}
		if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	ctx := t.Context()
	_, err := s.db.Exec("CREATE TABLE IF NOT EXISTS pse_releases(title_key BIGINT,last_seen BIGINT,id TEXT,media_type TEXT,source_id TEXT,source_name TEXT,name TEXT,first_seen INTEGER)")
	if err != nil {
		t.Fatal(err)
	}
	a, b := core.MovieKey(1), core.ShowKey(2)
	insert := func(k core.RatingKey, stamp int) {
		if _, err := s.db.Exec("INSERT INTO pse_releases(title_key,last_seen,id,media_type,source_id,source_name,name,first_seen) VALUES(?,?,?,'movie','test','test','test',1)", int64(k), stamp, fmt.Sprintf("%d-%d", k, stamp)); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	s.lookup = func(ctx context.Context, keys []core.RatingKey) (Index, error) {
		calls += len(keys)
		idx := Index{}
		for _, k := range keys {
			if k == a {
				idx[Coordinate{Key: k}] = Hit{State: "VF", Standard: true}
			} else {
				idx[Coordinate{Key: k, Season: 1, Episode: 3}] = Hit{State: "indexed", FourK: true}
			}
		}
		return idx, nil
	}
	run := func(stamp int64) {
		if _, e := s.advance(ctx, stamp); e != nil {
			t.Fatal(e)
		}
	}
	insert(a, 10)
	run(20)
	checks := 0
	s = &Service{db: s.db, lookup: s.lookup, verifyPlex: func(_ context.Context, key string) bool { checks++; return checks == 1 && key == token }}
	run(21)
	if calls != 1 {
		t.Fatal(calls)
	}
	read("/library/sections", "wrong")
	if !strings.Contains(read("/library/sections/1/all", token), "tmdb://1") {
		t.Fatal("missing")
	}
	read("/library/sections", token)
	if checks != 1 {
		t.Fatal(checks)
	}
	s.plexExpiry = time.Time{}
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/library/sections", nil)
	req.Header.Set("X-Plex-Product", "Seerr")
	req.Header.Set("X-Plex-Token", token)
	if !s.ServeScanner(w, req) || w.Code != 404 || checks != 2 {
		t.Fatal(w.Code, checks)
	}
	s.plexExpiry = time.Time{}
	checks = 0
	insert(a, 25)
	insert(b, 25)
	run(30)
	if !strings.Contains(read("/library/sections/1/all?addedAt%3E%3E=22", token), `"size":0`) {
		t.Fatal("unchanged film repeated")
	}
	if !strings.Contains(read("/library/sections/2/all?type=4&addedAt>>=22", token), "grandparentRatingKey") {
		t.Fatal("missing series")
	}
	if !strings.Contains(read("/library/metadata/"+core.SeasonKey(2, 1).String()+"/children", token), "4k") {
		t.Fatal("missing episode")
	}
	s.lookup = func(context.Context, []core.RatingKey) (Index, error) { return Index{}, nil }
	run(30 + 86401)
	if !strings.Contains(read("/library/sections/1/all", token), `"totalSize":0`) {
		t.Fatal("expired index entry retained")
	}

}

func TestScannerRecentLimitAndSectionRollover(t *testing.T) {
	s, _ := fixture(t)
	ctx := t.Context()
	// A nearly full section should retain its members as new sections appear.
	_, err := s.db.Exec(`WITH RECURSIVE seq(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM seq WHERE i<50000)
 INSERT INTO pse_scan_titles(k,section,changed,recheck,data) SELECT CAST(? AS BIGINT)+i,1,1,100000,'{"Mask":1}' FROM seq`, int64(core.MovieKey(0)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE pse_scan_sizes SET n=50000 WHERE section=1"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("CREATE TABLE IF NOT EXISTS pse_releases(title_key BIGINT,last_seen BIGINT,id TEXT,media_type TEXT,source_id TEXT,source_name TEXT,name TEXT,first_seen INTEGER)"); err != nil {
		t.Fatal(err)
	}
	k := core.MovieKey(50001)
	if _, err = s.db.Exec("INSERT INTO pse_releases(title_key,last_seen,id,media_type,source_id,source_name,name,first_seen) VALUES(?,2,'added','movie','idx','idx','title',1)", int64(k)); err != nil {
		t.Fatal(err)
	}
	s.lookup = func(context.Context, []core.RatingKey) (Index, error) {
		return Index{{Key: k}: {State: "indexed", Standard: true}}, nil
	}
	if _, err := s.advance(ctx, 3); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/library/sections/1/all?addedAt%3E%3E=1", nil)
	r.Header.Set("X-Plex-Container-Size", "500")
	page, err := s.page(r, 1)
	if err != nil || page["size"] != 500 || s.feedOverflow.Load() == 0 {
		t.Fatal(err, page["size"])
	}
	r = httptest.NewRequest("GET", "/library/sections/3/all", nil)
	page, err = s.page(r, 3)
	if err != nil || page["totalSize"] != 1 || page["Metadata"].([]object)[0]["ratingKey"] != k.String() {
		t.Fatal(err, page)
	}
}

func TestSourceReactivationWithoutNewSightings(t *testing.T) {
	s, _ := fixture(t)
	ctx := t.Context()
	if _, err := s.db.Exec("CREATE TABLE IF NOT EXISTS pse_releases(title_key BIGINT,last_seen BIGINT,id TEXT,media_type TEXT,source_id TEXT,source_name TEXT,name TEXT,first_seen INTEGER)"); err != nil {
		t.Fatal(err)
	}
	k := core.MovieKey(123)
	if _, err := s.db.Exec("INSERT INTO pse_releases(title_key,last_seen,id,media_type,source_id,source_name,name,first_seen) VALUES(?,2,'added','movie','idx','idx','title',1)", int64(k)); err != nil {
		t.Fatal(err)
	}
	enabled := false
	s.sourceSignature = func() string { return fmt.Sprint(enabled) }
	calls := 0
	s.lookup = func(_ context.Context, ks []core.RatingKey) (Index, error) {
		calls += len(ks)
		if !enabled || len(ks) == 0 {
			return Index{}, nil
		}
		return Index{{Key: k}: {State: "VF"}}, nil
	}
	for i, want := range []int{0, 1, 1, 0, 1} {
		enabled = want == 1
		if _, err := s.advance(ctx, int64(10+i)); err != nil {
			t.Fatal(err)
		}
		sizes, err := sectionSizes(ctx, s.db)
		if err != nil || sizes[1] != want {
			t.Fatalf("step %d: size %d want %d", i, sizes[1], want)
		}
	}
	if calls != 4 {
		t.Fatal("idle scan performed work", calls)
	}
}

func TestRescanResumesAndQueuesOnlyChangedTitles(t *testing.T) {
	s, _ := fixture(t)
	ctx := t.Context()
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_SCANNER": "jellyfin", "PSE_REQUESTS_JELLYFIN_SECRET": strings.Repeat("x", 40)})()
	if _, err := s.db.Exec("CREATE TABLE IF NOT EXISTS pse_releases(title_key BIGINT,last_seen BIGINT,id TEXT,media_type TEXT,source_id TEXT,source_name TEXT,name TEXT,first_seen INTEGER)"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 81; i++ {
		if _, err := s.db.Exec("INSERT INTO pse_releases(title_key,last_seen,id,media_type,source_id,source_name,name,first_seen) VALUES(?,2,?,'movie','idx','idx','title',1)", int64(core.MovieKey(int64(i))), fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	sources := "a"
	s.sourceSignature = func() string { return sources }
	calls := 0
	s.lookup = func(_ context.Context, ks []core.RatingKey) (Index, error) {
		calls += len(ks)
		idx := Index{}
		for _, k := range ks {
			if k != core.MovieKey(81) || sources == "ab" {
				idx[Coordinate{Key: k}] = Hit{State: "VF"}
			}
		}
		return idx, nil
	}
	run := func(stamp int64) {
		if _, err := s.advance(ctx, stamp); err != nil {
			t.Fatal(err)
		}
	}
	run(10)
	run(11)
	sources = "ab"
	run(12)
	if s.scanReport(ctx)["state"] != "building" {
		t.Fatal("incomplete rescan marked ready")
	}
	s = &Service{db: s.db, lookup: s.lookup, sourceSignature: s.sourceSignature}
	run(13)
	run(14)
	report := s.scanReport(ctx)
	if report["state"] != "ready" || report["titles"] != 81 || report["pending"] != 1 || calls != 162 {
		t.Fatal(report, calls)
	}
}
