package requests

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestBookConversionIsApprovedButNotImported(t *testing.T) {
	// Piper accepted the job, but no exported book has been matched yet.
	item := (Audio{Kind: "ebook", State: "conversion", Receipt: "job-id"}).book()
	if id, ok := item["matchedBookId"]; !ok || id != nil || item["status"] != "approved" {
		t.Fatalf("unexpected BookOrbit status: %+v", item)
	}
}

func TestAudioAdapters(t *testing.T) {
	s, _ := fixture(t)
	h := s.Dispatch(nil)
	const dn = "droppedneedle/api/v3/"
	const bo = "bookorbit/api/v1/"
	const id = "25726f6a-9b48-4123-a782-7e12680ddaa1"
	const album = `{"musicbrainz_id":"` + id + `","album":"Album","artist":"Name"}`
	const book = `{"title":"Test","authors":["Author"],"providerKey":"openlibrary","providerId":"OL2W"}`
	key := "bok_" + strings.Repeat("X", 49)
	call := func(method, path, body, credential string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, DispatchPath+path, strings.NewReader(body))
		if strings.HasPrefix(path, bo) {
			r.Header.Set("Authorization", "Bearer "+credential)
		} else {
			r.Header.Set("X-Api-Key", credential)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	call("GET", bo+"auth/me", "", key, 404)
	opts := map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": "https://example.invalid", "PSE_REQUESTS_KEY": "sync", "PSE_REQUESTS_AUDIO_KEY": key}
	defer pseenv.Replace(opts)()
	c := Load()
	call("GET", dn+"version", "", "sync", 404)
	call("GET", bo+"auth/me", "", "sync", 404)
	call("GET", dn+"version", "", key, 200)
	call("GET", dn+"library/stats", "", key, 200)
	call("POST", bo+"book-requests/availability", "{}", key, 200)
	call("POST", bo+"books/query", "{}", key, 200)
	call("POST", bo+"book-requests", book, key, 400)
	call("POST", dn+"requests/albums", "{}", key, 400)
	call("POST", dn+"requests/albums", album, key, 200)
	call("POST", dn+"requests/albums", album, key, 200)
	if !strings.Contains(call("GET", dn+"requests/active", "", key, 200), id) {
		t.Fatal("missing album")
	}
	var pair struct {
		Ebook, Audiobook struct {
			Request struct {
				ID                int64
				MediaKind, Status string
			}
		}
	}
	data := call("POST", bo+"book-requests/pairs", book, key, 200)
	if json.Unmarshal([]byte(data), &pair) != nil || pair.Ebook.Request.ID == 0 || pair.Ebook.Request.ID == pair.Audiobook.Request.ID || pair.Ebook.Request.Status != "pending" || pair.Audiobook.Request.MediaKind != "audiobook" {
		t.Fatal("invalid pair")
	}
	if data != call("POST", bo+"book-requests/pairs", book, key, 200) {
		t.Fatal("replayed pair changed")
	}
	if list, err := s.AudioList(t.Context(), c, ""); err != nil || len(list) != 3 {
		t.Fatal("duplicate records", err)
	}
	path := bo + fmt.Sprintf("book-requests/%d", pair.Ebook.Request.ID)
	call("POST", path+"/cancel", "", key, 200)
	call("DELETE", dn+"requests/active/"+id, "", key, 200)
	if !strings.Contains(call("GET", path, "", key, 200), "cancelled") {
		t.Fatal("not cancelled")
	}
	if data == call("POST", bo+"book-requests/pairs", book, key, 200) {
		t.Fatal("cancelled receipt reused")
	}
	if list, err := s.AudioList(t.Context(), c, "review"); err != nil || len(list) != 2 {
		t.Fatal("incorrect active records")
	}
	opts["PSE_REQUESTS_URL"] = "https://other.invalid"
	defer pseenv.Replace(opts)()
	call("GET", bo+"auth/me", "", key, 404)
	if list, err := s.AudioList(t.Context(), Load(), ""); err != nil || len(list) != 0 {
		t.Fatal("cross-server history")
	}
}

func TestAudioReservation(t *testing.T) {
	s, _ := fixture(t)
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": "https://example.invalid", "PSE_REQUESTS_KEY": "sync", "PSE_REQUESTS_AUDIO_KEY": "bok_" + strings.Repeat("X", 49)})()
	ctx := t.Context()
	c := Load()
	var subscribers []Audio
	for _, source := range []string{"first", "second"} {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		item, err := acceptAudio(ctx, tx, c, Audio{Kind: "ebook", Title: "Test", Creator: "Name", Source: source})
		if err != nil || tx.Commit() != nil {
			t.Fatal("insert", err)
		}
		if s.MoveAudio(ctx, c, item, "uncertain", "", "") != nil || s.MoveAudio(ctx, c, item, "uncertain", "", "") == nil {
			t.Fatal("duplicate confirmation")
		}
		item.State = "uncertain"
		subscribers = append(subscribers, item)
	}
	start := make(chan struct{})
	done := make(chan error, len(subscribers))
	for _, item := range subscribers {
		go func() {
			<-start
			done <- s.MoveAudio(ctx, c, item, "waiting", "file", "account/voice")
		}()
	}
	close(start)
	for range subscribers {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	waiting, err := s.AudioList(ctx, c, "waiting")
	if err != nil || len(waiting) != 1 {
		t.Fatal("same file queued twice", err)
	}
	if s.MoveAudio(ctx, c, waiting[0], "cancelled", "", "") != nil || s.MoveAudio(ctx, c, waiting[0], "uncertain", "", "") == nil {
		t.Fatal("cancelled work started")
	}
	if review, err := s.AudioList(ctx, c, "review"); err != nil || len(review) != 1 || review[0].ID == waiting[0].ID {
		t.Fatal("cancelled subscription left a linked request", err)
	}
}

func TestAudioRefusedEbookReleasesSubscribers(t *testing.T) {
	s, _ := fixture(t)
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": "https://example.invalid", "PSE_REQUESTS_KEY": "sync", "PSE_REQUESTS_AUDIO_KEY": "bok_" + strings.Repeat("X", 49)})()
	ctx, c := t.Context(), Load()
	const revision = "account/voice"
	subscribe := func(source, file string) Audio {
		t.Helper()
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		a, err := acceptAudio(ctx, tx, c, Audio{Kind: "ebook", Title: "Test", Creator: "Name", Source: source})
		if err != nil || tx.Commit() != nil {
			t.Fatal("insert", err)
		}
		if err := s.MoveAudio(ctx, c, a, "waiting", file, revision); err != nil {
			t.Fatal(err)
		}
		a, err = s.AudioItem(ctx, c, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	owner, other := subscribe("first", "file"), subscribe("second", "file")
	accepted := subscribe("accepted", "another")
	if owner.State != "waiting" || other.State != "linked" || s.MoveAudio(ctx, c, accepted, "conversion", "job", revision) != nil {
		t.Fatal("unexpected initial subscriptions")
	}
	original := owner
	pending := "piper/" + strings.Repeat("a", 32) + "/" + revision
	if err := s.MoveAudio(ctx, c, owner, "uncertain", owner.Receipt, pending); err != nil {
		t.Fatal(err)
	}
	owner.State, owner.Revision = "uncertain", pending
	// A stale poll must roll back the entire change, including the linked row.
	stale := owner
	stale.Revision = "piper/" + strings.Repeat("b", 32) + "/" + revision
	if err := s.MoveAudio(ctx, c, stale, "review", "", ""); err == nil {
		t.Fatal("stale refusal accepted")
	}
	if row, err := s.AudioItem(ctx, c, other.ID); err != nil || row.State != "linked" {
		t.Fatal("stale refusal detached a live subscriber", err)
	}
	if err := s.MoveAudio(ctx, c, owner, "review", "", ""); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Audio{owner, other} {
		row, err := s.AudioItem(ctx, c, a.ID)
		if err != nil || row.State != "review" || row.Revision != "" || row.Receipt != "" {
			t.Errorf("refused subscription: state=%s err=%v", row.State, err)
		}
	}
	if got := subscribe("third", "file"); got.State != "waiting" {
		t.Errorf("refused file still claimed: %s", got.State)
	}
	retry := subscribe("first", "replacement")
	if retry.State != "waiting" {
		t.Fatal("cannot select a corrected source", retry.State)
	}
	linked := subscribe("new subscriber", "replacement")
	if linked.State != "linked" || s.MoveAudio(ctx, c, original, "cancelled", "", "") == nil {
		t.Fatal("stale stop cancelled the corrected subscription")
	}
	oldVoice := retry
	oldVoice.Revision = "account/previous"
	if s.MoveAudio(ctx, c, oldVoice, "cancelled", "", "") == nil {
		t.Fatal("stale stop cancelled the corrected voice")
	}
	if row, err := s.AudioItem(ctx, c, linked.ID); err != nil || row.State != "linked" {
		t.Fatal("stale stop detached a current subscriber", err)
	}
	retry.Receipt = "file"
	if err := s.MoveAudio(ctx, c, retry, "uncertain", retry.Receipt, pending); err == nil {
		t.Fatal("stale upload displaced the corrected source")
	}
	if got := subscribe("another subscriber", "another"); got.State != "linked" {
		t.Errorf("accepted conversion lost its subscription: %s", got.State)
	}
}

func TestAudioStaleEbookPollPreservesReplacement(t *testing.T) {
	s, _ := fixture(t)
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": "https://example.invalid", "PSE_REQUESTS_KEY": "sync", "PSE_REQUESTS_AUDIO_KEY": "bok_" + strings.Repeat("X", 49)})()
	ctx, c := t.Context(), Load()
	acquire := func(source string) Audio {
		t.Helper()
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		a, err := acceptAudio(ctx, tx, c, Audio{Kind: "ebook", Title: "Test", Creator: "Name", Source: "book"})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ReserveTransfer(ctx, tx, c, a, source, "pending-"+source); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		a.State, a.Receipt = "uncertain", "pending-"+source
		if err := s.MoveAudio(ctx, c, a, "acquiring", source, ""); err != nil {
			t.Fatal(err)
		}
		a.State, a.Receipt = "acquiring", source
		return a
	}
	old := acquire("first")
	pending := "piper/" + strings.Repeat("a", 32) + "/voice"
	if err := s.MoveAudio(ctx, c, old, "uncertain", old.Receipt, pending); err != nil {
		t.Fatal(err)
	}
	refused := old
	refused.State, refused.Revision = "uncertain", pending
	if err := s.MoveAudio(ctx, c, refused, "review", "", ""); err != nil {
		t.Fatal(err)
	}
	current := acquire("replacement")
	// A second poll started before the refusal and only now reports its error.
	if current.ID != old.ID || s.MoveAudio(ctx, c, old, "uncertain", old.Receipt, "") == nil {
		t.Fatal("stale poll overwrote the new receipt")
	}
	if row, err := s.AudioItem(ctx, c, current.ID); err != nil || row != current {
		t.Fatal("replacement changed", err)
	}
	if err := s.MoveAudio(ctx, c, current, "uncertain", current.Receipt, ""); err != nil {
		t.Fatal("current poll was rejected", err)
	}
}
