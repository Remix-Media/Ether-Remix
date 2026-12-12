// Package audiobookmetadata enriches explicitly selected local audio editions.
// It never acquires media or edits files, playback keys, or embedded chapters.
package audiobookmetadata

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_audiobook_metadata", 1, `
CREATE TABLE pse_audiobook_metadata_cache(cache_key TEXT PRIMARY KEY,data TEXT NOT NULL DEFAULT '',fetched INTEGER NOT NULL DEFAULT 0,retry_at INTEGER NOT NULL DEFAULT 0);
CREATE TABLE pse_audiobook_metadata_matches(root_id TEXT NOT NULL,book_id TEXT NOT NULL,data TEXT NOT NULL,updated INTEGER NOT NULL,PRIMARY KEY(root_id,book_id));
`)
}

type Person struct {
	Name string `json:"name"`
}
type Series struct {
	Name     string `json:"name"`
	Position string `json:"position"`
}
type Genre struct {
	Name string `json:"name"`
}
type Book struct {
	ASIN        string   `json:"asin"`
	Title       string   `json:"title"`
	Authors     []Person `json:"authors"`
	Narrators   []Person `json:"narrators"`
	Language    string   `json:"language"`
	Region      string   `json:"region"`
	Duration    float64  `json:"runtimeLengthMin"`
	Summary     string   `json:"summary"`
	Description string   `json:"description"`
	Image       string   `json:"image"`
	Publisher   string   `json:"publisherName"`
	Released    string   `json:"releaseDate"`
	Format      string   `json:"formatType"`
	Genres      []Genre  `json:"genres"`
	Series      *Series  `json:"seriesPrimary,omitempty"`
}
type Result struct {
	Books []Book `json:"books"`
	Stale bool   `json:"stale"`
}
type Seed struct {
	Root        string `json:"root"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Narrator    string `json:"narrator"`
	ASIN        string `json:"asin"`
	Duration    int    `json:"duration"`
	Conflicting bool   `json:"conflicting"`
}
type Service struct {
	DB   *sql.DB
	HTTP *http.Client
	// BaseURL is fixed to the public provider by the application; tests inject a server.
	BaseURL  string
	TTL      time.Duration
	Interval time.Duration
	gate     chan struct{}
	next     time.Time
}

func New(db *sql.DB, client *http.Client) *Service {
	return &Service{DB: db, HTTP: client, BaseURL: "https://api.audnex.us", TTL: 7 * 24 * time.Hour, Interval: time.Second, gate: make(chan struct{}, 1)}
}

var asinPattern = regexp.MustCompile(`^(B[A-Z0-9]{9}|[0-9]{9}[0-9X])$`)

func NormalizeASIN(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if !asinPattern.MatchString(s) {
		return ""
	}
	return s
}
func French(s string) bool {
	switch strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "_", "-")) {
	case "fr", "fr-fr", "fr-ca", "fra", "fre", "french", "français", "francais":
		return true
	}
	return false
}
func validBook(b Book) bool {
	return NormalizeASIN(b.ASIN) == b.ASIN && b.Title != "" && len(b.Title) < 2048 && French(b.Language) && b.Region == "fr" && (b.Format == "unabridged" || b.Format == "abridged") && b.Duration > 0 && b.Duration < 100000 && len(b.Authors) > 0
}
func (s *Service) Search(ctx context.Context, q string) (Result, error) {
	q = strings.TrimSpace(q)
	if len(q) < 2 || len(q) > 300 {
		return Result{}, errors.New("titre/auteur requis (2 à 300 caractères)")
	}
	return s.request(ctx, "/books/search?q="+url.QueryEscape(q)+"&region=fr", false, "")
}
func (s *Service) Lookup(ctx context.Context, asin string) (Result, error) {
	asin = NormalizeASIN(asin)
	if asin == "" {
		return Result{}, errors.New("ASIN invalide")
	}
	return s.request(ctx, "/books/search?q="+url.QueryEscape(asin)+"&region=fr", false, asin)
}
func (s *Service) Refresh(ctx context.Context, asin string) (Result, error) {
	asin = NormalizeASIN(asin)
	if asin == "" {
		return Result{}, errors.New("ASIN invalide")
	}
	sum := sha256.Sum256([]byte(s.BaseURL + "/books/search?q=" + url.QueryEscape(asin) + "&region=fr"))
	if _, err := s.DB.ExecContext(ctx, "UPDATE pse_audiobook_metadata_cache SET fetched=1 WHERE cache_key=? AND fetched>0", hex.EncodeToString(sum[:])); err != nil {
		return Result{}, err
	}
	return s.Lookup(ctx, asin)
}

