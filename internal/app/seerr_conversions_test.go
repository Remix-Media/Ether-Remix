package app

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/pse/audiobooktts"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

type seerrPiperTransport func(*http.Request) (*http.Response, error)

func (f seerrPiperTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSeerrConversionLostPiperReply(t *testing.T) {
	a, s := audioFixture(t)
	ctx, c := t.Context(), requests.Load()
	const voice = "fr_FR-siwis-medium"
	worker := audiobooktts.Settings{Mode: "local", URL: "http://local-worker", Token: "test"}
	for _, initial := range []string{"acquiring", "waiting"} {
		t.Run(initial, func(t *testing.T) {
			dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", fmt.Sprintf(`{"mediaKind":"ebook","title":"Volume","authors":["Test"],"providerID":%q}`, initial))
			rows, err := s.AudioList(ctx, c, "review")
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows %d err %v", len(rows), err)
			}
			b := rows[0]
			revision := voice
			if initial == "waiting" {
				revision = "original/" + voice
			}
			if err = s.MoveAudio(ctx, c, b, initial, "source", revision); err != nil {
				t.Fatal(err)
			}
			b, err = s.AudioItem(ctx, c, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			var id, list string
			posts := 0
			transport := seerrPiperTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/local/reservations/") {
					return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
				}
				if r.Method == http.MethodDelete {
					if r.URL.Path == "/local/reservations/"+id {
						t.Fatal("retired an ambiguous upload")
					}
					return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
				}
				if r.URL.Scheme != "http" || r.URL.Host != "local-worker" || r.URL.Path != "/jobs" || r.Header.Get("Authorization") != "Bearer "+worker.Token {
					t.Fatal("unexpected target")
				}
				switch r.Method {
				case "POST":
					defer r.Body.Close()
					posts++
					id = r.Header.Get("X-Remix-Job-ID")
					current, err := s.AudioItem(ctx, c, b.ID)
					if err != nil || current.State != "uncertain" || len(id) != 32 || current.Revision != "piper/"+id+"/"+revision || current.Receipt != "source" {
						t.Fatal("missing durable intent", err)
					}
					if r.URL.Query().Get("engine") != "piper" || r.URL.Query().Get("voice") != voice || r.URL.Query().Get("remoteConsent") != "false" {
						t.Fatal("wrong engine")
					}
					return nil, io.ErrUnexpectedEOF
				case "GET":
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(list))}, nil
				}
				return nil, fmt.Errorf("unexpected method %s", r.Method)
			})
			a.startSeerrConversion(ctx, s, c, b, worker, transport, revision, []byte("epub"))
			// A stale poll cannot POST a second time.
			a.startSeerrConversion(ctx, s, c, b, worker, transport, revision, []byte("epub"))
			uncertain, err := s.AudioList(ctx, c, "uncertain")
			if err != nil || len(uncertain) != 1 || posts != 1 {
				t.Fatalf("pending=%d POST=%d err=%v", len(uncertain), posts, err)
			}
			list = fmt.Sprintf(`[{"id":"other","engine":"piper","voice":%q},{"id":%q,"engine":"piper","voice":"other"}]`, voice, id)
			a.reconcileSeerrJobs(ctx, c, s, uncertain, worker, transport, voice)
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "uncertain" {
				t.Fatal("attached another job", err)
			}
			list = fmt.Sprintf(`[{"id":%q,"engine":"piper","voice":%q}]`, id, voice)
			a.reconcileSeerrJobs(ctx, c, s, uncertain, worker, transport, "en_US-lessac-medium")
			row, err := s.AudioItem(ctx, c, b.ID)
			if err != nil || row.State != "conversion" || row.Revision != revision || row.Receipt != id || posts != 1 {
				t.Fatal(row.State, posts, err)
			}
		})
	}
}

