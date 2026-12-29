package audiobooktts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/pse/audiobookpath"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_ebookrequest", 1, `CREATE TABLE pse_ebookrequest(id INTEGER PRIMARY KEY,url TEXT NOT NULL,secret TEXT NOT NULL);`)
}

// MaxEPUBBytes matches MAX_UPLOAD in the bundled Piper worker.
const MaxEPUBBytes = 25 << 20

// The connection is independent of the TTS worker and the audiobook request service.
type EbookSettings struct {
	revision string
	URL      string `json:"url"`
	Token    string `json:"token,omitempty"`
	HasToken bool   `json:"hasToken"`
}
type EPUB struct {
	Revision string `json:"revision"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
}

var requestID = regexp.MustCompile("^[0-9a-f]{24}$")

func (s *Service) EbookSettings(ctx context.Context) (EbookSettings, error) {
	var c EbookSettings
	err := s.DB.QueryRowContext(ctx, "SELECT url FROM pse_ebookrequest WHERE id=1").Scan(&c.URL)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	c.HasToken = err == nil
	return c, err
}

func validateEbookURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("URL EbookRequest invalide")
	}
	if u.Scheme != "https" && !net.ParseIP(u.Hostname()).IsLoopback() {
		return errors.New("HTTPS requis pour EbookRequest hors boucle locale")
	}
	return nil
}
func (s *Service) SaveEbook(ctx context.Context, c EbookSettings) error {
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" && c.Token == "" {
		_, err := s.DB.ExecContext(ctx, "DELETE FROM pse_ebookrequest WHERE id=1")
		return err
	}
	if err := validateEbookURL(c.URL); err != nil {
		return err
	}
	if c.Token == "" {
		old, err := s.EbookSettings(ctx)
		if err != nil || old.URL != c.URL || !old.HasToken {
			return errors.New("jeton personnel requis pour cette instance")
		}
		return nil
	}
	sealed, err := s.Sealer.Seal("pse.ebookrequest:"+c.URL, []byte(c.Token))
	if err != nil {
		return errors.New("enregistrement du jeton impossible")
	}
	_, err = s.DB.ExecContext(ctx, "INSERT INTO pse_ebookrequest(id,url,secret) VALUES(1,?,?) ON CONFLICT(id) DO UPDATE SET url=excluded.url,secret=excluded.secret", c.URL, sealed)
	return err
}

func (s *Service) ebookConnection(ctx context.Context) (EbookSettings, error) {
	var c EbookSettings
	var secret string
	if err := s.DB.QueryRowContext(ctx, "SELECT url,secret FROM pse_ebookrequest WHERE id=1").Scan(&c.URL, &secret); err != nil {
		return c, errors.New("configurez EbookRequest dans Sources > Livres audio")
	}
	if err := validateEbookURL(c.URL); err != nil {
		return c, err
	}
	c.revision = fmt.Sprintf("%x", sha256.Sum256([]byte(c.URL+"\x00"+secret)))
	raw, err := s.Sealer.Unseal("pse.ebookrequest:"+c.URL, secret)
	if err != nil || len(raw) == 0 {
		return c, errors.New("jeton EbookRequest indisponible")
	}
	c.Token = string(raw)
	return c, nil
}

func (s *Service) ebookRead(ctx context.Context, c EbookSettings, path string, max int64) ([]byte, error) {
	return s.ebookCall(ctx, c, "/api/requests/"+path, nil, max)
}

func (s *Service) ebookCall(ctx context.Context, c EbookSettings, path string, payload []byte, max int64) ([]byte, error) {
	method := http.MethodGet
	if payload != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("URL EbookRequest invalide")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{}
	if s.HTTP != nil {
		client = *s.HTTP
	}
	client.Timeout = 30 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		if payload != nil {
			return nil, errUnconfirmed
		}
		return nil, errors.New("EbookRequest inaccessible")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("limite EbookRequest atteinte")
	}
	if payload != nil && resp.StatusCode >= 500 {
		return nil, errUnconfirmed
	}
	if resp.StatusCode != http.StatusOK && !(payload != nil && resp.StatusCode == http.StatusCreated) {
		return nil, errors.New("accès EbookRequest refusé ou fichier indisponible")
	}
	if resp.ContentLength > max {
		if payload != nil {
			return nil, errUnconfirmed
		}
		return nil, errors.New("réponse EbookRequest trop volumineuse")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil || int64(len(data)) > max {
		if payload != nil {
			return nil, errUnconfirmed
		}
		return nil, errors.New("réponse EbookRequest trop volumineuse ou illisible")
	}
	return data, nil
}

func (s *Service) completed(ctx context.Context, c EbookSettings) ([]EPUB, error) {
	data, err := s.ebookRead(ctx, c, "my-requests?status=completed", 4<<20)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID                                                string `json:"_id"`
		Title, Author, Status, FilePath, Format, Category string
	}
	if json.Unmarshal(data, &rows) != nil {
		return nil, errors.New("liste EbookRequest invalide")
	}
	out := []EPUB{}
	for _, r := range rows {
		if r.Status == "completed" && requestID.MatchString(r.ID) && r.Title != "" && (r.Category == "" || r.Category == "ebook") && (r.Format == "" || strings.EqualFold(r.Format, "epub")) && strings.HasSuffix(strings.ToLower(r.FilePath), ".epub") {
			out = append(out, EPUB{Revision: c.revision, ID: r.ID, Title: r.Title, Author: r.Author})
		}
	}
	return out, nil
}

func (s *Service) CompletedEPUBs(ctx context.Context) ([]EPUB, error) {
	c, err := s.ebookConnection(ctx)
	if err != nil {
		return nil, err
	}
	return s.completed(ctx, c)
}

// Recheck membership with the same credentials used for download. Admin tokens
// can otherwise access other users' files by ID on the upstream service.
func (s *Service) DownloadEPUB(ctx context.Context, id, revision string) ([]byte, error) {
	if !audiobookpath.Downloads() || !requestID.MatchString(id) {
		return nil, errors.New("téléchargement EPUB non autorisé")
	}
	c, err := s.ebookConnection(ctx)
	if err != nil {
		return nil, err
	}
	if revision != c.revision {
		return nil, errors.New("connexion modifiée, actualisez la liste des EPUB")
	}
	books, err := s.completed(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, b := range books {
		if b.ID == id {
			data, err := s.ebookRead(ctx, c, "download/"+id, MaxEPUBBytes)
			if err != nil {
				return nil, err
			}
			if len(data) < 4 || string(data[:4]) != "PK\x03\x04" {
				return nil, errors.New("fichier EPUB invalide")
			}
			return data, nil
		}
	}
	return nil, errors.New("EPUB absent de vos demandes terminées")
}
