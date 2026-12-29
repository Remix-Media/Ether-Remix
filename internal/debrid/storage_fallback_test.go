package debrid

import (
	"context"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestStorageFallbackReservations(t *testing.T) {
	now := time.Now()
	db := store.OpenTest(t)
	svc := &Service{db: db, now: func() time.Time { return now }}
	ctx := t.Context()
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	sent := 0
	submit := func(key, hash string, outcome error) error {
		run, cancel := context.WithCancel(ctx)
		defer cancel()
		attempt := fallbackAttempt{s: svc, key: key, hash: hash}
		return SubmitStorageFallback(context.WithValue(run, storageFallback{}, attempt), hash, "vpn", func() error {
			// Even a process exit during the call must leave a durable reservation.
			var n int
			if err := db.QueryRow("SELECT COUNT(*) FROM debrid_storage_fallbacks WHERE info_hash=? AND confirmed_until=0", hash).Scan(&n); err != nil || n != 1 {
				t.Fatal("missing reservation before POST", n, err)
			}
			sent++
			cancel()
			return outcome
		})
	}
	if err := submit("title", a, core.ErrDownloadRefused); !errors.Is(err, core.ErrDownloadRefused) {
		t.Fatal(err)
	}
	if err := submit("title", a, nil); err != nil || sent != 2 {
		t.Fatal("definite refusal retained a reservation", sent, err)
	}
	if err := submit("title", b, nil); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 2 {
		t.Fatal("duplicate title", sent, err)
	}
	now = now.Add(queuedTTL + time.Minute)
	if err := submit("title", a, core.ErrSubmissionUncertain); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
		t.Fatal("expired confirmed reservation", sent, err)
	}
	now = now.Add(24 * time.Hour)
	for key, hash := range map[string]string{"title": b, "other": a} {
		if err := submit(key, hash, nil); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
			t.Fatal("lost uncertain transfer", sent, err)
		}
	}
	if _, err, found := svc.recoverFallback(ctx, "title", "", core.Release{Protocol: core.ProtocolUsenet}); !found || !errors.Is(err, core.ErrNotSubmitted) {
		t.Fatal("NZB retry bypassed reserved title", found, err)
	}
	// The legacy playback path and other nodes must honor the same fence.
	source := libnupSourceKey("torrent", a, nil, "")
	if _, _, err := svc.reserveLibnup(ctx, nil, nil, source, libnupPlayback{key: "test"}, nil); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("Libnup ignored an uncertain native fallback", err)
	}
	if _, _, err := svc.reserveLibnup(ctx, nil, nil, "different-source", libnupPlayback{key: "test", title: fallbackTitle("title")}, nil); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("Libnup ignored another source of the same title", err)
	}
	if _, err := db.Exec("INSERT INTO libnup_submissions(account,source_key) VALUES(?,?)", "test", libnupSourceKey("torrent", b, nil, "")); err != nil {
		t.Fatal(err)
	}
	if err := submit("other", b, nil); !errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
		t.Fatal("native fallback ignored a concurrent Libnup reservation", err, sent)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := submit("other", b, nil); !errors.Is(err, core.ErrNotSubmitted) || errors.Is(err, core.ErrSubmissionUncertain) || sent != 3 {
		t.Fatal("submitted without persistence", sent, err)
	}
}

type fallbackProbe struct {
	*fakeProvider
	target string
}

func (p *fallbackProbe) FindStorageFallback(_ context.Context, hash, target string) (bool, error) {
	return target == p.target && p.torrents[hash] != "", nil
}

func (p *fallbackProbe) LocalDownloads() bool { return true }

