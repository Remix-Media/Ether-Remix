package audiobooktts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/egress"
	ttsbundle "github.com/braedonsaunders/ether/workers/audiobook-tts"
)

type ModelFile struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
	URL    string `json:"url"`
}

func Models() map[string][]ModelFile {
	b, _ := ttsbundle.Files.ReadFile("models.json")
	var v map[string][]ModelFile
	_ = json.Unmarshal(b, &v)
	return v
}
func ValidVoice(voice string) bool { _, ok := Models()[voice]; return ok }

// This is the exact bundle installed before local conversion IDs were
// supported. Never infer compatibility from an unrecognized ready marker.
const previousWorkerVersion = "68490153ff13ebd38bd2a6d9bfb8144a097e7aa07ac0c3c2cd1cbd8bf64f88b2"

func bundleVersion() string { return compatibleBundleVersion("") }

// Fingerprint either the embedded bundle or a previous installation. Only
// the conversion-ID scripts may differ. Changes to requirements, models,
// other sources or the set of embedded files require an explicit install.
func compatibleBundleVersion(installed string) string {
	entries, err := ttsbundle.Files.ReadDir(".")
	if err != nil {
		return ""
	}
	h := sha256.New()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := ttsbundle.Files.ReadFile(e.Name())
		if err != nil {
			return ""
		}
		if installed != "" {
			path := filepath.Join(installed, e.Name())
			st, err := os.Lstat(path)
			if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
				return ""
			}
			old, err := os.ReadFile(path)
			if err != nil {
				return ""
			}
			switch e.Name() {
			case "jobs.py", "server.py", "local_runner.py":
				b = old
			default:
				if !bytes.Equal(b, old) {
					return ""
				}
			}
		}
		_, _ = h.Write([]byte(e.Name()))
		_, _ = h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))
}

type LocalStatus struct {
	Version   string `json:"version,omitempty"`
	Supported bool   `json:"supported"`
	Phase     string `json:"phase"`
	Message   string `json:"message,omitempty"`
	Voice     string `json:"voice,omitempty"`
	Running   bool   `json:"running"`
}

// Local owns one private child process. No Docker socket, shell, host port, or remote API.
type Local struct {
	mu               sync.Mutex
	root             string
	status           LocalStatus
	ctx              context.Context
	cancel           context.CancelFunc
	installCancel    context.CancelFunc
	installing       bool
	temporaryWorker  bool
	wg               sync.WaitGroup
	cmd              *exec.Cmd
	done             chan struct{}
	socketDir, token string
	transport        *http.Transport
}

func NewLocal(root string) *Local {
	return newLocal(root, previousWorkerVersion)
}

func newLocal(root, previous string) *Local {
	ctx, cancel := context.WithCancel(context.Background())
	l := &Local{root: filepath.Join(root, "audiobook-tts"), ctx: ctx, cancel: cancel, status: LocalStatus{Supported: runtime.GOOS == "linux", Phase: "not_installed"}}
	if b, err := os.ReadFile(filepath.Join(l.root, "ready.json")); err == nil {
		var s LocalStatus
		if json.Unmarshal(b, &s) == nil && s.Phase == "ready" && s.Version != "" {
			current := s.Version == bundleVersion()
			l.temporaryWorker = !current && s.Version == previous && ValidVoice(s.Voice) &&
				compatibleBundleVersion(filepath.Join(l.root, "app")) == previous
			if current || l.temporaryWorker {
				l.status.Voice = s.Voice
				l.status.Phase = "ready"
			}
		}
	}
	if _, err := os.Stat(filepath.Join(l.root, ".installing")); err == nil {
		l.status.Phase = "error"
		l.status.Message = "installation interrompue ; réessayez"
	}
	return l
}
func (l *Local) Status() LocalStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.status
	s.Running = l.cmd != nil
	return s
}
func (l *Local) phase(p, msg string) {
	l.mu.Lock()
	l.status.Phase = p
	l.status.Message = msg
	l.mu.Unlock()
}
func (l *Local) Install(voice string) error {
	if !ValidVoice(voice) {
		return errors.New("voix locale invalide")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.status.Supported {
		return errors.New("mode local disponible sur Linux ; utilisez le worker externe sur cette plateforme")
	}
	if l.ctx.Err() != nil {
		return errors.New("service arrêté")
	}
	if l.installing {
		return errors.New("installation déjà en cours")
	}
	// Do not interrupt an active conversion to install another voice.
	if l.cmd != nil {
		return errors.New("désactivez le moteur local avant de modifier son installation")
	}
	ctx, cancel := context.WithTimeout(l.ctx, 20*time.Minute)
	l.installCancel = cancel
	l.installing = true
	l.status.Phase = "runtime"
	l.status.Message = ""
	l.status.Voice = voice
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		defer cancel()
		err := l.install(ctx, voice)
		l.mu.Lock()
		defer l.mu.Unlock()
		l.installing = false
		l.installCancel = nil
		if err != nil {
			l.status.Phase = "error"
			l.status.Message = err.Error()
		} else {
			l.temporaryWorker = false
			l.status.Phase = "ready"
			l.status.Message = ""
		}
	}()
	return nil
}

