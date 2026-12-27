package app

import (
	"context"
	"errors"
	"os"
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
	for _, title := range []string{"Rejected", "Accepted"} {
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
