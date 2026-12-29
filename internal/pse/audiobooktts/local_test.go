package audiobooktts

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestLocalSettingsDoNotRetainExternalCredentials(t *testing.T) {
	cfg, _ := config.Open(t.TempDir())
	s := &Service{DB: store.OpenTest(t), Sealer: cfg}
	if err := s.Save(t.Context(), Settings{Enabled: true, URL: "http://external:8080", Token: strings.Repeat("secret", 8)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(t.Context(), Settings{Enabled: true, Mode: "local", Voice: "../../bad"}); err == nil {
		t.Fatal("arbitrary voice accepted")
	}
	if err := s.Save(t.Context(), Settings{Enabled: true, Mode: "local", Voice: "fr_FR-siwis-medium"}); err != nil {
		t.Fatal(err)
	}
	c, err := s.Connection(t.Context())
	if err != nil || c.Token != "" || c.URL != "" || c.Mode != "local" {
		t.Fatal("external credentials retained")
	}
	if err = s.Save(t.Context(), Settings{Enabled: true, Mode: "external", URL: "http://external:8080"}); err == nil {
		t.Fatal("external token resurrected")
	}
}
func TestVoiceDownloadIntegrityRetryAndCache(t *testing.T) {
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count++; _, _ = w.Write([]byte("model")) }))
	defer srv.Close()
	dir := t.TempDir()
	f := ModelFile{Name: "voice.onnx", Bytes: 5, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("model"))), URL: srv.URL}
	bad := f
	bad.SHA256 = strings.Repeat("0", 64)
	if downloadModel(t.Context(), srv.Client(), dir, bad) == nil {
		t.Fatal("bad hash accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, f.Name)); !os.IsNotExist(err) {
		t.Fatal("partial model exposed")
	}
	for i := 0; i < 2; i++ {
		if err := downloadModel(t.Context(), srv.Client(), dir, f); err != nil {
			t.Fatal(err)
		}
	}
	if count != 2 {
		t.Fatalf("cache not reused: %d", count)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f.Name = "cancelled.onnx"
	if downloadModel(ctx, srv.Client(), dir, f) == nil {
		t.Fatal("cancellation ignored")
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatal("temporary files retained")
	}
}
func TestLocalProcessPrivateSocketAndStop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux local runtime")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	l := NewLocal(t.TempDir())
	t.Cleanup(l.Close)
	if l.Status().Running {
		t.Fatal("eager process")
	}
	if _, _, err = l.Ensure(t.Context()); err == nil {
		t.Fatal("uninstalled runtime started")
	}
	for _, dir := range []string{"runtime/bin", "app"} {
		if err = os.MkdirAll(filepath.Join(l.root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.Symlink(python, filepath.Join(l.root, "runtime/bin/python")); err != nil {
		t.Fatal(err)
	}
	source := `import http.server, socketserver, os, sys
class Handler(http.server.BaseHTTPRequestHandler):
 def do_GET(self):
  self.send_response(200 if self.headers.get('Authorization') == 'Bearer '+os.environ['TTS_TOKEN'] else 401);self.end_headers()
 def log_message(self,*args):pass
class Server(socketserver.UnixStreamServer):pass
Server(sys.argv[1],Handler).serve_forever()
`
	_ = os.WriteFile(filepath.Join(l.root, "app/local_runner.py"), []byte(source), 0600)
	l.status.Phase = "ready"
	c, tr, err := l.Ensure(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Token) != 64 || !l.Status().Running {
		t.Fatal("child not ready")
	}
	res, err := (&http.Client{Transport: tr}).Get(c.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal("worker auth absent")
	}
	dir := l.socketDir
	l.Stop()
	if l.Status().Running {
		t.Fatal("child survived disable")
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("socket retained")
	}
}

func TestLocalInterruptedInstallIsNotReportedReady(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "audiobook-tts")
	_ = os.MkdirAll(dir, 0700)
	_ = os.WriteFile(filepath.Join(dir, "ready.json"), []byte(`{"phase":"ready","version":"`+bundleVersion()+`"}`), 0600)
	l := NewLocal(root)
	if l.Status().Phase != "ready" {
		t.Fatal("valid install lost")
	}
	l.Close()
	_ = os.WriteFile(filepath.Join(dir, ".installing"), []byte("pending"), 0600)
	l = NewLocal(root)
	defer l.Close()
	if l.Status().Phase != "error" {
		t.Fatal("interrupted install considered ready")
	}
}

func TestPreviousWorkerPreservesInstallation(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "audiobook-tts")
	app := filepath.Join(dir, "app")
	if err := os.MkdirAll(app, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeWorkerBundle(app); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Only read the old scripts as data. Recreate the fixture from workers/audiobook-tts
	// with git archive --format=zip 57a1ea52b:workers/audiobook-tts jobs.py local_runner.py server.py.
	legacy, err := zip.OpenReader("testdata/worker-57a1ea52b.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	for _, name := range []string{"jobs.py", "server.py", "local_runner.py"} {
		data, err := fs.ReadFile(legacy, name)
		if err != nil {
			t.Fatal(err)
		}
		write("app/"+name, string(data))
	}
	previous := compatibleBundleVersion(app)
	if previous != previousWorkerVersion || previous == bundleVersion() {
		t.Fatalf("unexpected legacy worker fingerprint %q", previous)
	}
	const voice = "fr_FR-siwis-medium"
	marker := fmt.Sprintf(`{"phase":"ready","version":%q,"voice":%q}`, previous, voice)
	write("ready.json", strings.Replace(marker, previous, strings.Repeat("0", 64), 1))
	unknown := NewLocal(root)
	t.Cleanup(unknown.Close)
	if unknown.Status().Phase == "ready" {
		t.Fatal("unrecognized worker accepted")
	}
	write("ready.json", marker)
	for range 2 {
		l := NewLocal(root)
		t.Cleanup(l.Close)
		if st := l.Status(); st.Phase != "ready" || st.Voice != voice || st.Running {
			t.Fatal(st)
		}
		socket := t.TempDir()
		path, err := l.workerDir(socket)
		if err != nil || path != socket || compatibleBundleVersion(path) != bundleVersion() {
			t.Fatal("worker does not use a private copy of the current bundle", err)
		}
		if got, err := os.ReadFile(filepath.Join(dir, "ready.json")); err != nil || string(got) != marker || compatibleBundleVersion(app) != previous {
			t.Fatal("original scripts or marker changed")
		}
	}
	write("app/jobs.py", "# local edit")
	edited := NewLocal(root)
	t.Cleanup(edited.Close)
	if edited.Status().Phase == "ready" {
		t.Fatal("locally edited worker accepted")
	}
	if got, err := os.ReadFile(filepath.Join(app, "jobs.py")); err != nil || string(got) != "# local edit" {
		t.Fatal("overwrote a local edit")
	}
	write("app/requirements.txt", "different dependencies")
	if compatibleBundleVersion(app) != "" {
		t.Fatal("incompatible runtime accepted")
	}
}