func TestSeerrConversionRefusedPiperID(t *testing.T) {
	a, s := audioFixture(t)
	a.background.Close()
	ctx, c := t.Context(), requests.Load()
	const voice = "fr_FR-siwis-medium"
	worker := audiobooktts.Settings{Mode: "local", URL: "http://local-worker", Token: "test"}
	dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"ebook","title":"Volume","authors":["Test"]}`)
	rows, err := s.AudioList(ctx, c, "review")
	if err != nil || len(rows) != 1 {
		t.Fatal(err)
	}
	b := rows[0]
	if err = s.MoveAudio(ctx, c, b, "acquiring", "original", ""); err != nil {
		t.Fatal(err)
	}
	b.State, b.Receipt = "acquiring", "original"
	var stale []requests.Audio
	var id string
	transport := seerrPiperTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPut {
			return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
		}
		if r.Method == http.MethodDelete {
			t.Fatal("tried to retire a conflicting job")
		}
		if r.Method == "POST" {
			defer r.Body.Close()
			id = r.Header.Get("X-Remix-Job-ID")
			stale, err = s.AudioList(ctx, c, "uncertain")
			if err != nil || len(stale) != 1 {
				t.Fatal(err)
			}
			return &http.Response{StatusCode: 409, Body: http.NoBody}, nil
		}
		list := fmt.Sprintf(`[{"id":%q,"engine":"piper","voice":%q}]`, id, voice)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(list))}, nil
	})
	a.startSeerrConversion(ctx, s, c, b, worker, transport, voice, []byte("epub"))
	a.reconcileSeerrJobs(ctx, c, s, stale, worker, transport, voice)
	row, err := s.AudioItem(ctx, c, b.ID)
	if id == "" || err != nil || row.State != "uncertain" || row.Revision != voice || row.Receipt != "original" {
		t.Fatal("attached preexisting job", err)
	}
}

func TestSeerrConversionWorkerHTTPStatus(t *testing.T) {
	const voice = "fr_FR-siwis-medium"
	worker := audiobooktts.Settings{Mode: "local", URL: "http://local-worker", Token: "test"}
	for _, tt := range []struct {
		status  int
		initial string
		refused bool
	}{
		{400, "acquiring", true},
		{413, "waiting", true},
		{422, "waiting", true},
		{408, "waiting", false},
		{429, "acquiring", false},
		{500, "acquiring", false},
	} {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			a, s := audioFixture(t)
			a.background.Close()
			ctx, c := t.Context(), requests.Load()
			dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"ebook","title":"Volume","authors":["Test"]}`)
			rows, err := s.AudioList(ctx, c, "review")
			if err != nil || len(rows) != 1 {
				t.Fatal("missing review", err)
			}
			b := rows[0]
			revision := voice
			if tt.initial == "waiting" {
				revision = "original/" + voice
				b.Revision = revision
			}
			if err := s.MoveAudio(ctx, c, b, tt.initial, "source", b.Revision); err != nil {
				t.Fatal(err)
			}
			b.State, b.Receipt = tt.initial, "source"
			var id string
			posts := 0
			var retired []string
			transport := seerrPiperTransport(func(r *http.Request) (*http.Response, error) {
				switch r.Method {
				case http.MethodPut:
					return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
				case http.MethodDelete:
					retired = append(retired, strings.TrimPrefix(r.URL.Path, "/local/reservations/"))
					return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
				case http.MethodPost:
					r.Body.Close()
					posts++
					id = r.Header.Get("X-Remix-Job-ID")
					return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(`{"detail":"Unreadable EPUB"}`))}, nil
				case http.MethodGet:
					list := fmt.Sprintf(`[{"id":%q,"engine":"piper","voice":%q}]`, id, voice)
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(list))}, nil
				default:
					t.Fatal("unexpected method", r.Method)
					return nil, nil
				}
			})
			a.startSeerrConversion(ctx, s, c, b, worker, transport, revision, []byte("epub"))
			if tt.refused && (len(retired) != 1 || retired[0] != id) || !tt.refused && len(retired) != 0 {
				t.Fatal("incorrect retirement after worker response")
			}
			// A stale poll cannot submit the same EPUB again.
			retired = nil
			a.startSeerrConversion(ctx, s, c, b, worker, transport, revision, []byte("epub"))
			if len(retired) != 1 || retired[0] == id {
				t.Fatal("unused reservation not retired independently")
			}
			row, err := s.AudioItem(ctx, c, b.ID)
			if err != nil || posts != 1 || id == "" {
				t.Fatal("submission", posts, err)
			}
			if tt.refused {
				if row.State != "review" || row.Revision != "" || row.Receipt != "" {
					t.Fatalf("refusal stranded request in %s", row.State)
				}
				return
			}
			if row.State != "uncertain" || row.Receipt != b.Receipt || row.Revision != "piper/"+id+"/"+revision {
				t.Fatal("lost worker identity after ambiguous response", row.State)
			}
			a.reconcileSeerrJobs(ctx, c, s, []requests.Audio{row}, worker, transport, voice)
			row, err = s.AudioItem(ctx, c, b.ID)
			if err != nil || row.State != "conversion" || row.Receipt != id || posts != 1 {
				t.Fatal("unreconciled job", row.State, posts, err)
			}
		})
	}
}

