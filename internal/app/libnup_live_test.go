//go:build libnup_live

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/store"
)

// Read-only media validation of jobs already explicitly approved and uploaded.
// This harness never submits or deletes content on the remote account.
func TestLibnupLivePlayback(t *testing.T) {
	accessPath, dir, report := os.Getenv("LIBNUP_TEST_ACCESS"), os.Getenv("LIBNUP_TEST_DATA"), os.Getenv("LIBNUP_TEST_REPORT")
	if accessPath == "" || dir == "" || report == "" {
		t.Skip("explicit private live-test paths required")
	}
	var access struct{ Key, Proxy, Manifest string }
	raw, err := os.ReadFile(accessPath)
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(raw, &access) != nil {
		t.Fatal("invalid private input")
	}
	if access.Manifest == "" || access.Proxy != os.Getenv("LIBNUP_REQUIRED_PROXY") {
		t.Fatal("manifest and mandatory proxy required")
	}
	// The ordinary app tests deny every non-loopback dial. This explicit
	// live harness additionally permits only the operator-approved proxy;
	// Libnup's API and storage servers cannot be dialled directly.
	proxyURL, err := url.Parse(access.Proxy)
	if err != nil {
		t.Fatal("invalid proxy")
	}
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	previousDial := transport.DialContext
	dialer := &net.Dialer{Timeout: 20 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address == proxyURL.Host {
			return dialer.DialContext(ctx, network, address)
		}
		host, _, _ := net.SplitHostPort(address)
		ip := net.ParseIP(host)
		if ip != nil && ip.IsLoopback() {
			return previousDial(ctx, network, address)
		}
		return nil, fmt.Errorf("live test only permits loopback and its explicit proxy")
	}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original; transport.CloseIdleConnections() }()
	cfgStore, err := config.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = cfgStore.Update(func(c *config.Config) error {
		c.Indexers = []config.Indexer{{ID: "libnup-personal-validation", Name: "Libnup personal validation", Kind: config.IndexerKindStremio, URL: access.Manifest, Enabled: true, RequestProxy: config.SourceProxy{Enabled: true, URL: access.Proxy}, StreamProxy: config.SourceProxy{Enabled: true, URL: access.Proxy}}}
		for i := range c.Debrid.Providers {
			p := &c.Debrid.Providers[i]
			p.Libnup.StremioSourceID = "libnup-personal-validation"
			p.Libnup.TorrentRetention = "keep"
			p.Libnup.UsenetRetention = "keep"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	db, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := *cfgStore.Get()
	egress.UseSources(cfg)
	svc := debrid.NewService(cfg.Debrid, debrid.Options{DB: db, Logger: log})
	a := &App{cfg: cfgStore, debrid: svc}
	svc.SetLibnupStremio(a.libnupStremio)
	engine := debrid.NewEngine(svc, debrid.EngineOptions{Logger: log})
	defer engine.Close()
	var results []map[string]any
	raw, err = os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(raw, &results) != nil {
		t.Fatal("invalid report")
	}
	save := func() { raw, _ := json.MarshalIndent(results, "", "  "); _ = os.WriteFile(report, raw, 0600) }
	jobs, err := svc.LibnupDownloads(ctx, "ln")
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range results {
		if row["status"] != "completed" {
			continue
		}
		name, _ := row["release"].(string)
		var payload debrid.Payload
		found := false
		for _, job := range jobs {
			if job.Release == name {
				var text string
				if db.QueryRowContext(ctx, `SELECT payload FROM debrid_payloads WHERE release_key=?`, job.Key).Scan(&text) == nil {
					payload, err = debrid.DecodePayload([]byte(text))
					found = err == nil
				}
				break
			}
		}
		if !found {
			row["decodedVideo"] = false
			continue
		}
		for _, mode := range []string{"native", "stremio", "hybrid"} {
			settings := cfg.Debrid
			settings.Providers = append([]config.DebridProvider(nil), cfg.Debrid.Providers...)
			for k := range settings.Providers {
				settings.Providers[k].Libnup.Playback = mode
			}
			svc.UpdateConfig(settings)
			current, err := svc.Refresh(ctx, payload, true)
			if err != nil {
				t.Logf("%s link resolution failed", mode)
				row[mode+"Validation"] = "link_failed"
				save()
				continue
			}
			renewed, err := svc.Refresh(ctx, current, true)
			if err != nil {
				row[mode+"Validation"] = "renewal_failed"
				save()
				continue
			}
			current = renewed
			source, err := engine.Open(ctx, payload.ReleaseID+"-"+mode, current.Encode())
			if err != nil {
				row[mode+"Validation"] = "open_failed"
				save()
				continue
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.ServeContent(w, r, source.Name(), time.Time{}, io.NewSectionReader(source, 0, source.Size()))
			}))
			decodeCtx, stop := context.WithTimeout(ctx, 60*time.Second)
			args := []string{"-v", "error", "-nostdin", "-i", server.URL, "-frames:v", "3", "-an", "-f", "null", "-"}
			if mode == "native" {
				image := filepath.Join(filepath.Dir(report), "libnup-video-"+string(rune('1'+i))+".png")
				args = []string{"-v", "error", "-nostdin", "-i", server.URL, "-frames:v", "1", "-an", "-y", image}
			}
			cmd := exec.CommandContext(decodeCtx, "ffmpeg", args...)
			cmd.Stdout = io.Discard
			cmd.Stderr = io.Discard
			err = cmd.Run()
			stop()
			server.Close()
			_ = source.Close()
			if err != nil {
				row[mode+"Validation"] = "decode_failed"
			} else {
				row[mode+"Validation"] = "decoded"
				if mode == "native" {
					row["decodedVideo"] = true
				}
				if mode == "hybrid" {
					row["hybridMode"] = current.PlaybackMode
				}
			}
			save()
			t.Logf("%s: %s %v", name, mode, row[mode+"Validation"])
		}
	}
	for _, row := range results {
		if row["status"] == "completed" && row["nativeValidation"] != "decoded" {
			t.Error("native decoding did not pass")
		}
	}
}