func writeWorkerBundle(dir string) error {
	entries, err := ttsbundle.Files.ReadDir(".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := ttsbundle.Files.ReadFile(e.Name())
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, e.Name()), b, 0600); err != nil {
			return errors.New("écriture du moteur impossible")
		}
	}
	return nil
}

func (l *Local) install(ctx context.Context, voice string) error {
	for _, dir := range []string{l.root, filepath.Join(l.root, "app"), filepath.Join(l.root, "voices"), filepath.Join(l.root, "data")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return errors.New("stockage local non accessible")
		}
	}
	if err := os.WriteFile(filepath.Join(l.root, ".installing"), []byte("pending"), 0600); err != nil {
		return err
	}
	if err := writeWorkerBundle(filepath.Join(l.root, "app")); err != nil {
		return err
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		return errors.New("Python 3 avec venv requis pour cette installation native ; les images Docker Remix le fournissent")
	}
	requirements, _ := ttsbundle.Files.ReadFile("requirements.txt")
	version, err := exec.CommandContext(ctx, python, "-c", "import sys; print(sys.version)").Output()
	if err != nil {
		return errors.New("Python indisponible")
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(append(requirements, version...)))
	marker, _ := os.ReadFile(filepath.Join(l.root, "runtime.version"))
	vpy := filepath.Join(l.root, "runtime", "bin", "python")
	if string(marker) != fingerprint {
		env, err := installerEnv()
		if err != nil {
			return err
		}
		command := exec.CommandContext(ctx, python, "-m", "venv", "--clear", filepath.Join(l.root, "runtime"))
		command.Env = env
		configureProcess(command)
		command.Cancel = func() error { killProcess(command); return nil }
		if err = command.Run(); err != nil {
			return errors.New("création du runtime impossible ; vérifiez Python 3, venv et l'espace disque")
		}
		command = exec.CommandContext(ctx, vpy, "-m", "pip", "install", "--disable-pip-version-check", "--no-cache-dir", "--only-binary=:all:", "--index-url", "https://pypi.org/simple", "-r", filepath.Join(l.root, "app", "requirements.txt"))
		command.Env = env
		configureProcess(command)
		command.Cancel = func() error { killProcess(command); return nil }
		if err = command.Run(); err != nil {
			return errors.New("installation du moteur impossible ; vérifiez la connexion, le proxy et les paquets disponibles pour cette plateforme")
		}
		if err = os.WriteFile(filepath.Join(l.root, "runtime.version"), []byte(fingerprint), 0600); err != nil {
			return err
		}
	}
	l.phase("voice", "")
	client := egress.Client(egress.CapMetadata, 5*time.Minute)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 8 || req.URL.Scheme != "https" {
			return errors.New("redirection refusée")
		}
		return nil
	}
	for _, f := range Models()[voice] {
		if err = downloadModel(ctx, client, filepath.Join(l.root, "voices"), f); err != nil {
			return errors.New("téléchargement de voix interrompu ou empreinte invalide ; vous pouvez réessayer")
		}
	}
	// Verify actual imports before advertising readiness.
	command := exec.CommandContext(ctx, vpy, "-c", "import piper_tts, fastapi, uvicorn, defusedxml")
	command.Env = baseEnv()
	if command.Run() != nil {
		return errors.New("le moteur installé ne peut pas démarrer sur cette plateforme")
	}
	b, _ := json.Marshal(LocalStatus{Phase: "ready", Voice: voice, Version: bundleVersion()})
	if err := os.WriteFile(filepath.Join(l.root, "ready.json"), b, 0600); err != nil {
		return err
	}
	return os.Remove(filepath.Join(l.root, ".installing"))
}
func downloadModel(ctx context.Context, client *http.Client, dir string, f ModelFile) error {
	target := filepath.Join(dir, f.Name)
	if fileMatches(target, f) {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", f.URL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("download failed")
	}
	out, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(resp.Body, f.Bytes+1))
	closeErr := out.Close()
	if err != nil || closeErr != nil || n != f.Bytes || hex.EncodeToString(hash.Sum(nil)) != f.SHA256 {
		return errors.New("integrity check failed")
	}
	return os.Rename(out.Name(), target)
}
func fileMatches(path string, f ModelFile) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, f.Bytes+1))
	return err == nil && n == f.Bytes && hex.EncodeToString(h.Sum(nil)) == f.SHA256
}