func TestStorageFallbackSurvivesStreamFirstDisabled(t *testing.T) {
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "on"})()
	db := store.OpenTest(t)
	first := torrentRelease("first")
	first.QueueTitleKey = 17
	before := &Service{db: db, now: time.Now}
	ctx := context.WithValue(t.Context(), storageFallback{}, fallbackAttempt{before, queueKey(first), first.InfoHash})
	if err := SubmitStorageFallback(ctx, first.InfoHash, "original", func() error {
		return core.ErrSubmissionUncertain
	}); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal(err)
	}

	// Restart with no in-memory claim. The other client could accept an add.
	s := NewService(config.Debrid{}, Options{DB: db})
	defer s.Close()
	p := &fallbackProbe{newFakeProvider("remix-torrent", nil, nil), "other"}
	s.RegisterPluginProvider("remix-torrent", "local", p)
	if _, err := s.queueDownload(t.Context(), first, func(context.Context, core.Release) ([]byte, error) {
		t.Fatal("Libnup fetch while the original outcome is unknown")
		return nil, nil
	}); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("stream-first retry", err)
	}
	defer pseenv.Replace(map[string]string{"PSE_STREAM_FIRST": "off"})()
	next := first
	next.InfoHash = strings.Repeat("b", 40)
	alias := first
	alias.QueueTitleKey = 18
	hash, err := hex.DecodeString(first.InfoHash)
	if err != nil {
		t.Fatal(err)
	}
	alias.InfoHash = base32.StdEncoding.EncodeToString(hash)
	for _, retry := range []core.Release{first, next, alias} {
		if _, err := s.QueueDownload(t.Context(), retry); !errors.Is(err, core.ErrSubmissionUncertain) || p.adds != 0 {
			t.Fatalf("native retry bypassed receipt: adds=%d err=%v", p.adds, err)
		}
		if _, _, ok := s.queuedFor(retry); ok {
			t.Fatal("temporary claim masks the persisted receipt")
		}
	}
	p.torrents[first.InfoHash] = first.InfoHash
	if _, err := s.QueueDownload(t.Context(), next); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("wrong client confirmed the original submission", err)
	}
	p.target = "original"
	if _, err := s.QueueDownload(t.Context(), next); !errors.Is(err, core.ErrDownloadQueued) || p.adds != 0 {
		t.Fatal("did not confirm the original destination", err, p.adds)
	}
	var until int64
	if err := db.QueryRow("SELECT confirmed_until FROM debrid_storage_fallbacks WHERE info_hash=?", first.InfoHash).Scan(&until); err != nil || until == 0 {
		t.Fatal("receipt still uncertain", err)
	}
	// A confirmed retry may read the native torrent, never probe a remote
	// debrider or leave another download on a client.
	other := newFakeProvider("other", nil, nil)
	s.RegisterPluginProvider("other", "remote", other)
	if _, err := s.QueueDownload(t.Context(), first); !errors.Is(err, core.ErrNotCached) {
		t.Fatal("expected the native client's cache miss", err)
	}
	if p.callCount("acquire") != 1 || p.adds != 0 || other.callCount("find")+other.callCount("acquire") != 0 {
		t.Fatal("confirmed recovery did not stay read-only and local")
	}
}

func TestStorageFallbackProbesLaterDestination(t *testing.T) {
	s := NewService(config.Debrid{}, Options{DB: store.OpenTest(t)})
	defer s.Close()
	hash := strings.Repeat("a", 40)
	ctx := context.WithValue(t.Context(), storageFallback{}, fallbackAttempt{s, "title", hash})
	if err := SubmitStorageFallback(ctx, hash, "second", func() error { return core.ErrSubmissionUncertain }); !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal(err)
	}
	for _, id := range []string{"first", "second"} {
		e := newEntry(config.DebridProvider{ID: id, Kind: "plugin:remix-torrent", Enabled: true}, 1)
		p := &fallbackProbe{newFakeProvider("remix-torrent", nil, nil), id}
		p.torrents[hash] = hash
		e.p = p
		s.entries = append(s.entries, e)
	}
	last := s.entries[1]
	if err := last.acquire(t.Context()); err != nil {
		t.Fatal(err)
	}
	limited, cancel := context.WithCancel(t.Context())
	defer cancel()
	last.sem.onSaturated = func(int, int, int) { cancel() }
	if _, err, found := s.recoverFallback(limited, "title", strings.Repeat("b", 40), core.Release{Protocol: core.ProtocolTorrent}); !found || !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("fallback confirmation bypassed provider concurrency limit", err)
	}
	last.release()
	_, err, found := s.recoverFallback(t.Context(), "title", strings.Repeat("b", 40), core.Release{Protocol: core.ProtocolTorrent})
	if !found || !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatalf("later destination was not reconciled: %v", err)
	}
	var until int64
	if err := s.db.QueryRow("SELECT confirmed_until FROM debrid_storage_fallbacks WHERE info_hash=?", hash).Scan(&until); err != nil || until == 0 {
		t.Fatal("receipt still uncertain", err)
	}
}

