package tmdb_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/tmdb"
)

func TestPersonBiographyFallsBackToTheSameLanguageThenEnglish(t *testing.T) {
	bodies := map[string]string{
		"/person/1": `{"id":1,"biography":"Exacte."}`,
		"/person/2": `{"id":2,"biography":"","translations":{"translations":[{"iso_639_1":"en","data":{"biography":"English."}},{"iso_639_1":"fr","data":{"biography":"D'ailleurs."}}]}}`,
		"/person/3": `{"id":3,"biography":"","translations":{"translations":[{"iso_639_1":"de","data":{"biography":"Deutsch."}},{"iso_639_1":"en","data":{"biography":"English."}}]}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(bodies[r.URL.Path]))
	}))
	defer srv.Close()
	c := tmdb.NewFromConfig(config.Catalog{TMDBKey: "k", Language: "fr-CA"}, slog.Default(), tmdb.WithBaseURL(srv.URL))
	defer c.Close()
	for id, want := range map[int64]string{1: "Exacte.", 2: "D'ailleurs.", 3: "English."} {
		if p, err := c.PersonDetails(context.Background(), id); err != nil || p.Biography != want {
			t.Errorf("person %d: %+v %v, want %q", id, p, err, want)
		}
	}
}