func decodeBooks(raw []byte, one bool, asin string) ([]Book, error) {
	var books []Book
	if !one && !strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		return nil, errors.New("tableau de résultats requis")
	}
	if one {
		var b Book
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, err
		}
		books = []Book{b}
	} else if err := json.Unmarshal(raw, &books); err != nil {
		return nil, err
	}
	if len(books) > 100 {
		return nil, errors.New("réponse trop volumineuse")
	}
	out := []Book{}
	for _, b := range books {
		if !validBook(b) {
			continue
		}
		if asin != "" && b.ASIN != asin {
			continue
		}
		b.Summary = Plain(b.Summary)
		b.Description = Plain(b.Description)
		out = append(out, b)
	}
	if (one || asin != "") && len(out) != 1 {
		return nil, errors.New("édition audio française non vérifiée")
	}
	return out, nil
}
func (s *Service) request(ctx context.Context, path string, one bool, asin string) (Result, error) {
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	sum := sha256.Sum256([]byte(s.BaseURL + path))
	key := hex.EncodeToString(sum[:])
	var raw string
	var fetched, retry int64
	err := s.DB.QueryRowContext(ctx, "SELECT data,fetched,retry_at FROM pse_audiobook_metadata_cache WHERE cache_key=?", key).Scan(&raw, &fetched, &retry)
	if err != nil && err != sql.ErrNoRows {
		return Result{}, err
	}
	cached, cacheErr := decodeBooks([]byte(raw), one, asin)
	now := time.Now()
	ttl := s.TTL
	if ttl < time.Hour {
		ttl = 7 * 24 * time.Hour
	}
	if cacheErr == nil && fetched > 0 && now.Before(time.Unix(fetched, 0).Add(ttl)) {
		return Result{Books: cached}, nil
	}
	fallback := func(err error) (Result, error) {
		if cacheErr == nil && fetched > 0 {
			return Result{Books: cached, Stale: true}, nil
		}
		return Result{}, err
	}
	var globalRetry int64
	_ = s.DB.QueryRowContext(ctx, "SELECT retry_at FROM pse_audiobook_metadata_cache WHERE cache_key=?", "provider").Scan(&globalRetry)
	retry = max(retry, globalRetry)
	if now.Unix() < retry {
		return fallback(errors.New("fournisseur temporairement indisponible ; délai de reprise actif"))
	}
	if delay := time.Until(s.next); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return Result{}, ctx.Err()
		}
	}
	s.next = time.Now().Add(s.Interval)
	requestCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, s.BaseURL+path, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := s.HTTP.Do(req)
	retryAt := time.Now().Add(5 * time.Minute).Unix()
	var data []byte
	if err == nil {
		defer res.Body.Close()
		if res.StatusCode != 200 {
			if res.StatusCode == 429 {
				now := time.Now().Unix()
				if secs, e := strconv.ParseInt(res.Header.Get("Retry-After"), 10, 64); e == nil && secs >= 0 {
					retryAt = now + min(max(secs, 60), math.MaxInt64-now)
				} else if date, e := http.ParseTime(res.Header.Get("Retry-After")); e == nil {
					retryAt = max(now+60, date.Unix())
				}
			}
			if res.StatusCode == 429 {
				if _, dbErr := s.DB.ExecContext(ctx, "INSERT INTO pse_audiobook_metadata_cache(cache_key,retry_at) VALUES('provider',?) ON CONFLICT(cache_key) DO UPDATE SET retry_at=excluded.retry_at", retryAt); dbErr != nil {
					return Result{}, dbErr
				}
			}
			err = fmt.Errorf("Audnexus HTTP %d", res.StatusCode)
		} else {
			data, err = io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
			if len(data) > 2<<20 {
				err = errors.New("réponse Audnexus trop volumineuse")
			}
		}
	}
	var books []Book
	if err == nil {
		books, err = decodeBooks(data, one, asin)
	}
	if err != nil {
		_, dbErr := s.DB.ExecContext(ctx, "INSERT INTO pse_audiobook_metadata_cache(cache_key,data,fetched,retry_at) VALUES(?,?,?,?) ON CONFLICT(cache_key) DO UPDATE SET retry_at=excluded.retry_at", key, raw, fetched, retryAt)
		if dbErr != nil {
			return Result{}, dbErr
		}
		return fallback(errors.New("métadonnées indisponibles ou invalides ; réessayez après le délai de reprise"))
	}
	_, err = s.DB.ExecContext(ctx, "INSERT INTO pse_audiobook_metadata_cache(cache_key,data,fetched,retry_at) VALUES(?,?,?,0) ON CONFLICT(cache_key) DO UPDATE SET data=excluded.data,fetched=excluded.fetched,retry_at=0", key, string(data), time.Now().Unix())
	if err == nil {
		_, err = s.DB.ExecContext(ctx, "DELETE FROM pse_audiobook_metadata_cache WHERE cache_key != 'provider' AND cache_key NOT IN (SELECT cache_key FROM pse_audiobook_metadata_cache WHERE cache_key != 'provider' ORDER BY fetched DESC,retry_at DESC LIMIT 1000)")
	}
	return Result{Books: books}, err
}
func (s *Service) Saved(ctx context.Context, root, id string) (*Book, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, "SELECT data FROM pse_audiobook_metadata_matches WHERE root_id=? AND book_id=?", root, id).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b Book
	if json.Unmarshal([]byte(raw), &b) != nil || !validBook(b) {
		return nil, errors.New("correspondance enregistrée invalide")
	}
	return &b, nil
}
func (s *Service) Save(ctx context.Context, seed Seed, b Book) error {
	if !validBook(b) {
		return errors.New("édition audio française requise")
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, "INSERT INTO pse_audiobook_metadata_matches(root_id,book_id,data,updated) VALUES(?,?,?,?) ON CONFLICT(root_id,book_id) DO UPDATE SET data=excluded.data,updated=excluded.updated", seed.Root, seed.ID, string(raw), time.Now().Unix())
	return err
}
func (s *Service) Remove(ctx context.Context, root, id string) error {
	_, err := s.DB.ExecContext(ctx, "DELETE FROM pse_audiobook_metadata_matches WHERE root_id=? AND book_id=?", root, id)
	return err
}
func (s *Service) Stats(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	var n int
	for key, query := range map[string]string{"cached": "SELECT COUNT(*) FROM pse_audiobook_metadata_cache WHERE fetched>0", "matches": "SELECT COUNT(*) FROM pse_audiobook_metadata_matches", "backoff": "SELECT COUNT(*) FROM pse_audiobook_metadata_cache WHERE retry_at>" + strconv.FormatInt(time.Now().Unix(), 10)} {
		if err := s.DB.QueryRowContext(ctx, query).Scan(&n); err != nil {
			return nil, err
		}
		out[key] = n
	}
	return out, nil
}
