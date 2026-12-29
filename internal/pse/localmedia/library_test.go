package localmedia

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestScanRootMissingTarget(t *testing.T) {
	l := &Library{DB: store.OpenTest(t)}
	ctx := t.Context()
	if err := l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l.ScanRoot(ctx, "missing"); !errors.Is(err, errRootMissing) || l.Status().Errors != 1 || l.Status().Running {
		t.Fatal("missing root", err, l.Status())
	}
	for _, id := range []string{"missing", ""} {
		if err := l.ScanImportedBook(ctx, File{RootID: id}); !errors.Is(err, errRootMissing) {
			t.Fatalf("missing import destination %q: %v", id, err)
		}
	}
}

func TestScanRootRemovedDuringImport(t *testing.T) {
	l := &Library{DB: store.OpenTest(t)}
	ctx := core.WithCatalogViewer(t.Context(), &core.User{ID: 1})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "book.m4b"), []byte("book"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := l.Add(ctx, Root{Name: "Books", Kind: "audiobook", Path: dir}); err != nil {
		t.Fatal(err)
	}
	roots, err := l.Roots(ctx)
	if err != nil || len(roots) != 1 {
		t.Fatal("roots", roots, err)
	}
	id := roots[0].ID
	l.Probe = func(context.Context, *os.File, string) (File, error) {
		if err := l.Remove(ctx, id); err != nil {
			t.Fatal(err)
		}
		return File{Duration: 60}, nil
	}
	if err := l.ScanImportedBook(ctx, File{RootID: id, Path: "book.m4b"}); !errors.Is(err, errRootMissing) {
		t.Fatal("removed root", err)
	}
}

