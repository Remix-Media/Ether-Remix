package releasedb

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func associationTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db := store.OpenTest(t)
	_, err := db.Exec(`CREATE TABLE catalog_titles(key BIGINT PRIMARY KEY,type TEXT,tmdb_id INTEGER,imdb TEXT,tvdb INTEGER,title TEXT,original_title TEXT,english_title TEXT,year INTEGER,language TEXT);CREATE TABLE catalog_release_names(name TEXT,key BIGINT); CREATE TABLE catalog_alt_titles(key BIGINT,title TEXT);INSERT INTO catalog_titles VALUES(1000000000048463,'movie',48463,'tt0374639',0,'Incident au Loch Ness','Incident at Loch Ness','',2004,'en')`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestAssociationRequestsForBatchesAndAlternatives(t *testing.T) {
	db := associationTestDB(t)
	key := core.MovieKey(48463)
	if _, err := db.Exec(`INSERT INTO catalog_titles VALUES(1000000000099998,'movie',99998,'',0,'Other','Other','',2000,'en'),(1000000000099999,'movie',99999,'',0,'Excluded','Excluded','',2000,'en');
INSERT INTO catalog_alt_titles VALUES(1000000000048463,'Loch Ness'),(1000000000099999,'Excluded')`); err != nil {
		t.Fatal(err)
	}
	empty, err := AssociationRequestsFor(t.Context(), db, []core.RatingKey{})
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty filter: %v %v", empty, err)
	}
	keys := make([]core.RatingKey, 502)
	keys[0], keys[500], keys[501] = key, core.MovieKey(99998), key
	requests, err := AssociationRequestsFor(t.Context(), db, keys)
	if err != nil || len(requests) != 2 || requests[keys[500]].Title != "Other" || strings.Join(requests[key].AlternativeTitles, ",") != "Loch Ness" {
		t.Fatalf("scoped requests: %v %v", requests, err)
	}
}

