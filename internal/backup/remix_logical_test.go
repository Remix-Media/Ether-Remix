package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const legacyRemixDump = `{"format":"ether-logical","version":1,"dialect":"postgres","migrations":{"pse_settings":1}}
{"end":true,"tables":0,"rows":0}
`

func TestRemixLogicalPublicationRequiresDeclaredTables(t *testing.T) {
	const complete = `{"format":"ether-logical","version":1,"dialect":"postgres","migrations":{"pse_settings":1}}
{"table":"pse_settings","columns":["k","v"],"types":["text","text"]}
{"end":true,"tables":1,"rows":0}
`
	for _, dump := range []string{legacyRemixDump, complete} {
		tw := tar.NewWriter(io.Discard)
		err := writeLogicalBundle(t.Context(), func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, dump)
			return err
		}, tw, time.Now())
		if dump == legacyRemixDump {
			if err == nil || !strings.Contains(err.Error(), "required Remix tables") {
				t.Fatalf("publication of an incomplete backup: %v", err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// Build old archives without going through today's publication check.
func legacyRemixBundle(t *testing.T, parts bool) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	tw := tar.NewWriter(gz)
	const config = `{"server":{}}`
	hash := func(s string) string {
		t.Helper()
		digest, err := hashReader(strings.NewReader(s))
		if err != nil {
			t.Fatal(err)
		}
		return digest
	}
	m := Manifest{Version: 1, Created: time.Now().UTC(), Dialect: "postgres", LogicalParts: parts, SHA256: map[string]string{"config.json": hash(config)}}
	if !parts {
		m.SHA256[LogicalDumpFile] = hash(legacyRemixDump)
	}
	if err := writeManifest(tw, &tar.Header{Name: "manifest.json", Mode: 0600}, m); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := writeLogicalEntry(tw, name, []byte(data), m.Created); err != nil {
			t.Fatal(err)
		}
	}
	write("config.json", config)
	if parts {
		write(logicalPart, legacyRemixDump)
		end, err := json.Marshal(logicalSummary{Size: int64(len(legacyRemixDump)), SHA256: hash(legacyRemixDump)})
		if err != nil {
			t.Fatal(err)
		}
		write(logicalEnd, string(end))
	} else {
		write(LogicalDumpFile, legacyRemixDump)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestStageIncompleteRemixBackups(t *testing.T) {
	for _, upload := range []bool{false, true} {
		dir := t.TempDir()
		bundle := legacyRemixBundle(t, upload)
		var st Staged
		var err error
		if upload {
			r := bytes.NewReader(encrypt(t, bundle, testPassword))
			st, err = StageUpload(t.Context(), dir, r, testPassword, "old.etherbackup")
		} else {
			const name = "ether-legacy.tar.gz"
			if err := os.Mkdir(filepath.Join(dir, "backups"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "backups", name), bundle, 0600); err != nil {
				t.Fatal(err)
			}
			st, err = StageLocal(t.Context(), dir, name)
		}
		if err != nil || !st.Logical || !st.RemixIncomplete {
			t.Fatalf("upload=%v: staged=%+v, err=%v", upload, st, err)
		}
		info, err := StagedInfo(dir, st.ID)
		if err != nil || !info.RemixIncomplete {
			t.Fatalf("lost warning: %+v, err=%v", info, err)
		}
		data, err := os.ReadFile(filepath.Join(st.Path, LogicalDumpFile))
		if err != nil || string(data) != legacyRemixDump {
			t.Fatalf("old dump changed: %v", err)
		}
	}
}
