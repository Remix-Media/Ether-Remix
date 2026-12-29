package app

import (
	"fmt"
	"io"
	"net/http"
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
			reconcileSeerrJobs(ctx, c, s, uncertain, worker, transport, voice)
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "uncertain" {
				t.Fatal("attached another job", err)
			}
			list = fmt.Sprintf(`[{"id":%q,"engine":"piper","voice":%q}]`, id, voice)
			reconcileSeerrJobs(ctx, c, s, uncertain, worker, transport, "en_US-lessac-medium")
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
	reconcileSeerrJobs(ctx, c, s, stale, worker, transport, voice)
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
			transport := seerrPiperTransport(func(r *http.Request) (*http.Response, error) {
				switch r.Method {
				case http.MethodPut:
					return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
				case http.MethodPost:
					r.Body.Close()
					posts++
					id = r.Header.Get("X-Remix-Job-ID")
					return &http.Response{StatusCode: tt.status, Body: http.NoBody}, nil
				case http.MethodGet:
					list := fmt.Sprintf(`[{"id":%q,"engine":"piper","voice":%q}]`, id, voice)
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(list))}, nil
				default:
					t.Fatal("unexpected method", r.Method)
					return nil, nil
				}
			})
			a.startSeerrConversion(ctx, s, c, b, worker, transport, revision, []byte("epub"))
			// A stale poll cannot submit the same EPUB again.
			a.startSeerrConversion(ctx, s, c, b, worker, transport, revision, []byte("epub"))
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
			reconcileSeerrJobs(ctx, c, s, []requests.Audio{row}, worker, transport, voice)
			row, err = s.AudioItem(ctx, c, b.ID)
			if err != nil || row.State != "conversion" || row.Receipt != id || posts != 1 {
				t.Fatal("unreconciled job", row.State, posts, err)
			}
		})
	}
}

func TestSeerrConversionInterruptedBeforeUpload(t *testing.T) {
	for _, tt := range []struct{ initial, refusal string }{
		{"waiting", ""},
		{"acquiring", ""},
		{"acquiring", "100 job limit; clean old jobs"},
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
			// A deleted job or replaced worker also has an empty list.
			reconcileSeerrJobs(ctx, c, s, pending, worker, transport, voice)
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "uncertain" {
				t.Fatal("retried without proof", err)
			}
			retireStatus = http.StatusNoContent
			// A new voice may reconcile existing jobs, never resubmit a missing one.
			reconcileSeerrJobs(ctx, c, s, pending, worker, transport, "en_US-lessac-medium")
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "uncertain" {
				t.Fatal("resumed unconfirmed job with a different voice", err)
			}
			reconcileSeerrJobs(ctx, c, s, pending, worker, transport, voice)
			if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != initial || row.Receipt != b.Receipt || row.Revision != b.Revision {
				t.Fatal("original request not restored", err)
			}
			if initial == "waiting" {
				adminTestAudio(t, a, s, fmt.Sprintf(`{"id":%d,"action":"stop"}`, b.ID), 200)
				reconcileSeerrJobs(ctx, c, s, pending, worker, transport, voice)
				if row, err := s.AudioItem(ctx, c, b.ID); err != nil || row.State != "cancelled" {
					t.Fatal("stale poll reactivated cancelled subscription", err)
				}
			}
		})
	}
}