func TestAssociationAuditPreservesQuarantineAndVerifiedRows(t *testing.T) {
	ctx := context.Background()
	db := associationTestDB(t)
	t.Cleanup(pseenv.Replace(map[string]string{"PSE_RELEASE_LIBRARY": "on"}))
	l := Library{Store: NewStore(db), Seal: func(s string) (string, error) { return "private:" + s, nil }, Open: func(s string) (string, error) { return strings.TrimPrefix(s, "private:"), nil }}
	key := core.MovieKey(48463)
	good := core.Release{ID: "good", Name: "Incident.at.Loch.Ness.2004.1080p", Indexer: "valid", Protocol: core.ProtocolHTTP, StreamURL: "https://private.invalid/token"}
	bad := core.Release{ID: "bad", Name: "Superman.2025.1080p", Indexer: "wrong", Protocol: core.ProtocolHTTP, StreamURL: "https://private.invalid/wrong", TitleIDs: core.IDs{TMDB: 48463}, TitleIDsEchoed: true}
	if err := l.Save(ctx, key, []core.Release{good, bad}); err != nil {
		t.Fatal(err)
	}
	if err := l.Store.Save(ctx, []Release{FromCore(core.Title{Key: key, Type: core.TypeMovie}, 0, 0, "valid", good, nil), FromCore(core.Title{Key: key, Type: core.TypeMovie}, 0, 0, "wrong", bad, nil)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	dry, err := AuditAssociations(ctx, db, l.Open, false)
	if err != nil || dry.Checked != 4 || dry.Quarantined != 2 {
		t.Fatalf("%+v %v", dry, err)
	}
	var n int
	if err = db.QueryRow(`SELECT COUNT(*) FROM pse_release_library`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("dry run library count: %d %v", n, err)
	}
	// Version 1 is deliberately insufficient for the stricter audit.
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS pse_association_audit(version INTEGER PRIMARY KEY,checked INTEGER,quarantined INTEGER); INSERT INTO pse_association_audit VALUES(1,4,0)`); err != nil {
		t.Fatal(err)
	}
	applied, err := AuditAssociations(ctx, db, l.Open, true)
	if err != nil || applied.Quarantined != 2 {
		t.Fatalf("%+v %v", applied, err)
	}
	for _, table := range []string{"pse_release_library", "pse_releases", "pse_release_library_quarantine", "pse_releases_quarantine"} {
		if err = db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%s %d %v", table, n, err)
		}
	}
	// Simulate a restart after quarantine transactions but before the final marker.
	if _, err = db.Exec(`DELETE FROM pse_association_audit`); err != nil {
		t.Fatal(err)
	}
	again, err := AuditAssociations(ctx, db, l.Open, true)
	if err != nil || again.Quarantined != 0 {
		t.Fatalf("%+v %v", again, err)
	}
	if err = db.QueryRow(`SELECT quarantined FROM pse_association_audit WHERE version=2`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("resumed quarantine counter: %d %v", n, err)
	}
	raw, _ := json.Marshal(applied)
	if strings.Contains(string(raw), "token") || strings.Contains(string(raw), "private.invalid") {
		t.Fatal("descriptor leaked in report")
	}
}

func TestAssociationAuditPaginationAndStableReferences(t *testing.T) {
	db := associationTestDB(t)
	ctx := t.Context()
	identity := func(s string) (string, error) { return s, nil }
	l := Library{Store: NewStore(db), Seal: identity, Open: identity}
	key := core.MovieKey(48463)
	var refs []core.Release
	var metadata []Release
	// Removing the first row shifts every later offset past the page boundary.
	for i := range 501 {
		name := "Incident.at.Loch.Ness.2004.1080p"
		if i == 0 {
			name = "Superman.2025.1080p"
		}
		id := fmt.Sprintf("%04d", i)
		refs = append(refs, core.Release{ID: id, Name: name, Indexer: "a", Protocol: core.ProtocolTorrent, InfoHash: strings.Repeat("a", 40)})
		metadata = append(metadata, Release{ID: id, TitleKey: key, Type: core.TypeMovie, SourceID: "a", Name: name})
	}
	// The same release ID can identify a different row for another source or title.
	bad := refs[0]
	bad.Indexer, bad.ID = "b", refs[1].ID
	short := core.Release{ID: refs[2].ID, Name: refs[2].Name, Indexer: "b", Protocol: core.ProtocolHTTP, StreamURL: "https://private.invalid/video"}
	if err := l.Save(ctx, key, append(refs, bad, short)); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(ctx, core.MovieKey(48464), refs[1:2]); err != nil {
		t.Fatal(err)
	}
	if err := l.Store.Save(ctx, metadata, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE pse_release_library SET expires=123;
DROP TABLE pse_reference_backfill;
CREATE TABLE resolver_availability(id INTEGER);
INSERT INTO resolver_availability VALUES(1);
INSERT INTO pse_index_titles(title_key,media_type,found) VALUES(1000000000048463,'movie',501)`); err != nil {
		t.Fatal(err)
	}
	report, err := AuditAssociations(ctx, db, l.Open, true)
	if err != nil || report.Checked != 1005 || report.Quarantined != 4 {
		t.Fatalf("paged audit: %+v %v", report, err)
	}
	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM pse_release_library WHERE source_id='a' AND expires=253402300799`: 500,
		`SELECT COUNT(*) FROM pse_release_library WHERE source_id='b' AND expires=123`:          1,
		`SELECT COUNT(*) FROM pse_release_library_quarantine WHERE expires=123`:                 3,
		`SELECT COUNT(*) FROM pse_releases_quarantine`:                                          1,
		`SELECT COUNT(*) FROM pse_reference_backfill`:                                           2,
		`SELECT COUNT(*) FROM resolver_availability`:                                            0,
		`SELECT found FROM pse_index_titles`:                                                    500,
		`SELECT checked FROM pse_association_audit`:                                             1005,
	} {
		var got int
		if err = db.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: got %d want %d, err=%v", query, got, want, err)
		}
	}
}

func TestAssociationAuditFailedQuarantineRollsBackPage(t *testing.T) {
	db := associationTestDB(t)
	ctx := t.Context()
	bad := Release{ID: "one", TitleKey: core.MovieKey(48463), Type: core.TypeMovie, Name: "Superman.2025.1080p"}
	other := bad
	other.ID = "two"
	if err := NewStore(db).Save(ctx, []Release{bad, other}, time.Now()); err != nil {
		t.Fatal(err)
	}
	// Force the second copy to fail after removing the first source row.
	if _, err := db.Exec(`CREATE UNIQUE INDEX reject_second_copy ON pse_releases_quarantine(title_key)`); err != nil {
		t.Fatal(err)
	}
	if _, err := AuditAssociations(ctx, db, nil, true); err == nil {
		t.Fatal("expected quarantine failure")
	}
	var kept, copied, marked int
	err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM pse_releases), (SELECT COUNT(*) FROM pse_releases_quarantine), (SELECT COUNT(*) FROM pse_association_audit)`).Scan(&kept, &copied, &marked)
	if err != nil || kept != 2 || copied != 0 || marked != 0 {
		t.Fatalf("kept=%d copied=%d marked=%d err=%v", kept, copied, marked, err)
	}
	if _, err := db.Exec(`DROP INDEX reject_second_copy`); err != nil {
		t.Fatal(err)
	}
	if report, err := AuditAssociations(ctx, db, nil, true); err != nil || report.Quarantined != 2 {
		t.Fatalf("retry: %+v %v", report, err)
	}
}
