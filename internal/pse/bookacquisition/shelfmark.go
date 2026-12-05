package bookacquisition

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type shelfmark struct{}

func (shelfmark) test(ctx context.Context, s *Service, c Settings) error {
	// Also checks that the API key resolves to an admin account and that the
	// request workflow is enabled; /api/status alone cannot establish that.
	return s.call(ctx, c, http.MethodGet, "/api/requests?limit=1", nil, nil)
}
func (shelfmark) search(ctx context.Context, s *Service, c Settings, q string) ([]Book, error) {
	var response struct {
		Books []struct {
			Provider string   `json:"provider"`
			ID       string   `json:"provider_id"`
			Title    string   `json:"title"`
			Authors  []string `json:"authors"`
			Language string   `json:"language"`
		} `json:"books"`
	}
	err := s.call(ctx, c, http.MethodGet, "/api/metadata/search?content_type=audiobook&language=fr&limit=50&query="+url.QueryEscape(q), nil, &response)
	if err != nil {
		return nil, err
	}
	out := []Book{}
	for _, b := range response.Books {
		if b.Provider == "" || b.ID == "" || len(b.Authors) == 0 {
			continue
		}
		out = append(out, Book{ID: b.Provider + ":" + b.ID, Provider: b.Provider, Title: b.Title, Author: strings.Join(b.Authors, ", "), Language: b.Language})
	}
	return out, nil
}
func (shelfmark) submit(ctx context.Context, s *Service, c Settings, b Book) (string, error) {
	var response struct {
		ID int64 `json:"id"`
	}
	payload := map[string]any{
		"context":   map[string]string{"content_type": "audiobook", "request_level": "book"},
		"book_data": map[string]string{"title": b.Title, "author": b.Author, "provider": b.Provider, "provider_id": strings.TrimPrefix(b.ID, b.Provider+":"), "language": "fr", "content_type": "audiobook"},
	}
	err := s.call(ctx, c, http.MethodPost, "/api/requests", payload, &response)
	if err != nil {
		return "", err
	}
	if response.ID <= 0 {
		return "", errors.New("identifiant de demande Shelfmark absent")
	}
	return strconv.FormatInt(response.ID, 10), nil
}
func (shelfmark) statuses(ctx context.Context, s *Service, c Settings, ids []string) (map[string]string, error) {
	out := map[string]string{}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	if len(wanted) == 0 {
		return out, nil
	}
	for offset := 0; offset < 2000; offset += 100 {
		var rows []struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		}
		if err := s.call(ctx, c, http.MethodGet, "/api/requests?limit=100&offset="+strconv.Itoa(offset), nil, &rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			id := strconv.FormatInt(row.ID, 10)
			if wanted[id] {
				out[id] = row.Status
				delete(wanted, id)
			}
		}
		if len(wanted) == 0 {
			return out, nil
		}
		if len(rows) < 100 {
			for id := range wanted {
				out[id] = "not_found"
			}
			return out, nil
		}
	}
	return nil, errors.New("historique Shelfmark trop long ; consultez les demandes dans Shelfmark")
}
