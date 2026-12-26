package requests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestRequesterOptionsAndMusic(t *testing.T) {
	s, _ := fixture(t)
	defer pseenv.Replace(map[string]string{"PSE_REQUESTS_ON": "on", "PSE_REQUESTS_URL": "https://192.0.2.1", "PSE_REQUESTS_KEY": "fixture", "PSE_REQUESTS_AUDIO_KEY": "bok_" + strings.Repeat("X", 49)})()
	c := Load()
	second := 4
	const group = "25726f6a-9b48-4123-a782-7e12680ddaa1"
	item := Audio{Kind: "music", Source: group + "/"}
	s.http = &http.Client{Transport: round(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/user") {
			return response(200, map[string]any{"results": []any{map[string]any{"id": 4, "displayName": "Mika", "email": "private@example.invalid"}, map[string]any{"id": 7, "displayName": "secret@example.invalid"}, map[string]any{"id": 9, "disabled": true}}, "pageInfo": map[string]int{"results": 3}}), nil
		}
		if r.URL.Query().Get("mediaType") != "music" {
			t.Fatal("missing music filter")
		}
		id, owner := 1, 4
		if r.URL.Query().Get("skip") == "1" {
			id, owner = 2, second
		}
		row := map[string]any{"type": "music", "status": 2, "id": id, "requestedBy": map[string]any{"id": owner, "displayName": "Mika"}, "media": map[string]string{"mbId": group}}
		return response(200, map[string]any{"results": []any{row}, "pageInfo": map[string]int{"results": 2}}), nil
	})}
	w := httptest.NewRecorder()
	s.Admin(w, httptest.NewRequest("GET", "/requests?requesters", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), fmt.Sprintf(`"id":4,"server":"%s","name":"Mika"`, c.dispatchScope())) || strings.Contains(w.Body.String(), "@") || strings.Contains(w.Body.String(), `"id":9`) {
		t.Fatal(w.Body.String())
	}
	if label := s.AlbumRequester(t.Context(), c, item); label != "Mika #4" {
		t.Fatal(label)
	}
	second = 7
	if s.AlbumRequester(t.Context(), c, item) != "" {
		t.Fatal("ambiguous requester")
	}
}
