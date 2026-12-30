package tmdb

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
)

// TMDB returns only the request's language unless told otherwise.
func TestDetailsAskForLogosBeyondTheCatalogueLanguage(t *testing.T) {
	for language, want := range map[string]string{"fr-FR": "fr,null,en", "en-US": "en,null"} {
		var got []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = append(got, r.URL.Query().Get("include_image_language"))
			fmt.Fprint(w, `{"id":1}`)
		}))
		c := testClient(t, srv, "key")
		c.UpdateConfig(config.Catalog{TMDBKey: "key", Language: language})
		if _, err := c.TVDetails(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
		if _, err := c.MovieDetails(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
		// The fresh reads fill the same cache, so they must ask the same question.
		if _, err := c.TVDetailsFresh(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
		if _, err := c.MovieDetailsFresh(context.Background(), 1); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if len(got) != 4 {
			t.Fatalf("%s: %d requests, want 4", language, len(got))
		}
		for _, langs := range got {
			if langs != want {
				t.Errorf("%s: asked for %q, want %q each time", language, got, want)
				break
			}
		}
	}
}