func TestStorageFallbackHonorsLibnupTitle(t *testing.T) {
	s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: store.OpenTest(t)})
	defer s.Close()
	entries := s.libnupEntries("torrent")
	r := func(key string) error {
		_, _, err := s.reserveLibnup(t.Context(), entries, entries[0], "source-"+key, libnupPlayback{key: key, title: fallbackTitle("title"), metadata: "{}"}, nil)
		return err
	}
	if err := r("first"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO libnup_submissions(account,source_key,remote_id) VALUES('other','source-first','different')`); err != nil {
		t.Fatal(err)
	}
	if q, found, err := s.loadLibnupClaim(t.Context(), fallbackTitle("title")); err != nil || !found || !q.uncertain {
		t.Fatal("acknowledgement from another account was accepted", err)
	}
	ctx := context.WithValue(t.Context(), storageFallback{}, fallbackAttempt{s, "title", strings.Repeat("a", 40)})
	native := func() error {
		return SubmitStorageFallback(ctx, strings.Repeat("a", 40), "second", func() error {
			t.Fatal("native add while Libnup owns this title")
			return nil
		})
	}
	for _, attempt := range []func() error{native, func() error { return r("second") }} {
		if err := attempt(); !errors.Is(err, core.ErrSubmissionUncertain) {
			t.Fatal("uncertain Libnup reservation bypassed", err)
		}
	}
	account := libnupAccount(entries[0].p.(*libnup))
	if err := s.releaseLibnup(t.Context(), account, "first", "source-first"); err != nil {
		t.Fatal(err)
	}
	if err := r("second"); err != nil {
		t.Fatal("definite refusal left a stale title claim", err)
	}
	if err := s.ackLibnup(t.Context(), account, "source-second", "id", true); err != nil {
		t.Fatal(err)
	}
	// Older versions persisted the submission ID before updating the job.
	if _, err := s.db.Exec(`UPDATE libnup_jobs SET remote_id='' WHERE account=? AND source_key='source-second'`, account); err != nil {
		t.Fatal(err)
	}
	q, found, err := s.loadLibnupClaim(t.Context(), fallbackTitle("title"))
	if err != nil || !found || q.uncertain {
		t.Fatal("accepted submission classified as uncertain", err)
	}
	if err := native(); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal("acknowledged Libnup reservation bypassed", err)
	}
	if _, err := s.finishLibnup(t.Context(), entries[0].p.(*libnup), "second", core.Release{}, LibnupJob{ID: "id", Status: "completed"}); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal("job without file list is still pending", err)
	}
	if err := native(); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal("incomplete snapshot released the title", err)
	}
}

func TestStorageFallbackRacesLibnupTitle(t *testing.T) {
	s := NewService(config.Debrid{Providers: []config.DebridProvider{libnupConfig()}}, Options{DB: sharedDB(t)})
	defer s.Close()
	entries := s.libnupEntries("torrent")
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() {
		<-start
		_, _, err := s.reserveLibnup(t.Context(), entries, entries[0], "different-source", libnupPlayback{key: "first", title: fallbackTitle("title"), metadata: "{}"}, nil)
		done <- err
	}()
	go func() {
		<-start
		a := fallbackAttempt{s, "title", strings.Repeat("a", 40)}
		done <- a.reserve(t.Context(), "vpn", "native")
	}()
	close(start)
	a, b := <-done, <-done
	if (a == nil) == (b == nil) || !errors.Is(errors.Join(a, b), core.ErrSubmissionUncertain) {
		t.Fatalf("want exactly one reservation and one blocked attempt, got %v and %v", a, b)
	}
}

func TestStorageFallbackPreCommitFailure(t *testing.T) {
	db := store.OpenTest(t)
	attempt := fallbackAttempt{s: &Service{db: db, now: time.Now}, key: "title", hash: strings.Repeat("a", 40)}
	ctx := context.WithValue(t.Context(), storageFallback{}, attempt)
	sent := 0
	submit := func() error {
		return SubmitStorageFallback(ctx, attempt.hash, "vpn", func() error {
			sent++
			return nil
		})
	}
	// Break the source lookup after the transaction and lock succeed.
	if _, err := db.Exec("ALTER TABLE libnup_submissions RENAME TO unavailable_submissions"); err != nil {
		t.Fatal(err)
	}
	if err := submit(); !errors.Is(err, core.ErrNotSubmitted) || errors.Is(err, core.ErrSubmissionUncertain) || sent != 0 {
		t.Fatal("failed reservation must allow a retry without a POST", sent, err)
	}
	if _, err := db.Exec("ALTER TABLE unavailable_submissions RENAME TO libnup_submissions"); err != nil {
		t.Fatal(err)
	}
	if err := submit(); err != nil || sent != 1 {
		t.Fatal("reservation did not recover", sent, err)
	}
}

func TestStorageFallbackRacesBook(t *testing.T) {
	db := store.OpenTest(t)
	ctx := t.Context()
	if _, err := db.Exec(`CREATE TABLE book_claims(source_key TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	svc := &Service{db: db, now: time.Now}
	svc.opts.HydranosBookInUse = func(ctx context.Context, tx *sql.Tx, source string) (bool, error) {
		var n int
		err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM book_claims WHERE source_key=?", source).Scan(&n)
		return n > 0, err
	}
	reserve := func(hash string) error {
		return svc.ReserveBookFallback(ctx, hash, func(tx *sql.Tx, source string) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO book_claims VALUES(?)", source)
			return err
		})
	}
	video := func(hash string) error {
		a := fallbackAttempt{s: svc, key: "video", hash: hash}
		return a.reserve(ctx, "vpn", "playback")
	}
	hash := strings.Repeat("a", 40)
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, f := range []func(string) error{reserve, video} {
		go func() { <-start; done <- f(hash) }()
	}
	close(start)
	a, b := <-done, <-done
	if (a == nil) == (b == nil) {
		t.Fatalf("want exactly one winner, got %v and %v", a, b)
	}
	// The losing node must still be blocked after reconnecting.
	if err := reserve(hash); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal("book retry ignored source", err)
	}
	if err := video(hash); !errors.Is(err, core.ErrDownloadQueued) && !errors.Is(err, core.ErrSubmissionUncertain) {
		t.Fatal("native retry ignored source", err)
	}
	other := strings.Repeat("b", 40)
	if _, err := db.Exec("INSERT INTO libnup_submissions(account,source_key) VALUES(?,?)", "account", libnupSourceKey("torrent", other, nil, "")); err != nil {
		t.Fatal(err)
	}
	if err := reserve(other); !errors.Is(err, core.ErrDownloadQueued) {
		t.Fatal("book ignored competing Libnup submission", err)
	}
}
