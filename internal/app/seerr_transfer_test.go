package app

import (
	"context"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/store"
)

// Each test runs against a private database or PostgreSQL schema.
func rejectSeerrWrite(t *testing.T, db *sql.DB, name, event, table, condition string) func() {
	t.Helper()
	trigger := fmt.Sprintf(`CREATE TRIGGER %s BEFORE %s ON %s WHEN (%s) BEGIN SELECT RAISE(FAIL,'unavailable'); END`, name, event, table, condition)
	drop := "DROP TRIGGER " + name
	if store.DialectOf(db) == store.Postgres {
		trigger = fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'unavailable'; END; $$;
			CREATE TRIGGER %s BEFORE %s ON %s FOR EACH ROW WHEN (%s) EXECUTE FUNCTION %s()`, name, name, event, table, condition, name)
		drop += " ON " + table + "; DROP FUNCTION " + name + "()"
	}
	if _, err := db.Exec(trigger); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := db.Exec(drop); err != nil {
			t.Fatal(err)
		}
	}
}

// Exercise the actual dispatch, edition selection, confirmation and import.
// The network peers, synthetic M4B probe and external library publication are stubbed.
func TestSeerrBookLostHydranosReply(t *testing.T) {
	t.Run("full at storage check", func(t *testing.T) { checkBookFallback(t, false, "", false) })
	t.Run("full at submission", func(t *testing.T) { checkBookFallback(t, true, "", false) })
}

func TestSeerrBookSecondAccountAfterRefusal(t *testing.T) {
	checkBookFallback(t, true, "", true)
}

func TestSeerrBookRefusedCleanup(t *testing.T) {
	t.Run("database receipt", func(t *testing.T) { checkBookFallback(t, true, "database", true) })
	t.Run("sealed receipt", func(t *testing.T) { checkBookFallback(t, true, "sealed", true) })
	t.Run("interrupted handoff", func(t *testing.T) { checkBookFallback(t, true, "handoff", false) })
}

func checkBookFallback(t *testing.T, fullAtAdd bool, cleanup string, secondAccount bool) {
	a, s := audioFixture(t)
	ctx := t.Context()
	root, mount := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(mount, "test.m4b"), []byte("book"), 0600); err != nil {
		t.Fatal(err)
	}
	torrent := []byte("d4:infod6:lengthi4e4:name8:test.m4bee")
	meta, err := newznab.ParseTorrent(torrent)
	if err != nil {
		t.Fatal(err)
	}
	var adds, uploads, checks, queries, torrentQueries atomic.Int32
	var capacity atomic.Int32
	var direct atomic.Bool
	preflight := make(chan func(), 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			torrentQueries.Add(1)
			fmt.Fprintf(w, `<rss><channel><item><title>Test.Volume.M4B</title><guid>edition</guid><link>http://%s/descriptor</link><enclosure type="application/x-bittorrent" url="http://%s/descriptor" length="4"/></item>
			<item><title>Test.Volume.Album.MP3</title><guid>music</guid><link>http://%s/music</link><enclosure type="application/x-bittorrent" url="http://%s/music" length="4"/><category>3010</category></item></channel></rss>`, r.Host, r.Host, r.Host, r.Host)
		case "/descriptor":
			w.Header().Set("Content-Type", "application/x-bittorrent")
			w.Write(torrent)
		case "/user":
			if secondAccount && r.Header.Get("Authorization") == "Bearer spare" {
				var n int
				if cleanup != "" || adds.Load() != 1 || a.db.QueryRow("SELECT COUNT(*) FROM libnup_submissions").Scan(&n) != nil || n != 0 {
					t.Error("second account used before confirmed cleanup")
				}
			} else if capacity.Load() == 0 {
				select {
				case poll := <-preflight:
					poll()
				default:
					t.Error("repeated preflight")
				}
			}
			if fullAtAdd {
				fmt.Fprint(w, `{"storage":{"total":100,"used":0}}`)
				return
			}
			fmt.Fprintf(w, `{"storage":{"total":100,"used":%d}}`, 100-capacity.Load())
		case "/check":
			checks.Add(1)
			fmt.Fprint(w, `{"results":[]}`)
		case "/add":
			if adds.Add(1) == 1 && fullAtAdd {
				w.WriteHeader(http.StatusInsufficientStorage)
				fmt.Fprint(w, `{"error":{"code":"STORAGE_FULL"}}`)
				return
			}
			if secondAccount && r.Header.Get("Authorization") == "Bearer spare" {
				fmt.Fprint(w, `{"job":{"id":"accepted","status":"queued"}}`)
				return
			}
			fmt.Fprint(w, `{"job":{"id":"duplicate","status":"queued"}}`)
		case "/api/status":
			fmt.Fprint(w, `{"version":"4.10.0"}`)
		case "/api/categories":
			fmt.Fprint(w, `[{"name":"Remix Ebooks","targets":["VPN1"]}]`)
		case "/api/engines":
			fmt.Fprint(w, `[{"id":"VPN1","bind_interface":"hgvpn1","listening":true}]`)
		case "/api/v2/torrents/add":
			if r.Method != "POST" || r.FormValue("category") != "Remix Ebooks" || r.FormValue("engine") != "VPN1" {
				t.Error("wrong target")
			}
			uploads.Add(1)
			w.WriteHeader(http.StatusGatewayTimeout)
		case "/api/v2/torrents/info":
			queries.Add(1)
			if uploads.Load() == 0 {
				fmt.Fprint(w, "[]")
				return
			}
			fmt.Fprintf(w, `[{"hash":%q,"category":"Remix Ebooks","progress":1,"save_path":"/books"}]`, meta.InfoHash)
		case "/api/torrents/" + meta.InfoHash + "/limits":
			engine := "VPN1"
			if direct.Load() {
				engine = "hoard"
			}
			fmt.Fprintf(w, `{"info_hash":%q,"copies":[{"engine":%q}]}`, meta.InfoHash, engine)
		case "/api/v2/torrents/files":
			if direct.Load() {
				t.Error("opened a book on a direct engine")
			}
			fmt.Fprint(w, `[{"name":"test.m4b","size":4}]`)
		default:
			t.Error("unexpected route", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	vars := pseenv.Snapshot()
	for k, v := range map[string]string{"PSE_STREAM_FIRST": "on", "PSE_TORRENT": "on", "PSE_TORRENT_CLIENT": "hydranos", "PSE_TORRENT_URL": server.URL, "PSE_TORRENT_KEY": "test-one", "PSE_TORRENT_PATH_MAP": "/books=" + mount, "PSE_BOOK_AUDIO_ROOT": root, "PSE_BOOK_MOUNT": mount} {
		vars[k] = v
	}
	defer pseenv.Replace(vars)()
	c := requests.Load()
	owner, err := a.users.Authenticate(ctx, "test-owner")
	if err != nil {
		t.Fatal(err)
	}
	indexers := []config.Indexer{{ID: "prowlarr-books", Name: "Books", Enabled: true, URL: server.URL, Protocol: "torrent", APIKey: "test"}}
	settings, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Update(func(cfg *config.Config) error { cfg.Indexers = indexers; return nil }); err != nil {
		t.Fatal(err)
	}
	manager := newznab.NewManager(a.db, indexers, newznab.Options{})
	defer manager.Close()
	cfg := config.Debrid{Providers: []config.DebridProvider{{ID: "ln", Kind: "libnup", Enabled: true, APIKey: "test", Libnup: config.LibnupOptions{Torrent: true}}}}
	if secondAccount {
		spare := cfg.Providers[0]
		spare.ID, spare.APIKey, spare.Priority = "spare", "spare", spare.Priority+1
		cfg.Providers = append(cfg.Providers, spare)
	}
	worker := &App{db: a.db, cfg: settings, opts: a.opts, users: a.users, indexers: manager, debrid: debrid.NewService(cfg, debrid.Options{DB: a.db, HydranosBookInUse: hydranosBookInUse, ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL}})}
	worker.ownedMedia()
	defer pseRuntimes.Delete(worker)
	local := pseRuntimeOf(worker).local
	if err := local.Add(core.WithCatalogViewer(ctx, owner), localmedia.Root{Name: "Books", Path: root, Kind: "audiobook"}); err != nil {
		t.Fatal(err)
	}
	local.Probe = func(context.Context, *os.File, string) (localmedia.File, error) {
		return localmedia.File{Duration: 3, BookTagVersion: 1}, nil
	}
	local.Publish = func(context.Context, localmedia.Root, []localmedia.File) error { return nil }
	request := func(provider string) (requests.Audio, string) {
		t.Helper()
		dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", fmt.Sprintf(`{"mediaKind":"audiobook","title":"Volume","authors":["Test"],"providerID":%q}`, provider))
		list, err := s.AudioList(ctx, c, "review")
		if err != nil || len(list) != 1 {
			t.Fatal("review", len(list), err)
		}
		before := torrentQueries.Load()
		data := adminTestAudio(t, worker, s, fmt.Sprintf(`{"id":%d,"action":"download"}`, list[0].ID), 200)
		var usenet struct {
			Choices    []any
			Incomplete bool
		}
		if json.Unmarshal([]byte(data), &usenet) != nil || usenet.Choices == nil || len(usenet.Choices) != 0 || usenet.Incomplete || torrentQueries.Load() != before {
			t.Fatal("explicit Usenet request fell back to another source", data)
		}
		return list[0], audioSelection(t, worker, s, list[0].ID)
	}
	b, confirm := request("one")
	preflight <- func() {
		row, err := s.AudioItem(ctx, c, b.ID)
		if err != nil {
			t.Error(err)
			return
		}
		// During /user a restart must leave exactly the initial review
		// request. No POST was possible yet, even if the process stops here.
		var claims int
		if err := worker.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM libnup_submissions").Scan(&claims); err != nil || claims != 0 || row.State != "review" || row.Receipt != "" {
			t.Errorf("premature reservation: %v claims=%d state=%s", err, claims, row.State)
		}
		worker.receiveOneSeerrFile(ctx, c, s, row)
	}
	var allowCleanup func()
	if cleanup == "handoff" {
		// After the Libnup refusal and release, both the switch to Hydranos
		// and an immediate return to review fail. Restart with only the DB.
		allowCleanup = rejectSeerrWrite(t, a.db, "reject_handoff", "UPDATE", "pse_request_audio",
			`NEW.state='review' OR NEW.receipt LIKE '%"Hydranos"%'`)
	} else if cleanup != "" {
		allowCleanup = rejectSeerrWrite(t, a.db, "reject_cleanup", "DELETE", "libnup_submissions", "TRUE")
		if cleanup == "sealed" {
			defer rejectSeerrWrite(t, a.db, "reject_refusal", "UPDATE", "pse_request_audio", "OLD.state='uncertain' AND NEW.state='uncertain'")()
		}
	}
	if secondAccount && cleanup == "" {
		adminTestAudio(t, worker, s, confirm, http.StatusOK)
		row, err := s.AudioItem(ctx, c, b.ID)
		var receipt bookReceipt
		if err != nil || row.State != "acquiring" || json.Unmarshal([]byte(row.Receipt), &receipt) != nil ||
			receipt.Job.ID != "accepted" || receipt.Job.Refused || receipt.Pending || adds.Load() != 2 || uploads.Load() != 0 {
			t.Fatalf("missing second account receipt: %v state=%s adds=%d uploads=%d", err, row.State, adds.Load(), uploads.Load())
		}
		return
	}
	adminTestAudio(t, worker, s, confirm, http.StatusConflict)
	pending, err := s.AudioItem(ctx, c, b.ID)
	var receipt bookReceipt
	if cleanup != "" {
		if err != nil || pending.State != "uncertain" || json.Unmarshal([]byte(pending.Receipt), &receipt) != nil ||
			!receipt.Pending || receipt.Job.Token == "" || receipt.Job.Refused != (cleanup != "sealed") {
			t.Fatal("lost refused reservation", pending.State, err)
		}
		if cleanup == "handoff" {
			var n int
			if err := a.db.QueryRow("SELECT COUNT(*) FROM libnup_submissions").Scan(&n); err != nil || n != 0 {
				t.Fatal("expected Libnup reservation to be released before interruption", n, err)
			}
		}
		restarted := &App{db: a.db, cfg: settings, opts: worker.opts, debrid: debrid.NewService(cfg, debrid.Options{DB: a.db, ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL}})}
		restarted.receiveOneSeerrFile(ctx, c, s, pending)
		if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "uncertain" || row.Receipt != pending.Receipt {
			t.Fatal("returned to review before cleanup", err)
		}
		allowCleanup()
		restarted.receiveOneSeerrFile(ctx, c, s, pending)
		row, err := s.AudioItem(ctx, c, b.ID)
		if err != nil || row.State != "review" || row.Receipt != "" {
			t.Fatal("review unavailable after cleanup", row.State, err)
		}
		var count int
		if err := a.db.QueryRow("SELECT COUNT(*) FROM libnup_submissions").Scan(&count); err != nil || count != 0 ||
			adds.Load() != 1 || uploads.Load() != 0 || checks.Load() != 0 {
			t.Fatalf("cleanup replayed transfer: %v claims=%d adds=%d uploads=%d checks=%d", err, count, adds.Load(), uploads.Load(), checks.Load())
		}
		if _, err := os.Stat(restarted.bookAckPath(receipt.Job)); !os.IsNotExist(err) {
			t.Fatal("cleanup receipt retained", err)
		}
		return
	}
	if err != nil || pending.State != "uncertain" || json.Unmarshal([]byte(pending.Receipt), &receipt) != nil || receipt.Hash != meta.InfoHash || uploads.Load() != 1 {
		t.Fatalf("missing fallback receipt: %v %s uploads=%d", err, pending.State, uploads.Load())
	}
	if checks.Load() != 0 {
		t.Error("recovery ran before preflight completed")
	}
	var wantAdds int32
	if fullAtAdd {
		wantAdds = 1
	}
	var claims int
	if err := worker.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM libnup_submissions").Scan(&claims); err != nil || claims != 0 || adds.Load() != wantAdds {
		t.Fatalf("fallback left a Libnup reservation: %v claims=%d adds=%d", err, claims, adds.Load())
	}
	capacity.Store(100)
	// A second node switches off stream-first while Hydranos owns this book.
	// Even a different release ID with fresh Libnup storage must not POST.
	digest, err := hex.DecodeString(meta.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	off := pseenv.Snapshot()
	off["PSE_STREAM_FIRST"] = "off"
	restoreMode := pseenv.Replace(off)
	video := debrid.NewService(cfg, debrid.Options{DB: a.db, HydranosBookInUse: hydranosBookInUse, ProviderOptions: debrid.ProviderOptions{BaseURL: server.URL}})
	indexer := debrid.NewIndexer(manager, video)
	checkBlocked := func(r core.Release) {
		t.Helper()
		if _, err := indexer.FetchNZB(ctx, r); !errors.Is(err, core.ErrDownloadQueued) || adds.Load() != wantAdds {
			t.Errorf("%s playback competed with book: %v, adds=%d", r.ID, err, adds.Load())
		}
	}
	rel := core.Release{ID: "video", IndexerID: "prowlarr-books", Protocol: core.ProtocolTorrent, InfoHash: meta.InfoHash, NZBURL: server.URL + "/descriptor", Size: 4, Name: "Other release"}
	checkBlocked(rel)
	rel.ID, rel.NZBURL, rel.InfoHash = "magnet-only", "", ""
	rel.MagnetURL = "magnet:?xt=urn:btih:" + meta.InfoHash
	checkBlocked(rel)
	rel.ID, rel.InfoHash = "magnet-base32", base32.StdEncoding.EncodeToString(digest)
	rel.MagnetURL = "magnet:?xt=urn:btih:" + rel.InfoHash
	checkBlocked(rel)
	restoreMode()
	_, other := request("alias")
	rr := httptest.NewRecorder()
	worker.seerrAudioAdmin(rr, httptest.NewRequest("POST", "/requests/audio", strings.NewReader(other)), s)
	if rr.Code != 409 || adds.Load() != wantAdds || uploads.Load() != 1 {
		t.Errorf("duplicate submission: HTTP %d Libnup=%d Hydranos=%d", rr.Code, adds.Load(), uploads.Load())
	}
	before := queries.Load()
	changed := pseenv.Snapshot()
	changed["PSE_TORRENT_KEY"] = "test-two"
	restore := pseenv.Replace(changed)
	worker.receiveOneSeerrFile(ctx, c, s, pending)
	restore()
	if queries.Load() != before {
		t.Error("recovery queried a different account")
	}
	direct.Store(true)
	worker.receiveOneSeerrFile(ctx, c, s, pending)
	if unverified, err := s.AudioItem(ctx, c, b.ID); err != nil || unverified.State != "uncertain" || unverified.Receipt != pending.Receipt {
		t.Fatal("adopted a direct transfer after losing the reply", err)
	}
	direct.Store(false)
	worker.receiveOneSeerrFile(ctx, c, s, pending)
	active, err := s.AudioItem(ctx, c, b.ID)
	if err != nil || active.State != "acquiring" {
		t.Fatal(active.State, err)
	}
	direct.Store(true)
	if r, _, _, err := worker.openSeerrFile(ctx, receipt, true); !errors.Is(err, core.ErrSubmissionUncertain) || r != nil {
		t.Fatal("accepted a book moved off VPN1", err)
	}
	direct.Store(false)
	restore = pseenv.Replace(changed)
	before = queries.Load()
	worker.receiveOneSeerrFile(ctx, c, s, active)
	restore()
	suspended, err := s.AudioItem(ctx, c, b.ID)
	if err != nil || suspended.State != "uncertain" || queries.Load() != before {
		t.Fatal("account change did not suspend import", suspended.State, err)
	}
	worker.receiveOneSeerrFile(ctx, c, s, suspended)
	active, err = s.AudioItem(ctx, c, b.ID)
	if err != nil || active.State != "acquiring" {
		t.Fatal("resume", active.State, err)
	}
	worker.receiveOneSeerrFile(ctx, c, s, active)
	row, err := s.AudioItem(ctx, c, b.ID)
	if err != nil || row.State != "local" {
		t.Fatal("local import", row.State, err, local.Status())
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	busy, err := hydranosBookInUse(ctx, tx, receipt.Job.SourceKey)
	_ = tx.Rollback()
	if err != nil || busy || receipt.Job.SourceKey == "" {
		t.Fatalf("import did not release its source: busy=%v err=%v", busy, err)
	}
	for range 2 {
		files, err := local.Files(ctx, "audiobook")
		if err != nil || len(files) != 1 || !strings.Contains(files[0].Path, "Volume") || files[0].Name != b.Title || files[0].Author != b.Creator {
			t.Fatalf("tagless import lost book metadata: %+v %v", files, err)
		}
		items := localmedia.AudiobookItems(files)
		if len(items) != 2 || items[0].Title != b.Title || !items[1].Playable || !audioName(items[1].Title, b.Title) || !bookAuthor(items[1].Fields["authors"], b.Creator) {
			t.Fatalf("cannot match published book: %+v", items)
		}
		if err := local.ScanRoot(ctx, files[0].RootID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSeerrBookEditionRejectsMusic(t *testing.T) {
	b := requests.Audio{Kind: "audiobook", Title: "Volume", Creator: "Test"}
	for _, tc := range []struct {
		kind  int
		label string
		allow bool
	}{
		{3030, "MP3", true},
		{3000, "MP3", false},
		{3010, "M4B", false},
		{3040, "Livre.Audio", false},
		{0, "Audiobook", true},
		{3000, "M4B", true},
		{7000, "Livre.Audio", true},
	} {
		r := core.Release{Name: "Test.Volume." + tc.label, Category: tc.kind, Protocol: core.ProtocolUsenet, Size: 42, NZBURL: "https://example.invalid/edition"}
		if bookEdition(b, r) != tc.allow {
			t.Errorf("category %d label %s", tc.kind, tc.label)
		}
	}
}

func TestSeerrActiveBookProtectsLibnup(t *testing.T) {
	a, s := audioFixture(t)
	ctx, c := t.Context(), requests.Load()
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"audiobook","title":"Volume","authors":["Test"],"providerID":"shared"}`)
	rows, err := s.AudioList(ctx, c, "review")
	if err != nil || len(rows) != 1 {
		t.Fatalf("review rows %d err %v", len(rows), err)
	}
	b := rows[0]
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	raw, err := json.Marshal(bookReceipt{Job: debrid.BookJob{Account: "account", SourceKey: "source"}})
	if err != nil {
		t.Fatal(err)
	}
	receipt := string(raw)
	if err = s.ReserveTransfer(ctx, tx, c, b, "source", receipt); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES('account','source','job'),('other','source','job')`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"uncertain", "acquiring", "importing", "local"} {
		if state != "uncertain" {
			if err = s.MoveAudio(ctx, c, b, state, receipt, ""); err != nil {
				t.Fatal(err)
			}
		}
		b.State, b.Receipt = state, receipt
		for _, account := range []string{"account", "other"} {
			busy, err := a.libnupBookInUse(ctx, account, "job")
			if err != nil || busy != (state != "local" && account == "account") {
				t.Fatalf("%s %s busy=%v err=%v", state, account, busy, err)
			}
		}
	}
}
