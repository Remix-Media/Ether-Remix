package livetv

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/transcode"
)

// A provider starts to end every connection two seconds after it opened, each
// one bringing several seconds of media from another moment. The channel moves
// to its next input, still copied, and only when it has one that is ready.
func TestDroppingInputGivesWayToABackup(t *testing.T) {
	if testing.Short() {
		t.Skip("real ffmpeg")
	}
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip(err)
	}
	fp, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip(err)
	}
	const length = 60 // seconds of media in each file
	dir := t.TempDir()
	media := map[string][]byte{}
	for name, rate := range map[string]string{"/best.ts": "50", "/backup.ts": "25"} {
		file := filepath.Join(dir, name)
		if out, err := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate="+rate, "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
			"-t", "60", "-c:v", "libx264", "-threads", "1", "-preset", "ultrafast", "-b:v", "600k", "-maxrate", "600k", "-bufsize", "600k", "-g", rate, "-sc_threshold", "0", "-pix_fmt", "yuv420p",
			"-c:a", "aac", "-ac", "2", "-muxrate", "900k", "-f", "mpegts", file).CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v %s", err, out)
		}
		if media[name], err = os.ReadFile(file); err != nil {
			t.Fatal(err)
		}
	}

	for _, tt := range []struct {
		name   string
		limit  int
		alone  bool
		silent bool
		want   string
	}{
		{name: "backup ready", want: "backup"},
		{name: "silent backup", silent: true, want: "best"},
		{name: "limit off", limit: -1, want: "best"},
		{name: "no backup", alone: true, want: "best"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			storm := make(chan struct{})
			var drops atomic.Int64
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.silent && r.URL.Path == "/backup.ts" {
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
					<-r.Context().Done()
					return
				}
				data := media[r.URL.Path]
				second := len(data) / length / 188 * 188
				send := func(from, to int) { w.Write(data[from*second : to*second]); w.(http.Flusher).Flush() }
				w.Header().Set("Content-Type", "video/mp2t")
				var broken <-chan struct{}
				if r.URL.Path == "/best.ts" {
					broken = storm
					select {
					case <-storm:
						n := int(drops.Add(1))
						from := n * 17 % (length - 8)
						send(from, from+6)
						select {
						case <-time.After(2 * time.Second):
						case <-r.Context().Done():
						}
						return
					default:
					}
				}
				send(0, 6)
				for at := 6; at < length; at++ {
					select {
					case <-time.After(time.Second):
						send(at, at+1)
					case <-broken:
						return
					case <-r.Context().Done():
						return
					}
				}
			}))
			t.Cleanup(up.Close)
			var mu sync.Mutex
			var logs strings.Builder
			tm, err := transcode.New(config.Transcode{FFmpegPath: ff, FFprobePath: fp, TempDir: filepath.Join(t.TempDir(), "hls")}, slog.New(slog.DiscardHandler), transcode.WithoutHWDetection())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { tm.Close() })
			s := testService(t, Options{HTTPClient: up.Client(), Transcoder: tm, InputDropLimit: func() int { return tt.limit },
				Logger: slog.New(slog.NewTextHandler(&syncWriter{mu: &mu, w: &logs}, nil))})
			inputs := []StreamSource{{ID: "best", URL: up.URL + "/best.ts", Enabled: true}}
			if !tt.alone {
				inputs = append(inputs, StreamSource{ID: "backup", URL: up.URL + "/backup.ts", Enabled: true, Priority: 1})
			}
			c, err := s.SaveChannel(t.Context(), Channel{ID: "news", Name: "News", Number: "1", Kind: "iptv", Enabled: true, PlaybackMode: PlaybackCopyFirst, StreamSources: inputs})
			if err != nil {
				t.Fatal(err)
			}
			u := &core.User{ID: 1}
			info, err := s.Tune(t.Context(), u, c.ID, core.ClientCaps{ClientID: "box", Protocol: "silo", LiveRecoveryEncode: true, VideoCodecs: []string{"h264"}, AudioCodecs: []string{"aac"},
				TranscodeVideoCodecs: []string{"h264"}, TranscodeAudioCodecs: []string{"aac"}, HLSContainers: []string{"fmp4", "mpegts"}, MaxHeight: 1080})
			if err != nil || info.ActiveSourceID != "best" {
				t.Fatalf("opened on %q: %v", info.ActiveSourceID, err)
			}
			defer s.Stop(context.Background(), info.ID, u)
			s.mu.Lock()
			relay := s.sessions[info.ID].owned.relay
			s.mu.Unlock()
			active := func() string {
				ss := relay.sess.Load()
				ss.mu.Lock()
				defer ss.mu.Unlock()
				return ss.info.ActiveSourceID
			}
			watch := func(d time.Duration, until func() bool) {
				for end := time.Now().Add(d); time.Now().Before(end) && !until(); time.Sleep(250 * time.Millisecond) {
					rec := httptest.NewRecorder()
					s.ServePlaylist(rec, httptest.NewRequest(http.MethodGet, "/index.m3u8", nil), info.ID, u)
					io.Copy(io.Discard, rec.Body)
				}
			}
			watch(5*time.Second, func() bool { return false })
			close(storm)
			started := time.Now()
			watch(16*time.Second, func() bool { return active() != "best" })
			mu.Lock()
			defer mu.Unlock()
			// With the limit off, the input can still be left once it stalls.
			if got := active(); got != tt.want && tt.limit >= 0 {
				t.Fatalf("on %q after %v and %d drops, want %q\n%s", got, time.Since(started), drops.Load(), tt.want, logs.String())
			}
			t.Logf("on %q after %v and %d drops", active(), time.Since(started).Round(time.Millisecond), drops.Load())
			if strings.Contains(logs.String(), "re-encode") {
				t.Fatalf("the picture was re-encoded\n%s", logs.String())
			}
			if tt.silent {
				if !strings.Contains(logs.String(), whyInputDropping) || !strings.Contains(logs.String(), "owned relay source unavailable") {
					t.Fatalf("silent source not rejected within budget\n%s", logs.String())
				}
			} else if tt.want == "best" && strings.Contains(logs.String(), whyInputDropping) {
				t.Fatal("left an input that had to stay")
			}
		})
	}
}