func TestScanReopenRangeConfinementAndUnavailableRoot(t *testing.T) {
	db := store.OpenTest(t)
	dir := t.TempDir()
	outside := t.TempDir()
	path := filepath.Join(dir, "holiday.mp4")
	if err := os.WriteFile(path, []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.mp4"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.mp4"), filepath.Join(dir, "escape.mp4")); err != nil {
		t.Fatal(err)
	}
	probes := 0
	l := &Library{DB: db, Probe: func(context.Context, *os.File, string) (File, error) { probes++; return File{Duration: 60}, nil }}
	ctx := core.WithCatalogViewer(t.Context(), &core.User{ID: 1})
	if err := l.Add(ctx, Root{Name: "Famille", Path: dir, Kind: "video"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := l.Scan(ctx); err != nil {
			t.Fatal(err)
		}
	}
	files, err := l.Files(ctx, "video")
	if err != nil || len(files) != 1 || probes != 1 {
		t.Fatalf("files=%+v probes=%d err=%v", files, probes, err)
	}
	f := files[0]
	if f.Name != "holiday" || !IsKey(core.LocalKey(f.ID)) {
		t.Fatal(f)
	}
	src, _, err := l.Open(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 3)
	if _, err = src.ReadAt(b, 4); err != nil || string(b) != "456" {
		t.Fatal(string(b), err)
	}
	src.Close()
	// Replacing the indexed file with an outside-root symlink cannot expose bytes.
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(filepath.Join(outside, "secret.mp4"), path); err != nil {
		t.Fatal(err)
	}
	if f, _, err := l.Open(ctx, files[0].ID); err == nil {
		f.Close()
		t.Fatal("escaped root")
	}
	// A failed walk retains the previous index rather than deleting a mount's data.
	moved := dir + "-offline"
	if err = os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(moved, dir)
	if err = l.Scan(ctx); err == nil {
		t.Fatal("offline scan accepted")
	}
	files, err = l.Files(ctx, "video")
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	roots, _ := l.Roots(ctx)
	if err = l.Remove(ctx, roots[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = l.Open(ctx, files[0].ID); !errors.Is(err, core.ErrNotAvailable) {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(moved, "holiday.mp4")); err != nil {
		t.Fatal("source removal touched files", err)
	}
}
func TestCorruptMediaNotImported(t *testing.T) {
	db := store.OpenTest(t)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "bad.mp4"), []byte("broken"), 0600)
	l := &Library{DB: db, Probe: func(context.Context, *os.File, string) (File, error) { return File{}, errors.New("bad") }}
	if err := l.Add(core.WithCatalogViewer(t.Context(), &core.User{ID: 1}), Root{Name: "Local", Path: dir, Kind: "video"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Scan(core.WithCatalogViewer(t.Context(), &core.User{ID: 1})); err != nil {
		t.Fatal(err)
	}
	files, _ := l.Files(core.WithCatalogViewer(t.Context(), &core.User{ID: 1}), "video")
	if len(files) != 0 || l.Status().Errors != 1 {
		t.Fatal(files, l.Status())
	}
}

func TestRealProbeReadsConfinedAudioDescriptor(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Docker Linux descriptor probe")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+16000))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16000))
	b.Write(make([]byte, 16000))
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Silence.wav"), b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	l := &Library{DB: store.OpenTest(t)}
	if err := l.Add(core.WithCatalogViewer(t.Context(), &core.User{ID: 1}), Root{Name: "Audio", Path: dir, Kind: "audio"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Scan(core.WithCatalogViewer(t.Context(), &core.User{ID: 1})); err != nil {
		t.Fatal(err)
	}
	ff, err := l.Files(core.WithCatalogViewer(t.Context(), &core.User{ID: 1}), "audio")
	if err != nil || len(ff) != 1 {
		t.Fatal(ff, err, l.Status())
	}
	f := ff[0]
	if f.Duration != 1 || f.SampleRate != 8000 || f.Channels != 1 || f.Codec != "pcm_s16le" || f.MIME != "audio/wav" {
		t.Fatalf("probe: %+v", f)
	}
}

func TestPrivateLocalFileRejectsOtherViewers(t *testing.T) {
	db := store.OpenTest(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "private.mp4"), []byte("private"), 0600)
	l := &Library{DB: db, Probe: func(context.Context, *os.File, string) (File, error) { return File{}, nil }}
	owner := core.WithCatalogViewer(t.Context(), &core.User{ID: 1})
	if err := l.Add(owner, Root{Name: "Private", Path: dir, Kind: "video"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}
	ff, _ := l.Files(t.Context(), "video")
	key := core.LocalKey(ff[0].ID)
	for _, viewer := range []int64{0, 2} {
		ctx := core.WithCatalogViewer(t.Context(), &core.User{ID: viewer})
		if Known(ctx, db, key) {
			t.Fatal("private video visible")
		}
		if f, _, err := l.Open(ctx, ff[0].ID); err == nil {
			f.Close()
			t.Fatal("private bytes exposed")
		}
	}
	if !Known(owner, db, key) {
		t.Fatal("owner denied")
	}
}

func TestAudiobookImportFillsOnlyMissingTags(t *testing.T) {
	ctx := core.WithCatalogViewer(t.Context(), &core.User{ID: 1})
	dir := t.TempDir()
	path := "SeerrNG-1 - Title.m4b"
	if err := os.WriteFile(filepath.Join(dir, path), []byte("book"), 0600); err != nil {
		t.Fatal(err)
	}
	tags := File{Duration: 12, BookTagVersion: 1}
	l := &Library{DB: store.OpenTest(t), Probe: func(context.Context, *os.File, string) (File, error) { return tags, nil }}
	if err := l.Add(ctx, Root{Name: "Books", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	// A regular background scan can win the race with request publication.
	if err := l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	read := func() File {
		t.Helper()
		files, err := l.Files(ctx, "audiobook")
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		return files[0]
	}
	hint := read()
	hint.Name, hint.Author = "Title: volume 1", "Author"
	hint.Size++
	if err := l.ScanImportedBook(ctx, hint); err != nil || read().Name == hint.Name {
		t.Fatal("applied metadata to another revision", err)
	}
	hint.Size--
	if err := l.ScanImportedBook(ctx, hint); err != nil || read().Name != hint.Name || read().Author != hint.Author {
		t.Fatal("cached filename masked the requested title", err)
	}
	tags.Name, tags.Author = "Embedded title", "Embedded author"
	if err := l.ScanImportedBook(ctx, hint); err != nil || read().Name != tags.Name || read().Author != tags.Author {
		t.Fatal("request took priority over embedded tags", err)
	}
}

func TestAudiobookImportProbeFailureKeepsCachedBookForRetry(t *testing.T) {
	ctx := core.WithCatalogViewer(t.Context(), &core.User{ID: 1})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "book.m4b"), []byte("book"), 0600); err != nil {
		t.Fatal(err)
	}
	var probeErr error
	published := 0
	l := &Library{
		DB: store.OpenTest(t),
		Probe: func(context.Context, *os.File, string) (File, error) {
			return File{Duration: 12, BookTagVersion: 1}, probeErr
		},
		Publish: func(context.Context, Root, []File) error {
			published++
			return nil
		},
	}
	if err := l.Add(ctx, Root{Name: "Books", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	read := func() File {
		t.Helper()
		files, err := l.Files(ctx, "audiobook")
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		return files[0]
	}
	if err := l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	hint := read()
	hint.Name, hint.Author = "Requested title", "Author"
	probeErr = errors.New("temporary probe failure")
	if err := l.ScanImportedBook(ctx, hint); !errors.Is(err, probeErr) {
		t.Fatalf("expected the import probe error, got %v", err)
	}
	if f := read(); f.Name != "book" || f.Author != "" || published != 1 || l.Status().Errors != 1 {
		t.Fatalf("failed import changed the catalogue or counted errors twice: %+v published=%d status=%+v", f, published, l.Status())
	}
	// A regular scan still uses the cached entry. The import must probe again.
	if err := l.Scan(ctx); err != nil || l.Status().Errors != 0 || published != 2 {
		t.Fatalf("regular scan: %v published=%d status=%+v", err, published, l.Status())
	}
	probeErr = nil
	if err := l.ScanImportedBook(ctx, hint); err != nil {
		t.Fatal(err)
	}
	if f := read(); f.Name != hint.Name || f.Author != hint.Author || published != 3 {
		t.Fatalf("retry did not publish the requested metadata: %+v published=%d", f, published)
	}
}

func TestAudiobookLocalPathCanBeDisabledWithoutRemovingFiles(t *testing.T) {
	db := store.OpenTest(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "book.mp3"), []byte("audio"), 0600); err != nil {
		t.Fatal(err)
	}
	l := &Library{DB: db, Probe: func(context.Context, *os.File, string) (File, error) { return File{Duration: 60}, nil }}
	ctx := core.WithCatalogViewer(t.Context(), &core.User{ID: 1})
	if err := l.Add(ctx, Root{Name: "Audio", Path: dir, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	files, err := l.Files(ctx, "audiobook")
	if err != nil || len(files) != 1 {
		t.Fatalf("files %v %v", files, err)
	}
	restore := pseenv.Replace(map[string]string{"PSE_AUDIOBOOK_LOCAL": "off"})
	defer restore()
	if f, _, err := l.Open(ctx, files[0].ID); err == nil {
		f.Close()
		t.Fatal("disabled audiobook opened")
	}
	if _, err := os.Stat(filepath.Join(dir, "book.mp3")); err != nil {
		t.Fatal(err)
	}
	restore()
	f, _, err := l.Open(ctx, files[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}
