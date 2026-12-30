package requests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func watchlistTestClient(transport round) Client {
	return Client{
		Config: Config{Base: "https://192.0.2.1", Key: "fixture"},
		HTTP:   &http.Client{Transport: transport},
	}
}

func watchlistFirstPage() map[string]any {
	rows := []map[string]any{
		{"source": "local", "id": 3, "mediaType": "movie", "tmdbId": 81},
		{"source": "local", "id": 4, "mediaType": "tv", "tmdbId": 81},
		{"mediaType": "music", "tmdbId": nil},
		{"mediaType": "comic"},
		{"mediaType": "magazine"},
	}
	for len(rows) < 20 {
		rows = append(rows, map[string]any{"mediaType": "book", "id": len(rows) + 1})
	}
	return map[string]any{"page": 1, "totalPages": 2, "totalResults": 22, "results": rows}
}

func TestWatchlistPages(t *testing.T) {
	calls := 0
	client := watchlistTestClient(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.RequestURI() != fmt.Sprintf("/api/v1/user/8/watchlist?page=%d", calls) ||
			r.Header.Get("X-Api-Key") != "fixture" || r.Header.Get("X-API-User") != "" {
			t.Fatal("unexpected watchlist request", r.URL)
		}
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("missing deadline")
		}
		if calls == 1 {
			return response(200, watchlistFirstPage()), nil
		}
		return response(200, map[string]any{
			"page": 2, "totalPages": 2, "totalResults": 22,
			"results": []map[string]any{
				{"source": "plex", "mediaType": "movie", "tmdbId": 81},
				{"source": "plex", "mediaType": "tv", "tmdbId": 5},
			},
		}), nil
	})
	keys, err := client.Watchlist(t.Context(), 8)
	want := []core.RatingKey{core.MovieKey(81), core.ShowKey(81), core.ShowKey(5)}
	if err != nil || calls != 2 || !slices.Equal(keys, want) {
		t.Fatal(keys, calls, err)
	}
}

func TestWatchlistEmpty(t *testing.T) {
	client := watchlistTestClient(func(*http.Request) (*http.Response, error) {
		return response(200, map[string]any{"page": 1, "totalPages": 1, "totalResults": 0, "results": []any{}}), nil
	})
	if keys, err := client.Watchlist(t.Context(), 8); err != nil || len(keys) != 0 {
		t.Fatal(keys, err)
	}
}

func TestWatchlistInvalidPage(t *testing.T) {
	for name, body := range map[string]string{
		"missing count":    `{"page":1,"totalPages":1,"results":[]}`,
		"missing results":  `{"page":1,"totalPages":1,"totalResults":0}`,
		"null results":     `{"page":1,"totalPages":1,"totalResults":0,"results":null}`,
		"negative count":   `{"page":1,"totalPages":1,"totalResults":-1,"results":[]}`,
		"wrong page count": `{"page":1,"totalPages":2,"totalResults":0,"results":[]}`,
		"extra items":      `{"page":1,"totalPages":1,"totalResults":0,"results":[{"mediaType":"book"}]}`,
		"missing type":     `{"page":1,"totalPages":1,"totalResults":1,"results":[{"tmdbId":91}]}`,
		"local row id":     `{"page":1,"totalPages":1,"totalResults":1,"results":[{"mediaType":"movie","id":91}]}`,
		"invalid TV id":    `{"page":1,"totalPages":1,"totalResults":1,"results":[{"mediaType":"tv","tmdbId":-1}]}`,
		"excessive TMDB":   `{"page":1,"totalPages":1,"totalResults":1,"results":[{"mediaType":"tv","tmdbId":1000000000}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			client := watchlistTestClient(func(*http.Request) (*http.Response, error) {
				return response(200, json.RawMessage(body)), nil
			})
			if keys, err := client.Watchlist(t.Context(), 8); !errors.Is(err, invalid) || keys != nil {
				t.Fatal(keys, err)
			}
		})
	}
}

func TestWatchlistPageLimit(t *testing.T) {
	calls := 0
	client := watchlistTestClient(func(*http.Request) (*http.Response, error) {
		calls++
		page := watchlistFirstPage()
		page["totalPages"], page["totalResults"] = 501, 10_001
		return response(200, page), nil
	})
	if keys, err := client.Watchlist(t.Context(), 8); !errors.Is(err, invalid) || keys != nil || calls != 1 {
		t.Fatal(keys, err, calls)
	}
}

func TestWatchlistEntirelyFiltered(t *testing.T) {
	client := watchlistTestClient(func(*http.Request) (*http.Response, error) {
		return response(200, map[string]any{"page": 1, "totalPages": 1, "totalResults": 1, "results": []any{}}), nil
	})
	if keys, err := client.Watchlist(t.Context(), 8); !errors.Is(err, errWatchlistIncomplete) || keys != nil {
		t.Fatal(keys, err)
	}
}

func TestWatchlistNoPartialResults(t *testing.T) {
	lastPage := func(total int) *http.Response {
		return response(200, map[string]any{
			"page": 2, "totalPages": 2, "totalResults": total,
			"results": []map[string]string{{"mediaType": "book"}},
		})
	}
	for name, tc := range map[string]struct {
		second *http.Response
		want   error
	}{
		"repeated page": {response(200, watchlistFirstPage()), invalid},
		"changed total": {lastPage(21), invalid},
		"filtered":      {lastPage(22), errWatchlistIncomplete},
		"rate limited":  {response(429, nil), Failure{Code: 429}},
		"forbidden":     {response(403, nil), Failure{Code: 403}},
	} {
		t.Run(name, func(t *testing.T) {
			client := watchlistTestClient(func(r *http.Request) (*http.Response, error) {
				if r.URL.Query().Get("page") == "1" {
					return response(200, watchlistFirstPage()), nil
				}
				return tc.second, nil
			})
			keys, err := client.Watchlist(t.Context(), 8)
			if !errors.Is(err, tc.want) || keys != nil {
				t.Fatal(keys, err)
			}
		})
	}
}

func TestWatchlistRejectsInvalidUserAndCancellation(t *testing.T) {
	client := watchlistTestClient(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected call")
		return nil, nil
	})
	for _, id := range []int{0, -1, 1_000_000_001} {
		if _, err := client.Watchlist(t.Context(), id); !errors.Is(err, invalid) {
			t.Fatal(id, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.Watchlist(ctx, 8); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
