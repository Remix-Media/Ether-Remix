package tmdb

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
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

func TestFrenchDetailsSeedArtworkVariants(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/movie/1" && r.URL.Path != "/tv/2" {
			t.Errorf("unexpected request %s", r.URL)
		}
		fmt.Fprint(w, `{"images":{"logos":[{"file_path":"/fr.png","iso_639_1":"fr"}]}}`)
	}))
	defer srv.Close()
	c := testClient(t, srv, "key")
	c.UpdateConfig(config.Catalog{TMDBKey: "key", Language: "fr-FR"})
	if _, err := c.MovieDetails(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := c.TVDetails(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	for _, title := range []core.Title{
		{Type: core.TypeMovie, IDs: core.IDs{TMDB: 1}, Language: "ja"},
		{Type: core.TypeShow, IDs: core.IDs{TMDB: 2}, Language: "fr"},
	} {
		if images, ok := c.CachedArtworkVariants(&title, "fr-FR"); !ok || len(images.Logos) != 1 || images.Logos[0].FilePath != "/fr.png" {
			t.Errorf("%s: missing seeded French logo", title.Type)
		}
		if _, ok := c.CachedArtworkVariants(&title, "de-DE"); ok {
			t.Errorf("%s: French entry used for a German viewer", title.Type)
		}
	}
}
