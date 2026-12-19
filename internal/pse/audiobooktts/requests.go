package audiobooktts

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/braedonsaunders/ether/internal/pse/audiobookpath"
)

type EbookTitle struct {
	Title  string `json:"title"`
	Author string `json:"author"`
}
type EbookRequest struct {
	EbookTitle
	ID       string `json:"id"`
	Status   string `json:"status"`
	Existing bool   `json:"existing,omitempty"`
}

var errUnconfirmed = errors.New("envoi non confirmé, actualisez vos demandes avant de réessayer")

func validInput(v string) bool {
	return v != "" && utf8.RuneCountInString(v) <= 200 && strings.IndexFunc(v, unicode.IsControl) < 0
}

// Search returns metadata only. A selection does not authorize submission.
func (s *Service) SearchEbooks(ctx context.Context, q string) ([]EbookTitle, error) {
	q = strings.TrimSpace(q)
	if !audiobookpath.Downloads() || !validInput(q) || utf8.RuneCountInString(q) < 2 {
		return nil, errors.New("recherche désactivée ou invalide")
	}
	c, err := s.ebookConnection(ctx)
	if err != nil {
		return nil, err
	}
	data, err := s.ebookCall(ctx, c, "/api/books/search?q="+url.QueryEscape(q)+"&maxResults=10", nil, 2<<20)
	if err != nil {
		return nil, err
	}
	var page struct {
		Results []struct {
			VolumeInfo struct {
				Title   string
				Authors []string
			}
		}
	}
	if json.Unmarshal(data, &page) != nil || page.Results == nil {
		return nil, errors.New("catalogue EbookRequest indisponible")
	}
	out := []EbookTitle{}
	for _, v := range page.Results {
		t := strings.TrimSpace(v.VolumeInfo.Title)
		a := strings.TrimSpace(strings.Join(v.VolumeInfo.Authors, ", "))
		if a == "Auteur inconnu" || !validInput(a) {
			a = ""
		}
		if validInput(t) {
			out = append(out, EbookTitle{Title: t, Author: a})
		}
		if len(out) == 10 {
			break
		}
	}
	return out, nil
}

type requestRow struct {
	ID                                      string `json:"_id"`
	Title, Author, Category, Format, Status string
}

func (r requestRow) public() EbookRequest {
	return EbookRequest{ID: r.ID, EbookTitle: EbookTitle{Title: r.Title, Author: r.Author}, Status: r.Status}
}

func (s *Service) requests(ctx context.Context, c EbookSettings) ([]EbookRequest, error) {
	data, err := s.ebookRead(ctx, c, "my-requests", 4<<20)
	if err != nil {
		return nil, err
	}
	var rows []requestRow
	if json.Unmarshal(data, &rows) != nil || rows == nil {
		return nil, errors.New("historique EbookRequest indisponible")
	}
	out := []EbookRequest{}
	for _, r := range rows {
		if requestID.MatchString(r.ID) && (r.Category == "" || r.Category == "ebook") && (r.Format == "" || strings.EqualFold(r.Format, "epub")) {
			out = append(out, r.public())
		}
	}
	return out, nil
}
func (s *Service) EbookRequests(ctx context.Context) ([]EbookRequest, error) {
	c, err := s.ebookConnection(ctx)
	if err != nil {
		return nil, err
	}
	return s.requests(ctx, c)
}

func sameText(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// Confirmation reads the local connection only. Never return the token or endpoint.
func (s *Service) EbookConfirmation(ctx context.Context) (string, error) {
	if !audiobookpath.Downloads() {
		return "", errors.New("demandes de téléchargement désactivées")
	}
	c, err := s.ebookConnection(ctx)
	if err != nil {
		return "", err
	}
	return c.revision, nil
}

// The caller serializes submissions. Never retry a write after an uncertain response.
func (s *Service) RequestEbook(ctx context.Context, b EbookTitle, revision string) (EbookRequest, error) {
	var zero EbookRequest
	if !audiobookpath.Downloads() {
		return zero, errors.New("demandes de téléchargement désactivées")
	}
	b.Title = strings.TrimSpace(b.Title)
	b.Author = strings.TrimSpace(b.Author)
	if !validInput(b.Title) || !validInput(b.Author) {
		return zero, errors.New("titre et auteur requis, 200 caractères maximum")
	}
	c, err := s.ebookConnection(ctx)
	if err != nil {
		return zero, err
	}
	if revision != c.revision {
		return zero, errors.New("connexion modifiée, confirmez à nouveau la demande")
	}
	prior, err := s.requests(ctx, c)
	if err != nil {
		return zero, err
	}
	for _, r := range prior {
		if r.Status != "canceled" && sameText(b.Title, r.Title) && sameText(b.Author, r.Author) {
			r.Existing = true
			return r, nil
		}
	}
	payload, _ := json.Marshal(map[string]string{"title": b.Title, "author": b.Author, "format": "epub", "category": "ebook"})
	if !audiobookpath.Downloads() {
		return zero, errors.New("demandes de téléchargement désactivées")
	}
	data, err := s.ebookCall(ctx, c, "/api/requests", payload, 1<<20)
	if err != nil {
		return zero, err
	}
	var row requestRow
	if json.Unmarshal(data, &row) != nil || !requestID.MatchString(row.ID) || row.Status == "" || !sameText(row.Title, b.Title) || !sameText(row.Author, b.Author) {
		return zero, errUnconfirmed
	}
	return row.public(), nil
}
