package catalog_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFirstPersonReadCarriesTheBiography(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/combined_credits") {
			_, _ = w.Write([]byte(`{"cast":[],"crew":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":7,"name":"Person","biography":"A life."}`))
	}))
	defer srv.Close()
	c := newTestCatalog(t, srv)
	if got := c.PersonMetadata(context.Background(), 8, true); got.Biography != "" {
		t.Fatalf("a prefetch asked the provider: %+v", got)
	}
	if got := c.PersonMetadata(context.Background(), 7, false); got.Biography != "A life." {
		t.Fatalf("first read %+v", got)
	}
}
