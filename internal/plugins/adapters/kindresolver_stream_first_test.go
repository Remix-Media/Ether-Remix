package adapters

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/kindstream"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pluginitems"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/torrentclient"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestKindStreamFirstTorrentQueue(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on", "PSE_INDEXER_STAGED": "on"})()
	for _, tc := range []struct {
		name                string
		used, libnup, hydra int
		queued              bool
	}{
		{"magnet", 0, 1, 0, true},
		{"ambiguous", 0, 1, 0, false},
		{"ambiguous native", 99, 0, 1, false},
		{"existing native", 99, 0, 0, true},
		{"existing other category", 99, 0, 0, false},
		{"private descriptor", 0, 0, 0, false},
		{"private hint", 0, 0, 0, false},
		{"addons", 0, 0, 0, false},
		{"private", 0, 0, 0, false},
		{"mismatch", 0, 0, 0, false},
		{"next after mismatch", 0, 1, 0, true},
		{"next after missing descriptor", 0, 1, 0, true},
		{"descriptor", 0, 1, 0, true},
		{"full", 99, 0, 1, true},
		{"full base32", 99, 0, 1, true},
		{"unbound", 99, 0, 0, false},
		{"quota", 0, 1, 0, false},
		{"music", 0, 0, 0, false},
		{"background", 0, 0, 0, false},
		{"no queue", 0, 0, 0, false},
		{"cached only", 0, 0, 0, false},
		{"scoped", 0, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var adds, native, storageChecks atomic.Int32
			var confirmed atomic.Bool
			data := []byte("d4:infod6:lengthi12e4:name8:test.mkvee")
			if tc.name == "private descriptor" {
				data = []byte("d4:infod6:lengthi12e4:name8:test.mkv7:privatei1eee")
			}
			meta, err := newznab.ParseTorrent(data)
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/user":
					if storageChecks.Add(1) > 1 && (tc.name == "ambiguous native" || tc.name == "existing native") {
						fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
						return
					}
					fmt.Fprintf(w, `{"storage":{"total":100,"used":%d}}`, tc.used)
				case "/jobs":
					fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
				case "/add":
					adds.Add(1)
					b, _ := io.ReadAll(r.Body)
					if tc.name == "descriptor" {
						if string(b) != string(data) {
							t.Error("resolved descriptor not uploaded")
						}
					} else if !strings.Contains(string(b), meta.InfoHash) {
						t.Error("missing magnet")
					}
					if tc.name == "ambiguous" {
						fmt.Fprint(w, "{")
						return
					}
					if tc.name == "quota" {
						w.WriteHeader(507)
						fmt.Fprint(w, `{"error":{"code":"QUOTA_EXCEEDED"}}`)
						return
					}
					fmt.Fprint(w, `{"job":{"id":"1","status":"queued"}}`)
				case "/api/v2/torrents/info":
					if confirmed.Load() {
						fmt.Fprintf(w, `[{"hash":"%s","category":"video","progress":0.1,"state":"downloading"}]`, meta.InfoHash)
						return
					}
					fmt.Fprint(w, "[]")
				case "/api/torrents/" + meta.InfoHash + "/limits":
					fmt.Fprintf(w, `{"info_hash":%q,"copies":[{"engine":"VPN1"}]}`, meta.InfoHash)
				case "/api/status":
					fmt.Fprint(w, `{"version":"4.10.0"}`)
				case "/api/categories":
					fmt.Fprint(w, `[{"name":"video","targets":["VPN1"]}]`)
				case "/api/engines":
					fmt.Fprintf(w, `[{"id":"VPN1","bind_interface":"hgvpn1","listening":%t}]`, tc.name != "unbound")
				case "/api/v2/torrents/add":
					native.Add(1)
					if r.FormValue("engine") != "VPN1" || newznab.InfoHashFromMagnet(r.FormValue("urls")) != meta.InfoHash {
						t.Error("wrong native target")
					}
					if tc.name == "ambiguous native" {
						fmt.Fprint(w, "unreadable")
						return
					}
					confirmed.Store(true)
					fmt.Fprint(w, "Ok.")
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			q, err := torrentclient.NewHydranos(srv.URL, "test", srv.Client())
			if err != nil {
				t.Fatal(err)
			}
			db := store.OpenTest(t)
			inner := &releaseFilesIndexer{}
			open := func(category string) *KindResolver {
				svc := debrid.NewService(config.Debrid{
					CachedOnly: tc.name == "cached only",
					Providers: []config.DebridProvider{{
						ID: "test", Kind: "libnup", Enabled: true, APIKey: "test",
						Libnup: config.LibnupOptions{Torrent: true},
					}},
				}, debrid.Options{
					DB:              db,
					ProviderOptions: debrid.ProviderOptions{BaseURL: srv.URL, HTTPClient: srv.Client()},
				})
				t.Cleanup(svc.Close)
				svc.RegisterPluginProvider(torrentclient.ProviderID, "local", &torrentclient.Provider{
					Settings: torrentclient.Settings{Category: category, Download: true, MaxPerDay: 1},
					Slots:    []*torrentclient.Slot{{Client: q, Conf: torrentclient.ClientConf{SavePath: "/downloads"}}},
				})
				return NewKindResolver(KindResolverDeps{Debrid: svc, Indexer: debrid.NewIndexer(inner, svc), Engine: stubEngine{}})
			}
			kr := open("video")
			if strings.HasPrefix(tc.name, "existing") {
				confirmed.Store(true)
				if tc.name == "existing other category" {
					kr = open("different")
				}
			}
			ctx := withReleaseQueueMode(core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback))
			rel := core.Release{ID: "kind:test", InfoHash: meta.InfoHash, Name: "test", Protocol: core.ProtocolTorrent, Size: 12, Category: 2000}
			switch tc.name {
			case "full base32":
				digest, err := hex.DecodeString(meta.InfoHash)
				if err != nil {
					t.Fatal(err)
				}
				rel.InfoHash = base32.StdEncoding.EncodeToString(digest)
				rel.MagnetURL = "magnet:?xt=urn:btih:" + rel.InfoHash
			case "private":
				rel.Private = true
			case "mismatch":
				rel.MagnetURL = "magnet:?xt=urn:btih:" + strings.Repeat("a", 40)
			case "addons":
				ctx = core.WithQuickSource(ctx, "addons", nil)
			case "background":
				ctx = core.WithUnattendedSearch(ctx)
			case "no queue":
				ctx = core.WithoutDownloadQueue(ctx)
			case "scoped":
				rel.ScopedQueueKey = "ticket"
			case "music":
				rel.Category = 3000
			case "descriptor", "private descriptor", "private hint":
				rel.Private = tc.name == "private hint"
				rel.SetTorrentSource("magnet:?xt=urn:btih:"+rel.InfoHash, data)
			}
			if tc.name == "magnet" || strings.HasPrefix(tc.name, "next after ") || strings.HasPrefix(tc.name, "ambiguous") {
				var failures []kindstream.SourceFailure
				for _, hash := range []string{meta.InfoHash, strings.Repeat("b", 40)} {
					hint := &core.ReleaseHint{Candidate: &core.SourceCandidate{Title: "test", InfoHash: hash, Size: 12, Category: 2000}}
					failures = append(failures, kindstream.SourceFailure{Source: core.PlayableSource{Release: hint}, Err: core.ErrNotCached})
				}
				if tc.name == "next after mismatch" {
					failures[0].Source.Release.Magnet = "magnet:?xt=urn:btih:" + strings.Repeat("a", 40)
					failures[1].Source.Release.Candidate.InfoHash = meta.InfoHash
				}
				if tc.name == "next after missing descriptor" {
					failures[0].Source.Release.TorrentRef = core.PluginTorrentRefPrefix + "missing"
					failures[0].Source.Release.Candidate.InfoHash = strings.Repeat("b", 40)
					failures[1].Source.Release.Candidate.InfoHash = meta.InfoHash
				}
				deps := kr.kindstreamDeps(ctx, pluginitems.KindRecord{}, core.Library{}, core.KindItem{Key: 123}, nil, nil)
				_, _, err, _ = kr.settleUncachedReleases(withoutReleaseQueueMode(ctx), failures, deps)
				if tc.name == "ambiguous native" {
					t.Run("restart without stream first", func(t *testing.T) {
						defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "off", "PSE_INDEXER_STAGED": "on"})()
						// Another edition only shares the plugin item's identity.
						// Let each opener rebuild the release from the hint.
						restarted := open("video")
						play := core.WithQuickSource(ctx, "torrent", nil)
						alternate := failures[1].Source
						item := restarted.kindstreamDeps(play, pluginitems.KindRecord{}, core.Library{}, core.KindItem{Key: 123}, nil, nil)
						if _, e := item.OpenRelease(play, *alternate.Release); !errors.Is(e, core.ErrSubmissionUncertain) || native.Load() != 1 {
							t.Fatalf("item lost the pending Hydranos receipt: %v, adds=%d", e, native.Load())
						}
						part := restarted.kindstreamDeps(play, pluginitems.KindRecord{}, core.Library{}, core.KindItem{Key: 456, PartKey: 123}, nil, nil)
						if _, e := part.OpenReleaseSource(play, alternate); !errors.Is(e, core.ErrSubmissionUncertain) || native.Load() != 1 {
							t.Fatalf("part lost the pending Hydranos receipt: %v, adds=%d", e, native.Load())
						}
					})
				}
				if tc.name == "next after missing descriptor" && inner.resolveCalls != 1 {
					t.Fatalf("descriptor resolution attempts = %d, want 1", inner.resolveCalls)
				}
				if tc.name == "magnet" || tc.name == "ambiguous" {
					want := core.ErrDownloadQueued
					if tc.name == "ambiguous" {
						want = core.ErrSubmissionUncertain
					}
					if _, e := deps.OpenRelease(ctx, *failures[1].Source.Release); !errors.Is(e, want) || adds.Load() != 1 {
						t.Fatalf("new release for same plugin item: %v, adds %d", e, adds.Load())
					}
				}
			} else {
				_, err = kr.openPreparedRelease(ctx, rel)
			}
			if tc.name == "existing native" {
				if _, e := open("video").openPreparedRelease(ctx, rel); !errors.Is(e, core.ErrDownloadQueued) || storageChecks.Load() != 1 {
					t.Fatalf("existing native transfer lost on restart: %v, checks=%d", e, storageChecks.Load())
				}
			}
			if tc.name == "ambiguous native" && (!errors.Is(err, core.ErrSubmissionUncertain) || errors.Is(err, core.ErrDownloadRefused)) {
				t.Fatalf("uncertain submission reclassified: %v", err)
			}
			if tc.name == "ambiguous native" {
				// Recreate the service with only the persistent database. A
				// different destination cannot attest to the original submission.
				retry := rel
				retry.QueueTitleKey = 123
				other := retry
				other.InfoHash = strings.Repeat("b", 40)
				if _, e := kr.openPreparedRelease(ctx, other); !errors.Is(e, core.ErrSubmissionUncertain) || errors.Is(e, core.ErrDownloadQueued) || storageChecks.Load() != 1 {
					t.Fatal("different release reported as queued or submitted", e)
				}
				// Look up the original claim by hash after Libnup has recovered.
				if _, e := kr.openPreparedRelease(ctx, retry); !errors.Is(e, core.ErrSubmissionUncertain) || errors.Is(e, core.ErrDownloadQueued) || storageChecks.Load() != 1 {
					t.Fatal("resubmitted after ambiguous response", e, storageChecks.Load())
				}
				kr = open("video")
				if _, e := kr.openPreparedRelease(ctx, other); !errors.Is(e, core.ErrSubmissionUncertain) || storageChecks.Load() != 1 {
					t.Fatal("restart lost the fallback for this title", e, storageChecks.Load())
				}
				if _, e := kr.openPreparedRelease(ctx, retry); !errors.Is(e, core.ErrSubmissionUncertain) || storageChecks.Load() != 1 {
					t.Fatal("restart lost the fallback hash", e, storageChecks.Load())
				}
				confirmed.Store(true)
				if _, e := open("different").openPreparedRelease(ctx, other); !errors.Is(e, core.ErrSubmissionUncertain) {
					t.Fatal("another destination confirmed this download", e)
				}
				if _, e := kr.openPreparedRelease(ctx, other); !errors.Is(e, core.ErrDownloadQueued) || errors.Is(e, core.ErrSubmissionUncertain) {
					t.Fatal("confirmation not reflected on another release", e)
				}
				if _, e := kr.openPreparedRelease(ctx, retry); !errors.Is(e, core.ErrDownloadQueued) && !errors.As(e, new(*core.LocalDownloadError)) {
					t.Fatal("confirmed download not followed", e)
				}
			}
			if tc.name == "full base32" {
				if !errors.Is(err, core.ErrDownloadQueued) || native.Load() != 1 {
					t.Fatalf("base32 fallback: %v, native adds=%d", err, native.Load())
				}
				confirmed.Store(true)
				// A fresh service must find the receipt by hex hash alone.
				retry := rel
				retry.ID, retry.InfoHash, retry.MagnetURL = "kind:retry", meta.InfoHash, ""
				restarted := open("video")
				if _, e := restarted.openPreparedRelease(ctx, retry); !errors.Is(e, core.ErrDownloadQueued) || storageChecks.Load() != 1 {
					t.Fatalf("hex retry after restart: %v, storage checks=%d", e, storageChecks.Load())
				}
				lookup := core.WithQuickSource(withoutReleaseQueueMode(ctx), "torrent", nil)
				if _, e := restarted.openPreparedRelease(lookup, rel); !errors.Is(e, core.ErrDownloadQueued) {
					t.Fatalf("base32 playback: %v", e)
				}
			}
			if tc.name == "mismatch" && (!errors.Is(err, core.ErrWrongContent) || !errors.Is(err, core.ErrNotSubmitted)) {
				t.Fatalf("hash rejection must permit another release: %v", err)
			}
			if strings.HasPrefix(tc.name, "private") && !errors.Is(err, core.ErrPrivateUncached) {
				t.Fatalf("private release: %v", err)
			}
			if err == nil || errors.Is(err, core.ErrDownloadQueued) != tc.queued || int(adds.Load()) != tc.libnup || int(native.Load()) != tc.hydra || inner.fetchNZBCalls != 0 {
				t.Fatalf("err=%v libnup=%d hydra=%d fetches=%d", err, adds.Load(), native.Load(), inner.fetchNZBCalls)
			}
		})
	}
}