func TestInputDropLimitDefaults(t *testing.T) {
	for configured, want := range map[int]int{0: 4, 7: 7, -1: 0, 21: 20, 1000: 20} {
		s := &Service{o: Options{InputDropLimit: func() int { return configured }}}
		if got := s.inputDropLimit(); got != want {
			t.Errorf("limit for %d = %d, want %d", configured, got, want)
		}
	}
	// Only the drops of the last ten seconds count.
	now := time.Unix(1_000_000, 0)
	tap := &upstreamTap{}
	for i := range 4 {
		tap.noteDropLocked(now.Add(time.Duration(i) * 4 * time.Second))
	}
	if got := tap.recentDropsLocked(now.Add(12 * time.Second)); got != 3 {
		t.Errorf("recent drops = %d, want 3", got)
	}
}

func TestDropBackupsExcludeCoolingSources(t *testing.T) {
	s := testService(t, Options{})
	c := Channel{ID: "news", Kind: "iptv", StreamSources: []StreamSource{
		{ID: "current", Enabled: true, URL: "https://example.com/current"},
		{ID: "ready", Enabled: true, URL: "https://example.com/ready"},
		{ID: "cooling", Enabled: true, URL: "https://example.com/cooling"},
	}}
	s.recordSourceHealth(c.ID, c.StreamSources[2], context.DeadlineExceeded, false)
	if got := s.dropBackups(c, "current"); len(got) != 1 || got[0].ID != "ready" {
		t.Fatalf("unexpected alternatives: %v", got)
	}
}