// Avoid forwarding unrelated service credentials to pip or the worker.
func baseEnv() []string {
	env := []string{"PYTHONUNBUFFERED=1", "PYTHONDONTWRITEBYTECODE=1", "PIP_CONFIG_FILE=" + os.DevNull}
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "LANG", "SSL_CERT_FILE", "SSL_CERT_DIR", "REQUESTS_CA_BUNDLE"} {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	return env
}
func installerEnv() ([]string, error) {
	env := baseEnv()
	policy := egress.Current()
	var route string
	for i, host := range []string{"https://pypi.org/simple", "https://files.pythonhosted.org/"} {
		p, err := policy.ProxyURL(egress.CapMetadata, host)
		if err != nil {
			return nil, errors.New("proxy du téléchargement indisponible")
		}
		v := ""
		if p != nil {
			v = p.String()
		}
		if i > 0 && v != route {
			return nil, errors.New("les domaines PyPI doivent utiliser le même routage pour installer le moteur")
		}
		route = v
	}
	if route != "" {
		env = append(env, "PIP_PROXY="+route, "HTTPS_PROXY="+route, "HTTP_PROXY="+route)
	}
	return env, nil
}

// Run a compatible upgrade beside the private socket. Leave the old
// app and ready.json intact for rollback, including on startup failure.
func (l *Local) workerDir(socketDir string) (string, error) {
	if l.temporaryWorker {
		return socketDir, writeWorkerBundle(socketDir)
	}
	return filepath.Join(l.root, "app"), nil
}

// Ensure starts only on an explicit worker operation, never from a settings GET.
func (l *Local) Ensure(ctx context.Context) (Settings, *http.Transport, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.status.Supported || l.ctx.Err() != nil || l.status.Phase != "ready" || l.installing {
		return Settings{}, nil, errors.New("installez d'abord Piper local")
	}
	if l.cmd == nil {
		dir, err := os.MkdirTemp("", "remix-tts-")
		if err != nil {
			return Settings{}, nil, err
		}
		secret := make([]byte, 32)
		if _, err = rand.Read(secret); err != nil {
			os.RemoveAll(dir)
			return Settings{}, nil, err
		}
		app, err := l.workerDir(dir)
		if err != nil {
			os.RemoveAll(dir)
			return Settings{}, nil, err
		}
		l.token = hex.EncodeToString(secret)
		l.socketDir = dir
		socket := filepath.Join(dir, "worker.sock")
		cmd := exec.Command(filepath.Join(l.root, "runtime", "bin", "python"), filepath.Join(app, "local_runner.py"), socket)
		env := baseEnv()
		if executable, err := os.Executable(); err == nil {
			env = append(env, "PATH="+filepath.Dir(executable)+string(os.PathListSeparator)+os.Getenv("PATH"))
		}
		cmd.Env = append(env, "TTS_TOKEN="+l.token, "TTS_DATA="+filepath.Join(l.root, "data"), "TTS_VOICES="+filepath.Join(l.root, "voices"), "TTS_REMOTE_ENABLED=false", "TTS_KOKORO=false", "TTS_MAX_STORAGE_MB=4096", "TTS_CACHE_DAYS=30", "OMP_NUM_THREADS=2", "OPENBLAS_NUM_THREADS=2", "MKL_NUM_THREADS=2")
		configureProcess(cmd)
		if err = cmd.Start(); err != nil {
			os.RemoveAll(dir)
			return Settings{}, nil, errors.New("démarrage de Piper impossible ; réinstallez le moteur")
		}
		l.cmd = cmd
		l.done = make(chan struct{})
		done := l.done
		l.transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}}
		go func() {
			_ = cmd.Wait()
			l.mu.Lock()
			if l.cmd == cmd {
				l.cmd = nil
				l.transport.CloseIdleConnections()
				os.RemoveAll(dir)
			}
			close(done)
			l.mu.Unlock()
		}()
	}
	transport := l.transport
	c := Settings{Enabled: true, Mode: "local", URL: "http://local-worker", Token: l.token}
	client := &http.Client{Transport: transport, Timeout: time.Second}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequestWithContext(ctx, "GET", c.URL+"/health", nil)
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return c, transport, nil
			}
		}
		select {
		case <-ctx.Done():
			return Settings{}, nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return Settings{}, nil, errors.New("Piper local ne répond pas ; désactivez-le puis réessayez")
}
func (l *Local) Stop() {
	l.mu.Lock()
	if l.installCancel != nil {
		l.installCancel()
	}
	cmd, done := l.cmd, l.done
	l.mu.Unlock()
	if cmd != nil {
		stopProcess(cmd)
		select {
		case <-done:
		case <-time.After(12 * time.Second):
			killProcess(cmd)
			<-done
		}
	}
	l.wg.Wait()
}
func (l *Local) Close() { l.cancel(); l.Stop() }
