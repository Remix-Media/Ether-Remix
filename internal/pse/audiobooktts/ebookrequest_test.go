package audiobooktts

import (
	"encoding/json"
	"fmt"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestEbookRequest(t *testing.T) {
	cfg, err := config.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{DB: store.OpenTest(t), Sealer: cfg}
	const id = "0123456789abcdef01234567"
	const token = "test-only-credential"
	var downloads, mode atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.Method != "GET" {
			t.Error("wrong credentials or method")
		}
		switch r.URL.RequestURI() {
		case "/api/requests/my-requests?status=completed":
			fmt.Fprintf(w, `[{"_id":"%s","title":"Livre","author":"Auteur","filePath":"/private/test.EPUB","format":"epub","category":"ebook","status":"completed"},{"_id":"aaaaaaaaaaaaaaaaaaaaaaaa","title":"PDF","filePath":"file.pdf","status":"completed"},{"_id":"bbbbbbbbbbbbbbbbbbbbbbbb","title":"Pending","filePath":"file.epub","status":"pending"}]`, id)
		case "/api/requests/download/" + id:
			downloads.Add(1)
			switch mode.Load() {
			case 1:
				http.Redirect(w, r, "/other", 302)
			case 2:
				fmt.Fprint(w, "invalid")
			case 3:
				w.Header().Set("Content-Length", "30000000")
			default:
				fmt.Fprint(w, "PK\x03\x04test")
			}
		default:
			t.Error("unexpected request")
			w.WriteHeader(403)
		}
	}))
	defer server.Close()
	ctx := t.Context()
	if err = s.SaveEbook(ctx, EbookSettings{URL: server.URL, Token: token}); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveEbook(ctx, EbookSettings{URL: server.URL + "/other"}); err == nil {
		t.Fatal("secret reused on endpoint change")
	}
	c, err := s.EbookSettings(ctx)
	if err != nil || !c.HasToken || c.Token != "" {
		t.Fatal("credentials")
	}
	var raw string
	if s.DB.QueryRow("SELECT secret FROM pse_ebookrequest").Scan(&raw) != nil || strings.Contains(raw, token) {
		t.Fatal("unsealed secret")
	}
	books, err := s.CompletedEPUBs(ctx)
	b, _ := json.Marshal(books)
	if err != nil || len(books) != 1 || books[0].ID != id || strings.Contains(string(b), "private") {
		t.Fatalf("books: %v", err)
	}
	if err = s.SaveEbook(ctx, EbookSettings{URL: "http://books.example.org", Token: token}); err == nil {
		t.Fatal("plaintext accepted")
	}
	if _, err = s.DownloadEPUB(ctx, id, "stale"); err == nil {
		t.Fatal("stale selection accepted")
	}
	restore := pseenv.Replace(map[string]string{"PSE_AUDIOBOOK_DOWNLOADS": "off"})
	_, err = s.DownloadEPUB(ctx, id, books[0].Revision)
	restore()
	if err == nil {
		t.Fatal("disabled download")
	}
	for _, bad := range []string{"../other", "aaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbb"} {
		if _, err = s.DownloadEPUB(ctx, bad, books[0].Revision); err == nil {
			t.Error("unexpected download")
		}
	}
	if downloads.Load() != 0 {
		t.Fatal("downloaded before selection")
	}
	if data, err := s.DownloadEPUB(ctx, id, books[0].Revision); err != nil || len(data) != 8 {
		t.Fatalf("download: %v", err)
	}
	for i := int32(1); i <= 3; i++ {
		mode.Store(i)
		if _, err = s.DownloadEPUB(ctx, id, books[0].Revision); err == nil {
			t.Error("invalid download accepted")
		}
	}
	if err = s.SaveEbook(ctx, EbookSettings{}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CompletedEPUBs(ctx); err == nil {
		t.Fatal("still connected")
	}
}
