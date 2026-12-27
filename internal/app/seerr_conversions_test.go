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
			reconcileSeerrJobs(ctx, c, s, uncertain, worker, transport, voice)
			row, err := s.AudioItem(ctx, c, b.ID)
			if err != nil || row.State != "conversion" || row.Revision != revision || row.Receipt != id || posts != 1 {
				t.Fatal(row.State, posts, err)
			}
		})
	}
}

func TestSeerrConversionRefusedPiperID(t *testing.T) {
	a, s := audioFixture(t)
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
