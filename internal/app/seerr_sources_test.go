package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

func TestSeerrEPUBMatchesLocalWorkerLimit(t *testing.T) {
	b := requests.Audio{Kind: "ebook", Title: "Volume", Creator: "Author"}
	r := core.Release{Protocol: core.ProtocolTorrent, Name: "Author.Volume.EPUB", NZBURL: "descriptor", Size: 25 << 20}
	if !bookEdition(b, r) {
		t.Fatal("valid EPUB excluded")
	}
	r.Size++
	if bookEdition(b, r) {
		t.Fatal("worker cannot process an EPUB over 25 MiB")
	}
}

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

func TestSeerrBookFilename(t *testing.T) {
	p := bookImport{Ext: ".m4b"}
	b := requests.Audio{ID: 73, Title: "../Aux : Le rêve\n?*<>|\\/" + strings.Repeat("本", 100)}
	if got := p.filename(b); got != "SeerrNG-73.m4b" {
		t.Fatal("legacy recovery path changed", got)
	}
	p.Named = true
	got := p.filename(b)
	if !strings.HasPrefix(got, "SeerrNG-73 - Aux Le rêve") || !strings.HasSuffix(got, p.Ext) || len(got) > 255 ||
		!utf8.ValidString(got) || filepath.Base(got) != got || strings.ContainsAny(got, "<>:\"/\\|?*\n") {
		t.Fatalf("unsafe filename %q", got)
	}
	b.ID++
	if p.filename(b) == got {
		t.Fatal("same title reused a destination")
	}
}

