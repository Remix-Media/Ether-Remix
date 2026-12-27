package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

func TestSeerrBookIdentity(t *testing.T) {
	b := requests.Audio{Title: "Vingt mille lieues sous les mers", Creator: "Jules Verne"}
	if !bookMatches(b, "Jules.Verne.Vingt.mille.lieues.sous.les.mers.EPUB") || bookMatches(b, "Vingt mille lieues sous les mers.EPUB") || bookMatches(b, "Jules Verne - Vingt mille lieues sous les mersantilles") {
		t.Fatal("title/author boundaries")
	}
	for _, v := range []string{`["Jules Verne"]`, `[{"name":"Jules Verne"}]`} {
		if !bookAuthor([]byte(v), b.Creator) || bookAuthor([]byte(v), "Jules") {
			t.Fatal("author format")
		}
	}
}

func TestSeerrImportRequiresCatalogAndRecoversAfterScanFailure(t *testing.T) {
	a, s := audioFixture(t)
	dir := t.TempDir()
	vars := pseenv.Snapshot()
	vars["PSE_STREAM_FIRST"] = "on"
	vars["PSE_BOOK_AUDIO_ROOT"] = dir
	defer pseenv.Replace(vars)()
	c := requests.Load()
	owner, err := a.users.Authenticate(t.Context(), "test-owner")
	if err != nil {
		t.Fatal(err)
	}
	ctx := core.WithCatalogViewer(t.Context(), owner)
	a.ownedMedia()
	l := pseRuntimeOf(a).local
	if err = l.Add(ctx, localmedia.Root{Name: "Books", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Rejected", "Accepted", "Staged", "Missing"} {
		dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"audiobook","title":"`+title+`","authors":["Test"]}`)
		pending, err := s.AudioList(ctx, c, "review")
		if err != nil || len(pending) != 1 {
			t.Fatal(err, pending)
		}
		b := pending[0]
		if err = s.MoveAudio(ctx, c, b, "acquiring", "{}", ""); err != nil {
			t.Fatal(err)
		}
		b.State = "acquiring"
		b.Receipt = "{}"
		check := func(expected string) {
			t.Helper()
			row, e := s.AudioItem(ctx, c, b.ID)
			if e != nil || row.State != expected {
				t.Fatalf("%s: got %s want %s, err=%v", title, row.State, expected, e)
			}
		}
		l.Probe = func(context.Context, *os.File, string) (localmedia.File, error) {
			if title == "Rejected" {
				return localmedia.File{}, errors.New("bad container")
			}
			return localmedia.File{Duration: 3, BookTagVersion: 1}, nil
		}
		if title == "Staged" || title == "Missing" {
			// Simulate process exit after persisting intent but before os.Link.
			roots, e := l.Roots(ctx)
			if e != nil || len(roots) != 1 {
				t.Fatal(e)
			}
			stage := filepath.Join(dir, ".partial-1234")
			if e = os.WriteFile(stage, []byte("test"), 0600); e != nil {
				t.Fatal(e)
			}
			st, e := os.Stat(stage)
			if e != nil {
				t.Fatal(e)
			}
			receipt := bookReceipt{Import: &bookImport{Root: roots[0].ID, Staged: filepath.Base(stage), Size: st.Size(), Modified: st.ModTime().UnixNano(), Ext: ".m4b"}}
			if title == "Missing" {
				receipt.Job.ID = "existing"
				if e = os.Remove(stage); e != nil {
					t.Fatal(e)
				}
			}
			raw, e := json.Marshal(receipt)
			if e != nil {
				t.Fatal(e)
			}
			if e = s.MoveAudio(ctx, c, b, "importing", string(raw), ""); e != nil {
				t.Fatal(e)
			}
			if title == "Missing" {
				b.State, b.Receipt = "importing", string(raw)
				a.receiveOneSeerrFile(ctx, c, s, b)
				check("acquiring")
				row, err := s.AudioItem(ctx, c, b.ID)
				var resumed bookReceipt
				if err != nil || json.Unmarshal([]byte(row.Receipt), &resumed) != nil || resumed.Job.ID != "existing" || resumed.Import != nil {
					t.Fatal("provider job lost", err)
				}
				continue
			}
			a.receiveSeerrFile(ctx, c, s)
			check("local")
			if _, e = os.Stat(stage); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("stage retained", e)
			}
			continue
		}
		l.Publish = func(context.Context, localmedia.Root, []localmedia.File) error {
			if title == "Accepted" {
				return errors.New("interrupted publication")
			}
			return nil
		}
		a.importSeerrAudio(ctx, c, s, b, bookReceipt{}, "test.m4b", 4, strings.NewReader("abc"))
		check("acquiring")
		a.importSeerrAudio(ctx, c, s, b, bookReceipt{}, "test.m4b", 4, strings.NewReader("abcd"))
		if title == "Rejected" {
			check("uncertain")
			continue
		}
		check("importing")
		l.Publish = nil
		row, _ := s.AudioItem(ctx, c, b.ID)
		a.receiveOneSeerrFile(ctx, c, s, row)
		check("local")
	}
}

func TestBookRetryRequiresDefiniteRefusal(t *testing.T) {
	transport := errors.New("connection lost")
	if bookRetryable(transport) || !bookRetryable(errors.Join(core.ErrNotSubmitted, transport)) || !bookRetryable(core.ErrDownloadRefused) {
		t.Fatal("unsafe retry classification")
	}
}

func TestBookPublicationNeverReplacesAnotherFile(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, ".partial-123")
	target := filepath.Join(dir, "target.m4b")
	if err := os.WriteFile(stage, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(stage)
	if err != nil {
		t.Fatal(err)
	}
	p := bookImport{Staged: filepath.Base(stage), Size: 4, Modified: st.ModTime().UnixNano()}
	if err = os.WriteFile(target, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chtimes(target, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(p.publish(dir, "target.m4b"), core.ErrWrongContent) {
		t.Fatal("conflicting target accepted")
	}
	if raw, e := os.ReadFile(target); e != nil || string(raw) != "keep" {
		t.Fatal("conflicting target replaced")
	}
	if err = os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err = os.Link(stage, target); err != nil {
		t.Fatal(err)
	}
	// Crash after link but before staging cleanup, then after cleanup.
	for range 2 {
		if err = p.publish(dir, "target.m4b"); err != nil {
			t.Fatal(err)
		}
	}
	p.Staged = "../outside"
	if !errors.Is(p.publish(dir, "target.m4b"), core.ErrWrongContent) {
		t.Fatal("invalid stage accepted")
	}
}

func TestSeerrConversionSurvivesPollCancellation(t *testing.T) {
	a, s := audioFixture(t)
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"ebook","title":"Volume","authors":["Test"]}`)
	cfg := requests.Load()
	rows, err := s.AudioList(t.Context(), cfg, "review")
	if err != nil || len(rows) != 1 {
		t.Fatal(err, rows)
	}
	b := rows[0]
	if err = s.MoveAudio(t.Context(), cfg, b, "uncertain", "receipt", ""); err != nil {
		t.Fatal(err)
	}
	poll, cancel := context.WithCancel(t.Context())
	cancel()
	saveSeerrConversion(poll, s, cfg, b, "job-123", "voice")
	row, err := s.AudioItem(t.Context(), cfg, b.ID)
	if err != nil || row.State != "conversion" || row.Receipt != "job-123" || row.Revision != "voice" {
		t.Fatal(err, row.State)
	}
}
