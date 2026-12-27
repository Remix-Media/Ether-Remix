package debrid

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestBookSubmissionStorageFallback(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on", "PSE_INDEXER_STAGED": "on"})()
	for _, tc := range []struct {
		name, protocol     string
		total, used        int
		code               int
		msg                string
		full, add, success bool
	}{
		{"ebook", "torrent", 100, 5, 200, "", false, true, true},
		{"narrated", "nzb", 100, 5, 200, "", false, true, true},
		{"no space", "torrent", 100, 95, 200, "", true, false, false},
		{"unknown", "torrent", 0, 0, 200, "", false, false, false},
		{"quota", "torrent", 100, 5, 507, "QUOTA_EXCEEDED", false, true, false},
		{"changed", "torrent", 100, 5, 507, "STORAGE_FULL", true, true, false},
		{"timeout", "torrent", 100, 5, 504, "TIMEOUT", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var adds, reads atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					reads.Add(1)
					fmt.Fprintf(w, `{"storage":{"total":%d,"used":%d}}`, tc.total, tc.used)
				case "/add":
					adds.Add(1)
					if r.URL.Query().Get("type") != tc.protocol {
						t.Error("wrong type")
					}
					w.WriteHeader(tc.code)
					if tc.code != 200 {
						fmt.Fprintf(w, `{"error":{"code":"%s"}}`, tc.msg)
					} else {
						fmt.Fprint(w, `{"job":{"id":"saved","status":"queued"}}`)
					}
				default:
					t.Error("unexpected request")
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{ProviderOptions: ProviderOptions{BaseURL: srv.URL}})
			if _, err := s.SubmitBook(core.WithUnattendedSearch(t.Context()), tc.protocol, 10, []byte("file")); err == nil || reads.Load() != 0 {
				t.Fatal("background submission")
			}
			job, err := s.SubmitBook(t.Context(), tc.protocol, 10, []byte("file"))
			if errors.Is(err, ErrStorageFull) != tc.full || (adds.Load() == 1) != tc.add || (err == nil && job.ID == "saved") != tc.success || reads.Load() != 1 {
				t.Fatalf("reads=%d adds=%d err=%v", reads.Load(), adds.Load(), err)
			}
		})
	}
}
