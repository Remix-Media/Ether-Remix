package app

import (
	"bytes"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/clusterconfig"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestPostgresTransferInventory(t *testing.T) {
	if os.Getenv(store.TestPostgresEnv) == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	db := store.OpenTest(t)
	assertPostgresTransferInventory(t, db, "")
}

func TestPostgresTransferInventoryFrom041(t *testing.T) {
	targetURL := moveTarget(t)
	old := openPostgresURL(t, targetURL)
	defer old.Close()
	seedInTx(t, old, func(q sqlQuery) {
		if _, err := q.ExecContext(t.Context(), releaseDump(t, q, "v0.4.1")); err != nil {
			t.Fatal(err)
		}
	})
	db, _, err := store.OpenWith(t.Context(), store.Options{URL: targetURL, Logger: quietLog()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// The shipped stats/33 populated the labels eagerly and installed
	// triggers without the watermark table that newer installations use.
	assertPostgresTransferInventory(t, db, "stats_history_labels_fill")
}

func assertPostgresTransferInventory(t *testing.T, db *sql.DB, legacyAbsent string) {
	t.Helper()
	for _, tc := range []struct {
		want, query string
	}{
		{store.PostgresTransferTableCatalog, `SELECT relname FROM pg_class WHERE relnamespace=current_schema()::regnamespace AND relkind='r'
			AND relname NOT IN ('logical_restore_state','logical_restore_indexes','logical_import_receipts')`},
		{store.PostgresTransferTriggerCatalog, `SELECT c.relname||':'||t.tgname FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid
			WHERE c.relnamespace=current_schema()::regnamespace AND NOT t.tgisinternal`},
	} {
		rows, err := db.QueryContext(t.Context(), tc.query)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			got = append(got, name)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		want := strings.Fields(tc.want)
		want = slices.DeleteFunc(want, func(name string) bool { return name == legacyAbsent })
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(want, got) {
			t.Fatalf("PostgreSQL transfer ownership differs from installed schema\nmissing: %v\nextra: %v",
				transferCatalogDifference(want, got), transferCatalogDifference(got, want))
		}
		t.Logf("matched %d PostgreSQL objects", len(want))
	}
}

func transferCatalogDifference(all, allowed []string) []string {
	var extra []string
	for _, name := range all {
		if _, ok := slices.BinarySearch(allowed, name); !ok {
			extra = append(extra, name)
		}
	}
	return extra
}

func TestPostgresMoveKeepsSharedSchemaObjects(t *testing.T) {
	ctx := t.Context()
	targetURL, siblingURL := moveTarget(t), moveTarget(t)
	target, sibling := openPostgresURL(t, targetURL), openPostgresURL(t, siblingURL)
	defer target.Close()
	defer sibling.Close()
	exec := func(db *sql.DB, sql string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	row := func(db *sql.DB, table string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRowContext(ctx, "SELECT id FROM "+table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d: %v", table, got, want, err)
		}
	}
	var targetSchema, siblingSchema string
	for db, into := range map[*sql.DB]*string{target: &targetSchema, sibling: &siblingSchema} {
		if err := db.QueryRowContext(ctx, "SELECT current_schema()").Scan(into); err != nil {
			t.Fatal(err)
		}
	}
	qualifiedExtension := fmt.Sprintf("%s.extension_catalogue", targetSchema)
	exec(sibling, `CREATE TABLE invites_links (id int PRIMARY KEY); INSERT INTO invites_links VALUES (41)`)
	exec(target, `CREATE TABLE invites_links (id int PRIMARY KEY); INSERT INTO invites_links VALUES (42);
		CREATE TABLE external_notes (id int PRIMARY KEY); INSERT INTO external_notes VALUES (43);
		CREATE TABLE extension_catalogue (id int PRIMARY KEY); INSERT INTO extension_catalogue VALUES (44)`)
	exec(target, "ALTER EXTENSION pg_trgm ADD TABLE "+qualifiedExtension)
	defer exec(target, "ALTER EXTENSION pg_trgm DROP TABLE "+qualifiedExtension)
	dsn, err := url.Parse(targetURL)
	if err != nil {
		t.Fatal(err)
	}
	params := dsn.Query()
	params.Set("search_path", params.Get("search_path")+","+siblingSchema)
	dsn.RawQuery = params.Encode()
	source, _, err := store.OpenWith(ctx, store.Options{DataDir: t.TempDir(), Logger: quietLog()})
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	opts := store.OnlineMoveOptions{Source: source, TargetURL: dsn.String(), Logger: quietLog()}
	move, err := store.OpenOnlineMove(ctx, opts)
	if move != nil {
		move.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "invites_links") || !strings.Contains(err.Error(), "pending Ether migration") {
		t.Fatalf("migration should refuse the same-schema name collision: %v", err)
	}
	row(target, "invites_links", 42)
	exec(target, "DROP TABLE invites_links")
	// An exact Remix name on a database without migration records is
	// a collision, even when the table happens to have the expected shape.
	exec(target, `CREATE TABLE pse_settings(k text PRIMARY KEY, v text NOT NULL);
		INSERT INTO pse_settings VALUES ('private','untouched')`)
	if err := clusterconfig.CheckDestination(ctx, dsn.String()); err == nil || !strings.Contains(err.Error(), "pse_settings") {
		t.Fatalf("Remix name collision not reported: %v", err)
	}
	var value string
	if err := target.QueryRowContext(ctx, "SELECT v FROM pse_settings WHERE k='private'").Scan(&value); err != nil || value != "untouched" {
		t.Fatalf("preflight changed unrelated data: %q, %v", value, err)
	}
	exec(target, "DROP TABLE pse_settings")
	exec(source, "INSERT INTO pse_settings(k,v) VALUES ('remix','kept')")
	if err := clusterconfig.CheckDestination(ctx, dsn.String()); err != nil {
		t.Fatalf("setup refused the shared destination before Ether created any tables: %v", err)
	}
	move, err = store.OpenOnlineMove(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer move.Close()
	if err := move.Run(ctx); err != nil {
		t.Fatal(err)
	}
	// Once this migration has run, an independently created retired
	// name does not participate in the transfer or its reset.
	exec(target, `CREATE TABLE invites_links (id int PRIMARY KEY); INSERT INTO invites_links VALUES (45)`)
	if err := move.Abort(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := target.QueryRowContext(ctx, "SELECT COUNT(*) FROM pse_settings WHERE k='remix'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("aborted move left %d settings: %v", count, err)
	}
	row(sibling, "invites_links", 41)
	row(target, "invites_links", 45)
	row(target, "external_notes", 43)
	row(target, "extension_catalogue", 44)
}

// Live copy must distinguish identical events, including rows changed after
// the initial copy. A PostgreSQL backup must also restore onto ordinary SQLite.
func TestPostgresRemixTransfer(t *testing.T) {
	targetURL := moveTarget(t)
	ctx := t.Context()
	open := func(options store.Options) *sql.DB {
		t.Helper()
		options.Logger = quietLog()
		db, _, err := store.OpenWith(ctx, options)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	exec := func(db *sql.DB, stmt string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	count := func(db *sql.DB, query string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d: %v", query, got, want, err)
		}
	}

	source := open(store.Options{DataDir: t.TempDir()})
	exec(source, `INSERT INTO pse_settings(k,v) VALUES ('remix','kept');
		INSERT INTO audiobook_state VALUES (7,'book',3,'progress',110);
		INSERT INTO newznab_prowlarr_accounts(account) VALUES ('reader');
		INSERT INTO remix_quality_config(id,value) VALUES (1,'custom');
		INSERT INTO pse_seerr_watchlists(scope,owner,last_sync,revision) VALUES ('local',7,321,'before-transfer');
		INSERT INTO pse_seerr_watchlist_items(scope,owner,title_key,position) VALUES ('local',7,42,0),('local',7,19,1);
		INSERT INTO pse_request_events(scope,at,id,event) VALUES ('local',1,42,'old'),('local',1,42,'old')`)
	for range 2 {
		exec(source, `INSERT INTO libnup_deletions VALUES ('a','b','watched','p','movie',123,4);
			INSERT INTO pse_releases_quarantine(id,association_reason) VALUES ('rel','duplicate');
			INSERT INTO pse_release_library_quarantine(release_id,association_reason) VALUES ('rel','duplicate')`)
	}
	target := openPostgresURL(t, targetURL)
	defer target.Close()
	exec(target, `CREATE TABLE pse_external(id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY);
		INSERT INTO pse_external(id) VALUES (700)`)
	move, err := store.OpenOnlineMove(ctx, store.OnlineMoveOptions{Source: source, TargetURL: targetURL, Logger: quietLog()})
	if err != nil {
		t.Fatal(err)
	}
	defer move.Close()
	if err := move.Run(ctx); err != nil {
		t.Fatal(err)
	}
	exec(source, `UPDATE pse_request_events SET event='updated' WHERE rowid=1;
		DELETE FROM pse_request_events WHERE rowid=2;
		INSERT INTO pse_request_events(scope,at,id,event) VALUES ('local',2,42,'added')`)
	if _, err := move.Cutover(ctx); err != nil {
		t.Fatal(err)
	}
	if err := move.RemoveSourceCapture(ctx); err != nil {
		t.Fatal(err)
	}
	move.Close()
	pg := open(store.Options{URL: targetURL})
	if err := store.ConfirmOnlineMove(ctx, pg); err != nil {
		t.Fatal(err)
	}
	count(pg, "INSERT INTO pse_external DEFAULT VALUES RETURNING id", 1)
	exec(pg, `INSERT INTO pse_request_events(scope,at,id,event) VALUES ('local',3,42,'native'),('local',3,42,'native')`)
	check := func(db *sql.DB) {
		t.Helper()
		count(db, "SELECT COUNT(*) FROM pse_settings WHERE k='remix' AND v='kept'", 1)
		count(db, "SELECT COUNT(*) FROM audiobook_state WHERE book='book' AND revision=3", 1)
		count(db, "SELECT COUNT(*) FROM newznab_prowlarr_accounts WHERE account='reader'", 1)
		count(db, "SELECT COUNT(*) FROM remix_quality_config WHERE value='custom'", 1)
		count(db, `SELECT COUNT(*) FROM pse_seerr_watchlists w
			JOIN pse_seerr_watchlist_items i ON i.scope=w.scope AND i.owner=w.owner
			WHERE w.scope='local' AND w.owner=7 AND w.last_sync=321 AND w.revision='before-transfer'
			AND ((i.position=0 AND i.title_key=42) OR (i.position=1 AND i.title_key=19))`, 2)
		count(db, "SELECT COUNT(*) FROM libnup_deletions WHERE reason='watched'", 2)
		count(db, "SELECT COUNT(*) FROM pse_releases_quarantine WHERE id='rel'", 2)
		count(db, "SELECT COUNT(*) FROM pse_release_library_quarantine WHERE release_id='rel'", 2)
		count(db, "SELECT COUNT(*) FROM pse_request_events", 4)
		count(db, "SELECT COUNT(*) FROM pse_request_events WHERE event='updated'", 1)
		count(db, "SELECT COUNT(*) FROM pse_request_events WHERE event='added'", 1)
		count(db, "SELECT COUNT(*) FROM pse_request_events WHERE event='native'", 2)
	}
	check(pg)
	var backup bytes.Buffer
	if err := store.ExportLogical(ctx, pg, &backup); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(backup.Bytes(), []byte(`"table":"pse_external"`)) {
		t.Fatal("backup included another application's table")
	}
	restored := open(store.Options{DataDir: t.TempDir()})
	if err := store.ImportLogical(ctx, restored, &backup); err != nil {
		t.Fatal(err)
	}
	check(restored)
}

// Already running PostgreSQL installations can contain indistinguishable
// events. Upgrading must not give them a shared key or require a transfer.
func TestPostgresRemixTransferUpgrade(t *testing.T) {
	opts := store.Options{URL: moveTarget(t), Logger: quietLog()}
	ctx := t.Context()
	tables := []string{"libnup_deletions", "pse_request_events", "pse_releases_quarantine", "pse_release_library_quarantine"}
	ceiling := map[string]int{}
	for _, table := range tables {
		ceiling["remix_move_"+table] = 0
	}
	old, _, err := store.OpenWith(store.WithMigrationCeiling(ctx, ceiling), opts)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := old.ExecContext(ctx, `INSERT INTO libnup_deletions VALUES ('a','b','watched','p','movie',123,4);
			INSERT INTO pse_request_events VALUES ('local',1,42,'saved');
			INSERT INTO pse_releases_quarantine(id,association_reason) VALUES ('rel','duplicate');
			INSERT INTO pse_release_library_quarantine(release_id,association_reason) VALUES ('rel','duplicate')`); err != nil {
			old.Close()
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	db, _, err := store.OpenWith(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, table := range tables {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE remix_sqlite_rowid IS NULL").Scan(&n); err != nil || n != 2 {
			t.Fatalf("%s retained %d events without a copy key: %v", table, n, err)
		}
	}
}