func TestSeerrImportRequiresCatalogAndRecoversAfterScanFailure(t *testing.T) {
	a, s := audioFixture(t)
	// This test drives each poll and replaces the probe and publisher.
	// Wait for the startup scan and transfer loop before taking control.
	a.background.Close()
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
	if a.bookImportReady(ctx) {
		t.Fatal("unregistered audiobook root accepted")
	}
	if err = l.Add(ctx, localmedia.Root{Name: "Books", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	if !a.bookImportReady(ctx) {
		t.Fatal("registered local library rejected")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("hard link probe left files", err)
	}
	for _, title := range []string{"Rejected", "Retry", "Accepted", "Staged", "Missing"} {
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
				t.Fatalf("%s: got %s want %s, err=%v, scan=%+v", title, row.State, expected, e, l.Status())
			}
		}
		failProbe := title == "Rejected" || title == "Retry"
		l.Probe = func(context.Context, *os.File, string) (localmedia.File, error) {
			if failProbe {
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
		check("importing")
		if failProbe {
			row, err := s.AudioItem(ctx, c, b.ID)
			var pending bookReceipt
			if err != nil || json.Unmarshal([]byte(row.Receipt), &pending) != nil || pending.Import == nil || !pending.Import.ProbeRetried {
				t.Fatalf("missing durable probe retry for %s: %v", title, err)
			}
			failProbe = title == "Rejected"
			a.receiveOneSeerrFile(ctx, c, s, row)
			if failProbe {
				check("uncertain")
			} else {
				check("local")
			}
			continue
		}
		l.Publish = nil
		row, _ := s.AudioItem(ctx, c, b.ID)
		a.receiveOneSeerrFile(ctx, c, s, row)
		check("local")
	}
}

func TestBookRetryRequiresDefiniteRefusal(t *testing.T) {
	transport := errors.New("connection lost")
	if bookRetryable(errors.Join(core.ErrSubmissionUncertain, core.ErrDownloadRefused)) || bookRetryable(transport) || !bookRetryable(errors.Join(core.ErrNotSubmitted, transport)) || !bookRetryable(core.ErrDownloadRefused) {
		t.Fatal("unsafe retry classification")
	}
}

type interruptedBookReader struct {
	reader io.Reader
	stop   func()
}

func (r *interruptedBookReader) Read(dst []byte) (int, error) {
	if r.stop != nil {
		r.stop()
		r.stop = nil
	}
	return r.reader.Read(dst)
}

func TestSeerrGroupedBookStreaming(t *testing.T) {
	a, s := audioFixture(t)
	a.background.Close()
	vars := pseenv.Snapshot()
	vars["PSE_STREAM_FIRST"] = "on"
	defer pseenv.Replace(vars)()
	c := requests.Load()
	owner, err := a.users.Authenticate(t.Context(), "test-owner")
	if err != nil {
		t.Fatal(err)
	}
	ctx := core.WithCatalogViewer(t.Context(), owner)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Volume"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"10.mp3", "2.mp3"} {
		if err := os.WriteFile(filepath.Join(dir, "Volume", name), []byte("book"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	l := &localmedia.Library{DB: a.db, Publish: a.publishLocalMedia, Probe: func(context.Context, *os.File, string) (localmedia.File, error) {
		return localmedia.File{Duration: 120, MIME: "audio/mpeg", Author: "Test", BookTagVersion: 1}, nil
	}}
	if err := l.Add(ctx, localmedia.Root{Name: "Books", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"audiobook","title":"Volume","authors":["Test"]}`)
	rows, err := s.AudioList(ctx, c, "review")
	if err != nil || len(rows) != 1 {
		t.Fatal("review", len(rows), err)
	}
	b := rows[0]
	localOnly := pseenv.Snapshot()
	localOnly["PSE_AUDIOBOOK_STREAMING"] = "off"
	defer pseenv.Replace(localOnly)()
	choices, pending := a.bookStreams(ctx, b)
	if pending || len(choices) != 1 || choices[0].Title != b.Title || !choices[0].Playable || choices[0].Index != 1 {
		t.Fatalf("grouped book: %+v, pending=%t", choices, pending)
	}
	other := b
	other.Creator = "Other"
	if got, _ := a.bookStreams(ctx, other); len(got) != 0 {
		t.Fatal("wrong author matched")
	}
	denied := core.WithCatalogViewer(t.Context(), &core.User{ID: owner.ID + 1})
	if got, _ := a.bookStreams(denied, b); len(got) != 0 {
		t.Fatal("private books exposed to another viewer")
	}
	// No credential key: a token cannot be issued. Don't report a pending
	// search, return partial choices, or expose the encryption error.
	unsealed := &App{db: a.db, users: a.users, libraries: a.libraries, pluginsRT: a.pluginsRT, cfg: &config.Store{}}
	if body := adminTestAudio(t, unsealed, s, fmt.Sprintf(`{"id":%d,"action":"choices"}`, b.ID), 409); strings.TrimSpace(body) != "action indisponible" {
		t.Fatal("unexpected response to a failed token seal")
	}
	var options struct{ Choices []struct{ Playback bool } }
	body := adminTestAudio(t, a, s, fmt.Sprintf(`{"id":%d,"action":"choices"}`, b.ID), 200)
	if json.Unmarshal([]byte(body), &options) != nil || len(options.Choices) != 1 || !options.Choices[0].Playback {
		t.Fatal("local book not offered for playback")
	}
	confirm := audioSelection(t, a, s, b.ID)
	disabled := pseenv.Snapshot()
	disabled["PSE_AUDIOBOOK_LOCAL"] = "off"
	restore := pseenv.Replace(disabled)
	adminTestAudio(t, a, s, confirm, 409)
	restore()
	allow := rejectSeerrWrite(t, a.db, "reject_stream", "UPDATE", "pse_request_audio", "NEW.state='stream'")
	adminTestAudio(t, a, s, confirm, 409)
	allow()
	if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "review" || row.Receipt != "" {
		t.Fatalf("failed stream confirmation stranded request: %+v %v", row, err)
	}
	adminTestAudio(t, a, s, confirm, 200)
	adminTestAudio(t, a, s, confirm, 409)
	if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "stream" || row.Receipt != fmt.Sprint(int64(choices[0].Identity().MemberKey)) {
		t.Fatalf("stream receipt: %+v %v", row, err)
	}
}

func TestSeerrImportInterruptedCopy(t *testing.T) {
	a, s := audioFixture(t)
	a.background.Close()
	dir := t.TempDir()
	vars := pseenv.Snapshot()
	vars["PSE_STREAM_FIRST"], vars["PSE_BOOK_AUDIO_ROOT"] = "on", dir
	defer pseenv.Replace(vars)()
	c := requests.Load()
	owner, err := a.users.Authenticate(t.Context(), "test-owner")
	if err != nil {
		t.Fatal(err)
	}
	ctx := core.WithCatalogViewer(t.Context(), owner)
	a.ownedMedia()
	if err := pseRuntimeOf(a).local.Add(ctx, localmedia.Root{Name: "Books", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"audiobook","title":"Interrupted","authors":["Test"]}`)
	review, err := s.AudioList(ctx, c, "review")
	if err != nil || len(review) != 1 {
		t.Fatal("expected one request", err)
	}
	b := review[0]
	original := bookReceipt{Job: debrid.BookJob{Account: "account", ID: "remote", SourceKey: "source"}}
	raw, _ := json.Marshal(original)
	if err := s.MoveAudio(ctx, c, b, "acquiring", string(raw), ""); err != nil {
		t.Fatal(err)
	}
	read := func(state string) (requests.Audio, bookReceipt) {
		t.Helper()
		row, err := s.AudioItem(ctx, c, b.ID)
		var r bookReceipt
		if err != nil || row.State != state || json.Unmarshal([]byte(row.Receipt), &r) != nil || r.Job != original.Job {
			t.Fatalf("lost provider receipt or state, got %s want %s: %v", row.State, state, err)
		}
		return row, r
	}
	unrelated := filepath.Join(dir, ".partial-123")
	if err := os.WriteFile(unrelated, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for i, data := range []string{"ab", "abcd", "abc"} {
		row, r := read("acquiring")
		if r.Import != nil {
			t.Fatal("stale stage remained in receipt")
		}
		// Interrupt before the final metadata write. Both partial and
		// full-length uncommitted copies must be recovered, never published.
		run, cancel := context.WithCancel(ctx)
		reader := &interruptedBookReader{reader: strings.NewReader(data), stop: func() {
			defer cancel()
			_, persisted := read("importing")
			if persisted.Import == nil || !persisted.Import.Copying || !persisted.Import.hasOwnerLink() {
				t.Fatal("stage was not reserved before the first byte")
			}
		}}
		a.importSeerrAudio(run, c, s, row, r, "test.m4b", 4, reader)
		cancel()
		pending, r := read("importing")
		if r.Import == nil || !r.Import.Copying {
			t.Fatal("cancellation lost the in-progress stage")
		}
		stage := filepath.Join(dir, r.Import.Staged)
		if got, err := os.ReadFile(stage); err != nil || string(got) != data {
			t.Fatal("missing interrupted stage", err)
		}
		if i == 1 {
			// Persist the identity, then stop after only the first unlink.
			err := r.Import.discardPartial(dir, func(id bookPartialID) error {
				r.Import.Cleanup = &id
				raw, err := json.Marshal(r)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.MoveAudio(ctx, c, pending, "importing", string(raw), ""); err != nil {
					t.Fatal(err)
				}
				return context.Canceled
			})
			if !errors.Is(err, context.Canceled) {
				t.Fatal("expected interruption before unlink", err)
			}
			if err := os.Remove(stage); err != nil {
				t.Fatal(err)
			}
			pending, _ = read("importing")
		}
		if i == 2 {
			if err := os.Remove(stage); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(stage, []byte("other"), 0600); err != nil {
				t.Fatal(err)
			}
			a.receiveOneSeerrFile(ctx, c, s, pending)
			read("uncertain")
			if got, err := os.ReadFile(stage); err != nil || string(got) != "other" {
				t.Fatal("foreign replacement removed", err)
			}
			break
		}
		a.receiveOneSeerrFile(ctx, c, s, pending)
		read("acquiring")
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(unrelated) {
			t.Fatal("partial files accumulated or unrelated file removed", err)
		}
	}
}

func TestSeerrImportInterruptedBeforeOwnerLink(t *testing.T) {
	a, s := audioFixture(t)
	a.background.Close() // Drive both recovery polls explicitly.
	dir := t.TempDir()
	vars := pseenv.Snapshot()
	vars["PSE_STREAM_FIRST"], vars["PSE_BOOK_AUDIO_ROOT"] = "on", dir
	defer pseenv.Replace(vars)()
	c := requests.Load()
	owner, err := a.users.Authenticate(t.Context(), "test-owner")
	if err != nil {
		t.Fatal(err)
	}
	ctx := core.WithCatalogViewer(t.Context(), owner)
	a.ownedMedia()
	lib := pseRuntimeOf(a).local
	if err := lib.Add(ctx, localmedia.Root{Name: "Books", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	roots, err := lib.Roots(ctx)
	if err != nil || len(roots) != 1 {
		t.Fatal("expected one book root", err)
	}
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"audiobook","title":"Interrupted","authors":["Test"]}`)
	review, err := s.AudioList(ctx, c, "review")
	if err != nil || len(review) != 1 {
		t.Fatal("expected one request", err)
	}
	b := review[0]
	receipt := bookReceipt{
		Job:    debrid.BookJob{Account: "account", ID: "remote", SourceKey: "source"},
		Import: &bookImport{Root: roots[0].ID, Staged: ".partial-rmx-" + strings.Repeat("A", 26), Ext: ".m4b", Size: 4, Copying: true, Named: true},
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MoveAudio(ctx, c, b, "importing", string(raw), ""); err != nil {
		t.Fatal(err)
	}
	// Crash after exclusive creation, before the .owner link or first byte.
	// An empty file at the reserved path still does not prove ownership.
	stage := filepath.Join(dir, receipt.Import.Staged)
	if err := os.WriteFile(stage, nil, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(stage)
	if err != nil {
		t.Fatal(err)
	}
	for poll := 1; poll <= 2; poll++ {
		a.receiveSeerrFile(ctx, c, s)
		row, err := s.AudioItem(ctx, c, b.ID)
		if err != nil || row.State != "uncertain" || row.Receipt != string(raw) {
			t.Fatalf("poll %d: lost receipt or manual review, state=%s err=%v", poll, row.State, err)
		}
		st, err := os.Lstat(stage)
		if err != nil || !os.SameFile(before, st) || st.Size() != 0 || !st.ModTime().Equal(before.ModTime()) {
			t.Fatalf("poll %d: unverified stage removed or changed: %v", poll, err)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Fatalf("poll %d: unexpected publication, ownership link or second stage: %v %v", poll, entries, err)
		}
	}
}

func TestBookInterruptedCleanupRejectsChanges(t *testing.T) {
	for _, change := range []string{"missing proof", "replacement", "modified", "symlink"} {
		t.Run(change, func(t *testing.T) {
			dir := t.TempDir()
			p := bookImport{Staged: ".partial-rmx-" + strings.Repeat("A", 26), Copying: true, Size: 8}
			stage := filepath.Join(dir, p.Staged)
			owner := stage + ".owner"
			if err := os.WriteFile(stage, []byte("data"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(stage, owner); err != nil {
				t.Fatal(err)
			}
			err := p.discardPartial(dir, func(id bookPartialID) error {
				p.Cleanup = &id
				return context.Canceled
			})
			if !errors.Is(err, context.Canceled) || p.Cleanup == nil || p.Cleanup.Size != 4 {
				t.Fatal("expected actual partial file identity before removal", err)
			}
			if err := os.Remove(stage); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "missing proof":
				p.Cleanup = nil
			case "replacement", "symlink":
				// Keep the inode in use and reproduce the exact size and mtime.
				if err := os.Rename(owner, stage+".original"); err != nil {
					t.Fatal(err)
				}
				if change == "symlink" {
					if err := os.Symlink(stage+".original", owner); err != nil {
						t.Skip(err)
					}
					break
				}
				if err := os.WriteFile(owner, []byte("data"), 0600); err != nil {
					t.Fatal(err)
				}
				mt := time.Unix(0, p.Cleanup.Modified)
				if err := os.Chtimes(owner, mt, mt); err != nil {
					t.Fatal(err)
				}
			case "modified":
				mt := time.Unix(0, p.Cleanup.Modified).Add(time.Minute)
				if err := os.Chtimes(owner, mt, mt); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.discardPartial(dir, nil); !errors.Is(err, core.ErrWrongContent) {
				t.Fatal("ambiguous owner accepted", err)
			}
			if got, err := os.ReadFile(owner); err != nil || string(got) != "data" {
				t.Fatal("ambiguous owner damaged or removed", err)
			}
		})
	}
}

func TestBookStageRejectsSymlinkAndResumesPublication(t *testing.T) {
	dir := t.TempDir()
	p := bookImport{Staged: ".partial-rmx-" + strings.Repeat("A", 26), Copying: true, Size: 4}
	if err := p.discardPartial(dir, nil); err != nil {
		t.Fatal("crash before stage creation", err)
	}
	stage := filepath.Join(dir, p.Staged)
	if err := os.WriteFile(stage, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.discardPartial(dir, nil); !errors.Is(err, core.ErrWrongContent) {
		t.Fatal("a stage name alone does not establish ownership", err)
	}
	if err := os.Symlink(stage, stage+".owner"); err == nil {
		if err = p.discardPartial(dir, nil); !errors.Is(err, core.ErrWrongContent) {
			t.Fatal("symlink accepted as proof of ownership", err)
		}
		if err = os.Remove(stage + ".owner"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(stage, stage+".owner"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(stage)
	if err != nil {
		t.Fatal(err)
	}
	p.Modified = st.ModTime().UnixNano()
	if err := p.publish(dir, "title.m4b"); !errors.Is(err, core.ErrWrongContent) {
		t.Fatal("publish accepted uncommitted content", err)
	}
	p.Copying = false
	// Stop after publication and ownership link cleanup, before stage unlink.
	if err = os.Link(stage, filepath.Join(dir, "title.m4b")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(stage + ".owner"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := p.publish(dir, "title.m4b"); err != nil {
			t.Fatal(err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "title.m4b" {
		t.Fatal("stage not reclaimed after publication", err)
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
	b.Receipt = "receipt"
	if err = s.MoveAudio(t.Context(), cfg, b, "uncertain", b.Receipt, ""); err != nil {
		t.Fatal(err)
	}
	poll, cancel := context.WithCancel(t.Context())
	cancel()
	a.saveSeerrConversion(poll, s, cfg, b, "job-123", "voice")
	row, err := s.AudioItem(t.Context(), cfg, b.ID)
	if err != nil || row.State != "conversion" || row.Receipt != "job-123" || row.Revision != "voice" {
		t.Fatal(err, row.State)
	}
}

func TestSeerrConversionRestoresFailedAcknowledgement(t *testing.T) {
	a, s := audioFixture(t)
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"ebook","title":"Volume","authors":["Test"]}`)
	ctx, c := t.Context(), requests.Load()
	rows, err := s.AudioList(ctx, c, "review")
	if err != nil || len(rows) != 1 {
		t.Fatal(err, rows)
	}
	b := rows[0]
	b.Receipt = "provider-receipt"
	if err := s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, ""); err != nil {
		t.Fatal(err)
	}
	allowConversion := rejectSeerrWrite(t, a.db, "reject_conversion", "UPDATE", "pse_request_audio", "NEW.state='conversion'")
	job := strings.Repeat("a", 32)
	a.saveSeerrConversion(ctx, s, c, b, job, "voice")
	dir := filepath.Join(a.opts.DataDir, "seerr-conversions")
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal("missing acknowledgement", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
	if err != nil || strings.Contains(string(raw), job) || strings.Contains(string(raw), b.Receipt) {
		t.Fatal("unsealed receipt", err)
	}
	a.restoreSeerrConversions(ctx, c, s)
	allowConversion()
	other := c
	other.Base += "/other"
	a.restoreSeerrConversions(ctx, other, s)
	if row, e := s.AudioItem(ctx, c, b.ID); e != nil || row.State != "uncertain" {
		t.Fatal(e, row.State)
	}
	a.restoreSeerrConversions(ctx, c, s)
	if row, e := s.AudioItem(ctx, c, b.ID); e != nil || row.State != "conversion" || row.Receipt != job || row.Revision != "voice" {
		t.Fatal(e, row.State)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("acknowledgement retained", err)
	}
}

func TestSeerrBookLinkFailure(t *testing.T) {
	for _, e := range []error{syscall.EPERM, syscall.EOPNOTSUPP, syscall.EROFS, errors.ErrUnsupported} {
		if !permanentBookLinkError(&os.LinkError{Op: "link", Err: e}) {
			t.Fatal(e)
		}
	}
	if permanentBookLinkError(syscall.EINTR) || permanentBookLinkError(os.ErrExist) {
		t.Fatal("transient or existing link treated as permanent")
	}
}

func TestSeerrBookPollingIndependent(t *testing.T) {
	a, _ := audioFixture(t)
	transfer := make(chan struct{})
	converted := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() {
		a.seerrAudioLoop(func(ctx context.Context, _ requests.Config, _ *requests.Service) {
			close(transfer)
			<-ctx.Done()
		})(ctx)
	})
	select {
	case <-transfer:
	case <-ctx.Done():
		t.Fatal("transfer did not start")
	}
	wg.Go(func() {
		a.seerrAudioLoop(func(context.Context, requests.Config, *requests.Service) { close(converted) })(ctx)
	})
	select {
	case <-converted:
	case <-ctx.Done():
		t.Fatal("conversion blocked")
	}
	cancel()
	wg.Wait()
}

func TestSeerrEPUBChoices(t *testing.T) {
	for _, tc := range []struct {
		voice, revision string
		direct, legacy  bool
	}{
		{"voice", "rev", true, true},
		{"voice", "rev", false, true},
		{"voice", "", true, false},
		{"", "rev", false, false},
	} {
		var releases []core.Release
		if tc.direct || tc.voice == "" {
			releases = []core.Release{{Name: "Edition"}}
		}
		var direct, legacy bool
		err := addSeerrEPUBChoices(tc.voice, tc.revision, releases, func(label string, opt audioChoice) error {
			if opt.Voice != "voice" {
				t.Fatal("missing voice")
			}
			if opt.Release != nil && opt.Revision == "" && opt.Release.Name == "Edition" {
				direct = true
			} else if opt.Release == nil && opt.Revision == "rev" && strings.HasPrefix(label, "EbookRequest") {
				legacy = true
			} else {
				t.Fatal("invalid choice")
			}
			return nil
		})
		if err != nil || tc.direct != direct || tc.legacy != legacy {
			t.Fatal(tc, err, direct, legacy)
		}
	}
}

func TestSeerrTransferRecovery(t *testing.T) {
	a, s := audioFixture(t)
	ctx := t.Context()
	hash := strings.Repeat("a", 40)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("recovery attempted %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/status":
			fmt.Fprint(w, `{"version":"4.10.0"}`)
		case "/api/categories":
			fmt.Fprint(w, `[{"name":"Remix Ebooks","targets":["VPN1"]}]`)
		case "/api/engines":
			fmt.Fprint(w, `[{"id":"VPN1","bind_interface":"hgvpn1","listening":true}]`)
		case "/api/v2/torrents/info":
			fmt.Fprintf(w, `[{"category":"Remix Ebooks","hash":"%s","progress":0.1}]`, hash)
		case "/api/torrents/" + hash + "/limits":
			fmt.Fprintf(w, `{"info_hash":%q,"copies":[{"engine":"VPN1"}]}`, hash)
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer srv.Close()
	vars := pseenv.Snapshot()
	vars["PSE_TORRENT"] = "on"
	vars["PSE_TORRENT_CLIENT"] = "hydranos"
	vars["PSE_TORRENT_URL"] = srv.URL
	vars["PSE_TORRENT_KEY"] = "test"
	vars["PSE_STREAM_FIRST"] = "on"
	defer pseenv.Replace(vars)()
	c := requests.Load()
	worker := &App{cfg: a.cfg, opts: a.opts, debrid: debrid.NewService(config.Debrid{}, debrid.Options{DB: a.db})}
	for _, name := range []string{"ledger", "sealed", "hydranos", "unknown"} {
		dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"ebook","title":"`+name+`","authors":["Test"]}`)
		rows, err := s.AudioList(ctx, c, "review")
		if err != nil || len(rows) != 1 {
			t.Fatal(err)
		}
		b := rows[0]
		job := debrid.BookJob{Account: "test", Protocol: "nzb", SourceKey: name}
		pending := bookReceipt{Job: job, Pending: true, Voice: "voice"}
		if name == "hydranos" {
			pending.Job = debrid.BookJob{}
			pending.Hash = hash
			target, _, err := hydraBooks()
			if err != nil {
				t.Fatal(err)
			}
			pending.Hydranos = bookTarget(target)
		} else {
			id := ""
			if name == "ledger" {
				id = "accepted"
			}
			if _, err := a.db.Exec("INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES(?,?,?)", job.Account, job.SourceKey, id); err != nil {
				t.Fatal(err)
			}
		}
		raw, _ := json.Marshal(pending)
		if err := s.MoveAudio(ctx, c, b, "uncertain", string(raw), ""); err != nil {
			t.Fatal(err)
		}
		b.State, b.Receipt = "uncertain", string(raw)
		if name == "sealed" {
			job.ID = "accepted"
			if err := worker.saveBookAck(job); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(worker.bookAckPath(job))
			if err != nil || strings.Contains(string(raw), job.ID) {
				t.Fatal("unsealed receipt", err)
			}
		}
		worker.receiveOneSeerrFile(ctx, c, s, b)
		row, err := s.AudioItem(ctx, c, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if name == "unknown" {
			if row.State != "uncertain" {
				t.Fatal("unconfirmed NZB accepted")
			}
			continue
		}
		var receipt bookReceipt
		if row.State != "acquiring" || json.Unmarshal([]byte(row.Receipt), &receipt) != nil || receipt.Pending || receipt.Voice != "voice" || (name == "hydranos" && receipt.Hash != hash) || (name != "hydranos" && receipt.Job.ID != "accepted") {
			t.Fatal(name, row.State)
		}
		if name == "sealed" {
			if _, err := os.Stat(worker.bookAckPath(job)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("acknowledgement retained")
			}
		}
	}
}