func TestSeerrConversionRefusalWriteFailure(t *testing.T) {
	const voice = "fr_FR-siwis-medium"
	worker := audiobooktts.Settings{Mode: "local", URL: "http://local-worker", Token: "test"}
	for _, status := range []int{409, 422} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			a, s := audioFixture(t)
			a.background.Close()
			ctx, c := t.Context(), requests.Load()
			dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"ebook","title":"Volume","authors":["Test"]}`)
			rows, err := s.AudioList(ctx, c, "review")
			if err != nil || len(rows) != 1 {
				t.Fatal(err)
			}
			b := rows[0]
			if err := s.MoveAudio(ctx, c, b, "acquiring", "private-receipt", ""); err != nil {
				t.Fatal(err)
			}
			b.State, b.Receipt = "acquiring", "private-receipt"
			var id string
			transport := seerrPiperTransport(func(r *http.Request) (*http.Response, error) {
				switch r.Method {
				case http.MethodPost:
					r.Body.Close()
					id = r.Header.Get("X-Remix-Job-ID")
					return &http.Response{StatusCode: status, Body: http.NoBody}, nil
				case http.MethodGet:
					list := "[]"
					if status == 409 {
						list = fmt.Sprintf(`[{"id":%q,"engine":"piper","voice":%q}]`, id, voice)
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(list))}, nil
				}
				return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
			})
			allow := rejectSeerrWrite(t, a.db, "reject_refusal", "UPDATE", "pse_request_audio",
				"OLD.revision LIKE 'piper/%' AND (NEW.state='review' OR NEW.state='uncertain')")
			a.startSeerrConversion(ctx, s, c, b, worker, transport, voice, []byte("epub"))
			stale, err := s.AudioList(ctx, c, "uncertain")
			if err != nil || len(stale) != 1 || id == "" {
				t.Fatal("missing pending attempt", err)
			}
			a.restoreSeerrConversions(ctx, c, s)
			a.reconcileSeerrJobs(ctx, c, s, stale, worker, transport, voice)
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.Revision != stale[0].Revision {
				t.Fatal("overrode a refused job before restoring its receipt", row.State, err)
			}
			dir := filepath.Join(a.opts.DataDir, "seerr-conversions")
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 {
				t.Fatal("missing refusal receipt", err)
			}
			raw, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
			if err != nil || strings.Contains(string(raw), id) || strings.Contains(string(raw), b.Receipt) {
				t.Fatal("unsealed receipt", err)
			}
			allow()
			a.restoreSeerrConversions(ctx, c, s)
			a.reconcileSeerrJobs(ctx, c, s, stale, worker, transport, voice)
			row, err := s.AudioItem(ctx, c, b.ID)
			if err != nil || status == 409 && (row.State != "uncertain" || row.Revision != voice || row.Receipt != b.Receipt) ||
				status == 422 && (row.State != "review" || row.Revision != "" || row.Receipt != "") {
				t.Fatal("refusal not restored", row.State, err)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
				t.Fatal("stale receipt", err)
			}
		})
	}
}

func TestSeerrConversionInterruptedBeforeUpload(t *testing.T) {
	for _, tt := range []struct{ initial, refusal string }{
		{"waiting", ""},
		{"acquiring", ""},
		{"acquiring", "100 job limit; clean old jobs"},
		{"acquiring", "truncated"},
		{"waiting", "Storage limit reached; clean completed jobs or increase quota"},
	} {
		initial := tt.initial
		t.Run(initial+"/"+tt.refusal, func(t *testing.T) {
			a, s := audioFixture(t)
			ctx, c := t.Context(), requests.Load()
			const voice = "fr_FR-siwis-medium"
			worker := audiobooktts.Settings{Mode: "local", URL: "http://local-worker", Token: "test"}
			dispatchTestAudio(t, a, "bookorbit/api/v1/book-requests", `{"mediaKind":"ebook","title":"Volume","authors":["Test"]}`)
			rows, err := s.AudioList(ctx, c, "review")
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows %d err %v", len(rows), err)
			}
			b := rows[0]
			revision := voice
			if initial == "waiting" {
				revision = "original/" + voice
				b.Revision = revision
			} else {
				tx, err := a.db.BeginTx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				if err := s.ReserveTransfer(ctx, tx, c, b, "epub", "source"); err != nil || tx.Commit() != nil {
					t.Fatal("reserve direct file", err)
				}
				b.State, b.Receipt = "uncertain", "source"
			}
			if err := s.MoveAudio(ctx, c, b, initial, "source", b.Revision); err != nil {
				t.Fatal(err)
			}
			b.State, b.Receipt = initial, "source"
			var reservation string
			retireStatus := http.StatusConflict
			transport := seerrPiperTransport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer "+worker.Token || r.URL.Host != "local-worker" {
					t.Fatal("unexpected worker")
				}
				switch r.Method {
				case http.MethodPut:
					reservation = strings.TrimPrefix(r.URL.Path, "/local/reservations/")
					if len(reservation) != 32 {
						t.Fatal("invalid reservation")
					}
					return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
				case http.MethodPost:
					r.Body.Close()
					if r.Header.Get("X-Remix-Job-ID") != reservation {
						t.Fatal("unreserved upload")
					}
					if tt.refusal != "" {
						body := fmt.Sprintf(`{"detail":%q}`, tt.refusal)
						if tt.refusal == "truncated" {
							body = `{"detail":"100 job lim`
						}
						return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(body))}, nil
					}
					return nil, io.ErrUnexpectedEOF // nothing reached the worker
				case http.MethodGet:
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[]"))}, nil
				case http.MethodDelete:
					if reservation == "" || r.URL.Path != "/local/reservations/"+reservation {
						t.Fatal("wrong reservation")
					}
					return &http.Response{StatusCode: retireStatus, Body: http.NoBody}, nil
				}
				t.Fatal(r.Method)
				return nil, nil
			})
			a.startSeerrConversion(ctx, s, c, b, worker, transport, revision, []byte("epub"))
			pending, err := s.AudioList(ctx, c, "uncertain")
			if err != nil || len(pending) != 1 {
				t.Fatal("missing intent", err)
			}
			if initial == "acquiring" {
				var claim string
				if err := a.db.QueryRowContext(ctx, "SELECT epub FROM pse_request_audio WHERE id=?", b.ID).Scan(&claim); err != nil || claim != "direct/epub" {
					t.Fatal("direct file unprotected during reconciliation", err)
				}
			}
			// A deleted job or replaced worker also has an empty list.
			a.reconcileSeerrJobs(ctx, c, s, pending, worker, transport, voice)
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "uncertain" {
				t.Fatal("retried without proof", err)
			}
			retireStatus = http.StatusNoContent
			// A new voice may reconcile existing jobs, never resubmit a missing one.
			a.reconcileSeerrJobs(ctx, c, s, pending, worker, transport, "en_US-lessac-medium")
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "uncertain" {
				t.Fatal("resumed unconfirmed job with a different voice", err)
			}
			a.reconcileSeerrJobs(ctx, c, s, pending, worker, transport, voice)
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != initial || row.Receipt != b.Receipt || row.Revision != b.Revision {
				t.Fatal("original request not restored", err)
			}
			if initial == "waiting" {
				adminTestAudio(t, a, s, fmt.Sprintf(`{"id":%d,"action":"stop"}`, b.ID), 200)
				a.reconcileSeerrJobs(ctx, c, s, pending, worker, transport, voice)
				if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "cancelled" {
					t.Fatal("stale poll reactivated cancelled subscription", err)
				}
			}
		})
	}
}
