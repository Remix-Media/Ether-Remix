// Package bookacquisition connects an explicitly selected acquisition service.
// It does not serve audio or infer local availability from remote request state.
package bookacquisition

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/pse/audiobookpath"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_book_acquisition", 1, `
CREATE TABLE pse_book_acquisition_config(id INTEGER PRIMARY KEY,provider TEXT NOT NULL,url TEXT NOT NULL,secret TEXT NOT NULL);
CREATE TABLE pse_book_acquisition_choices(ticket TEXT PRIMARY KEY,endpoint TEXT NOT NULL,edition TEXT NOT NULL,data TEXT NOT NULL,expires INTEGER NOT NULL);
CREATE TABLE pse_book_acquisition_requests(id TEXT PRIMARY KEY,endpoint TEXT NOT NULL,provider TEXT NOT NULL,edition TEXT NOT NULL,title TEXT NOT NULL,actor INTEGER NOT NULL,remote_id TEXT NOT NULL DEFAULT '',status TEXT NOT NULL,created INTEGER NOT NULL,UNIQUE(endpoint,edition));
`)
}

type Sealer interface {
	Seal(string, []byte) (string, error)
	Unseal(string, string) ([]byte, error)
}
type Service struct {
	DB     *sql.DB
	Sealer Sealer
	HTTP   *http.Client
}
type Settings struct {
	Provider string `json:"provider"`
	URL      string `json:"url"`
	Token    string `json:"token,omitempty"`
	HasToken bool   `json:"hasToken"`
}
type Book struct {
	Ticket   string `json:"ticket,omitempty"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Narrator string `json:"narrator,omitempty"`
	Language string `json:"language"`
	Provider string `json:"metadataProvider,omitempty"`
}
type Request struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Title    string `json:"title"`
	RemoteID string `json:"remoteId"`
	Status   string `json:"status"`
	Created  int64  `json:"created"`
}
type provider interface {
	search(context.Context, *Service, Settings, string) ([]Book, error)
	submit(context.Context, *Service, Settings, Book) (string, error)
	statuses(context.Context, *Service, Settings, []string) (map[string]string, error)
	test(context.Context, *Service, Settings) error
}

func getProvider(name string) (provider, error) {
	if name == "shelfmark" {
		return shelfmark{}, nil
	}
	if name == "readmeabook" {
		return readMeABook{}, nil
	}
	return nil, errors.New("service d'acquisition non pris en charge")
}
func (s *Service) settings(ctx context.Context, secrets bool) (Settings, error) {
	var c Settings
	var sealed string
	err := s.DB.QueryRowContext(ctx, "SELECT provider,url,secret FROM pse_book_acquisition_config WHERE id=1").Scan(&c.Provider, &c.URL, &sealed)
	if err == sql.ErrNoRows {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.HasToken = sealed != ""
	if secrets && sealed != "" {
		raw, err := s.Sealer.Unseal("pse.book-acquisition", sealed)
		if err != nil {
			return c, errors.New("jeton illisible ; enregistrez-le à nouveau")
		}
		c.Token = string(raw)
	}
	return c, nil
}
func (s *Service) Settings(ctx context.Context) (Settings, error) { return s.settings(ctx, false) }
func endpoint(c Settings) string {
	h := sha256.Sum256([]byte(c.Provider + "\x00" + c.URL))
	return hex.EncodeToString(h[:])
}
func (s *Service) Save(ctx context.Context, c Settings) error {
	if c.Provider == "" {
		_, err := s.DB.ExecContext(ctx, "DELETE FROM pse_book_acquisition_config WHERE id=1")
		return err
	}
	if _, err := getProvider(c.Provider); err != nil {
		return err
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(c.URL), "/"))
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("URL HTTP(S) sans identifiants, paramètres ni fragment requise")
	}
	c.URL = u.String()
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		old, err := s.settings(ctx, true)
		if err != nil {
			return err
		}
		if old.URL == c.URL && old.Provider == c.Provider {
			c.Token = old.Token
		}
	}
	if c.Token == "" || len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return errors.New("jeton API requis")
	}
	sealed, err := s.Sealer.Seal("pse.book-acquisition", []byte(c.Token))
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, "INSERT INTO pse_book_acquisition_config(id,provider,url,secret) VALUES(1,?,?,?) ON CONFLICT(id) DO UPDATE SET provider=excluded.provider,url=excluded.url,secret=excluded.secret", c.Provider, c.URL, sealed)
	return err
}
func (s *Service) configured(ctx context.Context) (Settings, provider, error) {
	c, err := s.settings(ctx, true)
	if err != nil {
		return c, nil, err
	}
	p, err := getProvider(c.Provider)
	return c, p, err
}
func (s *Service) Test(ctx context.Context) error {
	c, p, err := s.configured(ctx)
	if err != nil {
		return err
	}
	return p.test(ctx, s, c)
}
func french(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "fr", "fra", "fre", "fr-fr", "fr-ca", "french", "français", "francais":
		return true
	}
	return false
}
func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func (s *Service) Search(ctx context.Context, q string) ([]Book, error) {
	q = strings.TrimSpace(q)
	if len([]rune(q)) < 2 || len(q) > 200 {
		return nil, errors.New("recherche de 2 à 200 caractères requise")
	}
	c, p, err := s.configured(ctx)
	if err != nil {
		return nil, err
	}
	books, err := p.search(ctx, s, c, q)
	if err != nil {
		return nil, err
	}
	out := []Book{}
	seen := map[string]bool{}
	for _, b := range books {
		if !french(b.Language) || b.ID == "" || b.Title == "" || seen[b.ID] {
			continue
		}
		seen[b.ID] = true
		b.Language = "fr"
		b.Ticket = randomID()
		raw, _ := json.Marshal(b)
		if _, err = s.DB.ExecContext(ctx, "INSERT INTO pse_book_acquisition_choices(ticket,endpoint,edition,data,expires) VALUES(?,?,?,?,?)", b.Ticket, endpoint(c), b.ID, string(raw), time.Now().Add(15*time.Minute).Unix()); err != nil {
			return nil, err
		}
		out = append(out, b)
		if len(out) >= 50 {
			break
		}
	}
	_, _ = s.DB.ExecContext(ctx, "DELETE FROM pse_book_acquisition_choices WHERE expires<?", time.Now().Unix())
	return out, nil
}
func (s *Service) Submit(ctx context.Context, ticket string, actor int64) (Request, error) {
	if !audiobookpath.Downloads() {
		return Request{}, errors.New("les demandes de téléchargement sont désactivées dans Contenus > Livres audio")
	}
	if actor <= 0 {
		return Request{}, errors.New("administrateur authentifié requis")
	}
	c, p, err := s.configured(ctx)
	if err != nil {
		return Request{}, err
	}
	var raw, edition string
	err = s.DB.QueryRowContext(ctx, "SELECT data,edition FROM pse_book_acquisition_choices WHERE ticket=? AND endpoint=? AND expires>?", ticket, endpoint(c), time.Now().Unix()).Scan(&raw, &edition)
	if err != nil {
		return Request{}, errors.New("sélection expirée ou service modifié ; relancez la recherche")
	}
	var b Book
	if json.Unmarshal([]byte(raw), &b) != nil || !french(b.Language) {
		return Request{}, errors.New("édition française invalide")
	}
	req := Request{ID: randomID(), Title: b.Title, Provider: c.Provider, Status: "sending", Created: time.Now().Unix()}
	result, err := s.DB.ExecContext(ctx, "INSERT INTO pse_book_acquisition_requests(id,endpoint,provider,edition,title,actor,status,created) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(endpoint,edition) DO NOTHING", req.ID, endpoint(c), c.Provider, edition, b.Title, actor, req.Status, req.Created)
	if err != nil {
		return Request{}, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return Request{}, err
	}
	if n == 0 {
		err = s.DB.QueryRowContext(ctx, "SELECT id,provider,title,remote_id,status,created FROM pse_book_acquisition_requests WHERE endpoint=? AND edition=?", endpoint(c), edition).Scan(&req.ID, &req.Provider, &req.Title, &req.RemoteID, &req.Status, &req.Created)
		return req, err
	}
	remote, sendErr := p.submit(ctx, s, c, b)
	req.RemoteID = remote
	req.Status = "requested"
	// A timeout may happen after the remote commit. Never auto-retry a write.
	if sendErr != nil || remote == "" {
		req.Status = "uncertain"
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err = s.DB.ExecContext(saveCtx, "UPDATE pse_book_acquisition_requests SET remote_id=?,status=? WHERE id=?", req.RemoteID, req.Status, req.ID)
	if err != nil {
		return req, err
	}
	return req, nil
}
func (s *Service) Requests(ctx context.Context) ([]Request, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id,provider,title,remote_id,status,created FROM pse_book_acquisition_requests ORDER BY created DESC LIMIT 50")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		var r Request
		if err = rows.Scan(&r.ID, &r.Provider, &r.Title, &r.RemoteID, &r.Status, &r.Created); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Service) Refresh(ctx context.Context) error {
	c, p, err := s.configured(ctx)
	if err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT remote_id FROM pse_book_acquisition_requests WHERE endpoint=? AND remote_id<>'' ORDER BY created DESC LIMIT 50", endpoint(c))
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	refreshCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	states, err := p.statuses(refreshCtx, s, c, ids)
	if err != nil {
		return err
	}
	for id, state := range states {
		if len(state) > 80 {
			continue
		}
		if _, err = s.DB.ExecContext(ctx, "UPDATE pse_book_acquisition_requests SET status=? WHERE endpoint=? AND remote_id=?", state, endpoint(c), id); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) call(ctx context.Context, c Settings, method, path string, body, out any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, bytes.NewReader(data))
	if err != nil {
		return errors.New("URL du service invalide")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := http.Client{Timeout: 30 * time.Second}
	if s.HTTP != nil {
		client = *s.HTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("service inaccessible ou délai dépassé")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("service d'acquisition : HTTP %d", resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 {
		return errors.New("réponse du service trop volumineuse ou illisible")
	}
	if err = json.Unmarshal(raw, out); err != nil {
		return errors.New("réponse JSON du service invalide")
	}
	return nil
}
