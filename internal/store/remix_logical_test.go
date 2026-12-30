package store

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestLogicalRemixInventory(t *testing.T) {
	for _, tc := range []struct {
		name, dialect, migrations string
		tables                    []string
		incomplete                bool
	}{
		{"Ether", "postgres", `{"auth":1}`, nil, false},
		{"SQLite", "sqlite", `{"pse_settings":1}`, nil, false},
		{"missing settings", "postgres", `{"pse_settings":1}`, nil, true},
		{"empty settings", "postgres", `{"pse_settings":1}`, []string{"pse_settings"}, false},
		{"missing requests", "postgres", `{"pse_requests":1}`, []string{"pse_request_events"}, true},
		{"missing events", "postgres", `{"pse_requests":1}`, []string{"pse_requests"}, true},
		{"empty request tables", "postgres", `{"pse_requests":1}`, []string{"pse_requests", "pse_request_events"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dump strings.Builder
			fmt.Fprintf(&dump, `{"format":"ether-logical","version":1,"dialect":%q,"migrations":%s,"remixIncomplete":%t}`+"\n", tc.dialect, tc.migrations, !tc.incomplete)
			for _, table := range tc.tables {
				fmt.Fprintf(&dump, `{"table":%q,"columns":["id"],"types":["integer"]}`+"\n", table)
			}
			fmt.Fprintf(&dump, `{"end":true,"tables":%d,"rows":0}`+"\n", len(tc.tables))
			h, err := ValidateLogical(strings.NewReader(dump.String()))
			if err != nil || h.RemixIncomplete != tc.incomplete {
				t.Fatalf("incomplete=%v, want %v, err=%v", h.RemixIncomplete, tc.incomplete, err)
			}
		})
	}
}

func TestLogicalRemixRestoreKeepsAvailableRows(t *testing.T) {
	const dump = `{"format":"ether-logical","version":1,"dialect":"postgres","migrations":{"pse_settings":1}}
{"table":"storetest_settings","columns":["id","note"],"types":["integer","text"]}
[1,"restored value"]
{"end":true,"tables":1,"rows":1}
`
	for _, backup := range []bool{false, true} {
		db := openSQLiteMemory(t)
		ctx := t.Context()
		if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations(component,version) VALUES('pse_settings',1)`); err != nil {
			t.Fatal(err)
		}
		if backup {
			ctx = WithBackupRestore(ctx)
		}
		var logs bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
		err := ImportLogical(ctx, db, strings.NewReader(dump))
		slog.SetDefault(previous)
		if err != nil {
			t.Fatal(err)
		}
		var note string
		if err := db.QueryRowContext(ctx, `SELECT note FROM storetest_settings WHERE id=1`).Scan(&note); err != nil || note != "restored value" {
			t.Fatalf("note=%q, err=%v", note, err)
		}
		if strings.Contains(logs.String(), "missing Remix tables") != backup || strings.Contains(logs.String(), note) {
			t.Fatalf("unexpected restore warning for backup=%v: %s", backup, logs.String())
		}
	}
}
