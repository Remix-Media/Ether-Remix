package bookacquisition

import (
	"context"
	"net/http"
	"net/url"
	"sync"
)

type readMeABook struct{}

func (readMeABook) test(ctx context.Context, s *Service, c Settings) error {
	return s.call(ctx, c, http.MethodGet, "/api/auth/me", nil, nil)
}
func (readMeABook) search(ctx context.Context, s *Service, c Settings, q string) ([]Book, error) {
	var response struct {
		Results []struct {
			ASIN     string `json:"asin"`
			Title    string `json:"title"`
			Author   string `json:"author"`
			Narrator string `json:"narrator"`
			Language string `json:"language"`
		} `json:"results"`
	}
	if err := s.call(ctx, c, http.MethodGet, "/api/audiobooks/search?q="+url.QueryEscape(q)+"&page=1", nil, &response); err != nil {
		return nil, err
	}
	out := []Book{}
	for _, r := range response.Results {
		out = append(out, Book{ID: r.ASIN, Title: r.Title, Author: r.Author, Narrator: r.Narrator, Language: r.Language})
	}
	return out, nil
}
func (readMeABook) submit(ctx context.Context, s *Service, c Settings, b Book) (string, error) {
	var response struct {
		Request struct {
			ID string `json:"id"`
		} `json:"request"`
	}
	err := s.call(ctx, c, http.MethodPost, "/api/requests", map[string]any{"audiobook": map[string]any{"asin": b.ID, "title": b.Title, "author": b.Author, "narrator": b.Narrator}}, &response)
	return response.Request.ID, err
}
func (readMeABook) statuses(ctx context.Context, s *Service, c Settings, ids []string) (map[string]string, error) {
	out := map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	sem := make(chan struct{}, 4)
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				firstErr = ctx.Err()
				mu.Unlock()
				return
			}
			var response struct {
				Request struct {
					ID     string `json:"id"`
					Status string `json:"status"`
				} `json:"request"`
			}
			err := s.call(ctx, c, http.MethodGet, "/api/requests/"+url.PathEscape(id), nil, &response)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				firstErr = err
				return
			}
			if response.Request.ID == id {
				out[id] = response.Request.Status
			}
		}()
	}
	wg.Wait()
	return out, firstErr
}
