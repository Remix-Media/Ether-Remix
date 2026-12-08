//go:build libnup_live

package debrid

// Explicit, opt-in acceptance harness. Keys and source payloads live only in
// caller-supplied private paths. No delete request is ever enabled here.
import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestLibnupLiveAcceptance(t *testing.T) {
	accessPath := os.Getenv("LIBNUP_TEST_ACCESS")
	sourcePath := os.Getenv("LIBNUP_TEST_PROWLARR")
	dir := os.Getenv("LIBNUP_TEST_DATA")
	report := os.Getenv("LIBNUP_TEST_REPORT")
	if accessPath == "" || sourcePath == "" || dir == "" || report == "" {
		t.Skip("explicit private access, Prowlarr, data and report paths required")
	}
	var access struct{ Key, Proxy string }
	var prowlarr struct{ Key, URL string }
	read := func(p string, v any) {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		if json.Unmarshal(b, v) != nil {
			t.Fatal("invalid private input")
		}
	}
	read(accessPath, &access)
	read(sourcePath, &prowlarr)
	if required := os.Getenv("LIBNUP_REQUIRED_PROXY"); required == "" || access.Proxy != required {
		t.Fatal("the explicitly required proxy is missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	cfgStore, err := config.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := libnupConfig()
	cfg.APIKey = access.Key
	cfg.Proxy = config.SourceProxy{Enabled: true, URL: access.Proxy}
	cfg.Libnup = config.LibnupOptions{Torrent: true, Usenet: true, Playback: "native", UsenetRetention: "keep", TorrentRetention: "keep"}
	if err = cfgStore.Update(func(c *config.Config) error {
		c.Server.Port = 15197
		c.Server.BindAddress = "127.0.0.1"
		c.Server.FriendlyName = "Libnup validation temporaire"
		c.Updates.AutoUpdate = false
		c.Plex.UseUPnP = false
		c.Debrid = config.Debrid{Providers: []config.DebridProvider{cfg}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewService(config.Debrid{Providers: []config.DebridProvider{cfg}}, Options{DB: db, Logger: log})
	egress.UseSources(*cfgStore.Get())
	engine := NewEngine(svc, EngineOptions{Logger: log})
	defer engine.Close()
	stop := svc.StartLibnup(ctx)
	defer stop()
	type result struct {
		Type      string `json:"type"`
		Source    string `json:"source"`
		Release   string `json:"release"`
		Submitted bool   `json:"submitted"`
		Status    string `json:"status"`
		File      string `json:"file"`
		Playback  bool   `json:"playback"`
		Mode      string `json:"mode"`
		Error     string `json:"error,omitempty"`
	}
	var results []result
	save := func() { raw, _ := json.MarshalIndent(results, "", "  "); _ = os.WriteFile(report, raw, 0600) }
	used := map[string]bool{}
	for _, protocol := range []string{"torrent", "nzb"} {
		if only := os.Getenv("LIBNUP_TEST_PROTOCOL"); only != "" && only != protocol {
			continue
		}
		for n := 0; n < 2; n++ {
			row := result{Type: protocol, Mode: "API native"}
			indexerID := 12
			row.Source = "YggReborn via Prowlarr"
			if override := os.Getenv("LIBNUP_TEST_TORRENT_INDEXER"); override != "" {
				indexerID, err = strconv.Atoi(override)
				if err != nil || indexerID <= 0 {
					t.Fatal("invalid torrent indexer id")
				}
				row.Source = os.Getenv("LIBNUP_TEST_TORRENT_SOURCE") + " via Prowlarr"
			}
			if protocol == "nzb" {
				indexerID = 31
				row.Source = "Indx via Prowlarr"
			}
			ix := config.Indexer{ID: fmt.Sprintf("validation-%d", indexerID), Name: row.Source, URL: fmt.Sprintf("%s/%d", prowlarr.URL, indexerID), APIKey: prowlarr.Key, Enabled: true, Protocol: core.ProtocolTorrent, UnlimitedDailyLimit: true}
			if protocol == "nzb" {
				ix.Protocol = core.ProtocolUsenet
			}
			manager := newznab.NewManager(db, []config.Indexer{ix}, newznab.Options{Logger: log, ProwlarrURL: prowlarr.URL})
			indexer := NewIndexer(manager, svc)
			var chosen core.Release
			var searchErr error
			queries := []string{"Sintel", "Big Buck Bunny", "Tears of Steel", "Matrix"}
			if query := os.Getenv("LIBNUP_TEST_QUERY"); query != "" {
				queries = []string{query}
			}
			for _, query := range queries {
				releases, e := manager.Search(ctx, core.SearchRequest{Type: core.TypeMovie, Title: query, Fresh: true})
				if e != nil {
					searchErr = e
					continue
				}
				sort.SliceStable(releases, func(i, j int) bool { return releases[i].Size < releases[j].Size })
				for _, r := range releases {
					if !used[r.ID] && r.Size > 100<<20 && r.Size < 4<<30 && !r.Info.FullSeason {
						chosen = r
						break
					}
				}
				if chosen.ID != "" {
					break
				}
			}
			if chosen.ID == "" {
				row.Status = "blocked"
				row.Error = "No suitable release from the required source"
				if searchErr != nil {
					row.Error = "Indexer search unavailable"
				}
				results = append(results, row)
				save()
				manager.Close()
				continue
			}
			used[chosen.ID] = true
			if os.Getenv("LIBNUP_TEST_SEARCH_ONLY") == "1" {
				row.Release = chosen.Name
				row.Status = "selected_not_submitted"
				results = append(results, row)
				save()
				manager.Close()
				continue
			}
			row.Release = chosen.Name
			var approved []string
			if approval := os.Getenv("LIBNUP_TEST_APPROVED_RELEASES"); approval != "" {
				read(approval, &approved)
			}
			allowed := false
			for _, name := range approved {
				if name == chosen.Name {
					allowed = true
				}
			}
			if !allowed {
				row.Status = "approval_required"
				results = append(results, row)
				save()
				manager.Close()
				continue
			}
			t.Logf("%s %d: selected %s (%d bytes)", protocol, n+1, chosen.Name, chosen.Size)
			var raw []byte
			deadline := time.Now().Add(10 * time.Minute)
			for time.Now().Before(deadline) && ctx.Err() == nil {
				raw, err = indexer.FetchNZB(ctx, chosen)
				if err == nil {
					row.Submitted = true
					row.Status = "completed"
					break
				}
				jobs, _ := svc.LibnupDownloads(ctx, cfg.ID)
				for _, job := range jobs {
					if job.Release == chosen.Name {
						row.Submitted = job.Job.ID != ""
						row.Status = job.Job.Status
						if job.Job.Error != nil {
							row.Error = job.Job.Error.Code
						}
					}
				}
				t.Logf("%s %d: %s", protocol, n+1, row.Status)
				save()
				if row.Status == "failed" || strings.Contains(err.Error(), "uncertain") {
					break
				}
				select {
				case <-ctx.Done():
				case <-time.After(10 * time.Second):
				}
			}
			if len(raw) > 0 && err == nil {
				p, e := DecodePayload(raw)
				if e == nil {
					row.File = p.Path
					source, e := engine.Open(ctx, chosen.ID, raw)
					if e == nil {
						// Real Range reads through Ether's streaming engine at the beginning,
						// middle and end exercise seek and the original-byte representation.
						row.Playback = true
						for _, offset := range []int64{0, source.Size() / 2, max(0, source.Size()-(64<<10))} {
							buf := make([]byte, 64<<10)
							count, e := source.ReadAt(buf, offset)
							if e != nil || count != len(buf) {
								row.Playback = false
								row.Error = "Range/seek read failed"
								break
							}
						}
						_ = source.Close()
					} else {
						row.Error = "Streaming engine open failed"
					}
				}
			}
			if row.Status == "" {
				row.Status = "blocked"
				row.Error = "Submission did not return a job"
			}
			results = append(results, row)
			save()
			manager.Close()
		}
	}
	// The caller must stop the temporary process, then remove this entire dir.
	_ = os.WriteFile(filepath.Join(dir, "VALIDATION-TEMPORARY"), []byte("Disposable Libnup acceptance instance; no production data."), 0600)
	for _, r := range results {
		t.Logf("RESULT %s %s submitted=%v status=%s file=%s range/seek=%v", r.Type, r.Release, r.Submitted, r.Status, r.File, r.Playback)
	}
}
