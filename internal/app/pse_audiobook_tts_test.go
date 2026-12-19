package app

import (
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAudiobookTTSRejectsViewer(t *testing.T) {
	a := setupTestApp(t, true)
	for _, path := range []string{"/audiobook-tts/local", "/audiobook-tts/settings", "/audiobook-tts/jobs", "/audiobook-tts/preview", "/audiobook-tts/ebookrequest/settings", "/audiobook-tts/ebookrequest/books", "/audiobook-tts/ebookrequest/jobs", "/audiobook-tts/ebookrequest/requests", "/audiobook-tts/ebookrequest/search", "/audiobook-tts/ebookrequest/confirmation"} {
		r := httptest.NewRequest("GET", path, nil)
		r = r.WithContext(core.WithCatalogViewer(r.Context(), &core.User{ID: 99}))
		w := httptest.NewRecorder()
		a.pseAudiobookTTSAPI(w, r)
		if w.Code != 403 {
			t.Fatalf("viewer accepted on %s: %d", path, w.Code)
		}
	}
}
func TestAudiobookTTSRoutesBounded(t *testing.T) {
	for _, path := range []string{"/../settings", "/jobs/../../secret", "/health?token=x", "/jobs/other/segments/0"} {
		if ttsRoute.MatchString(path) {
			t.Fatalf("unsafe path %s", path)
		}
	}
}

func TestEbookRequestAdminAndLocalOnly(t *testing.T) {
	a := setupTestAppOwner(t)
	var calls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-only" || r.URL.RequestURI() != "/api/requests/my-requests?status=completed" {
			t.Error("unexpected request")
			w.WriteHeader(403)
			return
		}
		io.WriteString(w, `[{"_id":"0123456789abcdef01234567","title":"Test","author":"Test","filePath":"books/test.epub","format":"epub","category":"ebook","status":"completed"}]`)
	}))
	defer remote.Close()
	call := func(method, path, data string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/audiobook-tts"+path, strings.NewReader(data))
		w := httptest.NewRecorder()
		a.pseAudiobookTTSAPI(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d, want %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	settings := call("PUT", "/ebookrequest/settings", fmt.Sprintf(`{"url":"%s","token":"test-only"}`, remote.URL), 200)
	if strings.Contains(settings, "test-only") || calls.Load() != 0 {
		t.Fatal("secret returned or eager API request")
	}
	a.ebookConfigMu.RLock()
	call("PUT", "/ebookrequest/settings", "{}", 409)
	a.ebookConfigMu.RUnlock()
	books := call("GET", "/ebookrequest/books", "", 200)
	if !strings.Contains(books, "0123456789abcdef01234567") || strings.Contains(books, "test.epub") {
		t.Fatal("missing or private fields")
	}
	const body = `{"id":"0123456789abcdef01234567","voice":"fr_FR-siwis-medium"}`
	call("POST", "/ebookrequest/jobs", body, 409)
	call("PUT", "/settings", fmt.Sprintf(`{"enabled":true,"mode":"external","url":"%s","token":"%s"}`, remote.URL, strings.Repeat("x", 40)), 200)
	call("POST", "/ebookrequest/jobs?remoteConsent=true", body, 409)
	if calls.Load() != 1 {
		t.Fatal("import sent a request despite unavailable local Piper")
	}
}