// The production chain wraps the actual indexer with StreamSources before
// handing it to the debrid indexer. A Libnup-only owner has no NNTP server.
func TestStreamFirstNZBWithoutNNTP(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	var adds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobs":
			fmt.Fprint(w, `{"jobs":[],"has_more":false}`)
		case "/add":
			adds.Add(1)
			if raw, err := io.ReadAll(r.Body); err != nil || string(raw) != "<nzb/>" {
				t.Errorf("original descriptor missing: %q, %v", raw, err)
			}
			fmt.Fprint(w, `{"job":{"id":"1","status":"queued"}}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	svc := debrid.NewService(config.Debrid{Providers: []config.DebridProvider{{ID: "test", Kind: "libnup", Enabled: true, APIKey: "test", Libnup: config.LibnupOptions{Usenet: true}}}}, debrid.Options{
		DB: store.OpenTest(t), ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL, HTTPClient: server.Client()},
	})
	defer svc.Close()
	r := core.Release{ID: "nzb", Protocol: core.ProtocolUsenet, NZBURL: "https://example.invalid", QueueTitleKey: 9}
	raw := &releaseFilesIndexer{nzbs: map[string][]byte{r.NZBURL: []byte("<nzb/>")}}
	ss := NewStreamSources(raw)
	ss.SetUsenetReady(func() bool { return false })
	ix := debrid.NewIndexer(ss, svc)
	ix.SetUsenetReady(func() bool { return false })
	ctx := core.WithQuickSource(core.WithIndexerPurpose(core.WithExplicitPlay(t.Context()), core.IndexerPurposePlayback), "usenet", nil)
	if _, err := ix.FetchNZB(ctx, r); !errors.Is(err, core.ErrNotAvailable) || raw.fetchNZBCalls != 0 {
		t.Fatal("NNTP probe unexpectedly fetched descriptor", err)
	}
	blocked := errors.New("descriptor blocked")
	ix.SetUsenetDescriptorCheck(func(core.Release, []byte) error { return blocked })
	if _, err := ix.QueueUsenet(ctx, r); !errors.Is(err, blocked) || !errors.Is(err, core.ErrNotSubmitted) || adds.Load() != 0 {
		t.Fatal("descriptor blocklist not applied", err, adds.Load())
	}
	ix.SetUsenetDescriptorCheck(nil)
	if _, err := ix.QueueUsenet(ctx, r); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != 1 || raw.fetchNZBCalls != 2 {
		t.Fatal("Libnup-only queue failed", err, adds.Load(), raw.fetchNZBCalls)
	}
}
