// Package audiobooktts stores the optional worker connection and proxies only its bounded API.
package audiobooktts

import (
	"context"
	"database/sql"
	"errors"
	"github.com/braedonsaunders/ether/internal/store"
	"net/http"
	"net/url"
	"strings"
)

func init() {
	store.Register("pse_audiobook_tts", 1, `CREATE TABLE pse_audiobook_tts_config(id INTEGER PRIMARY KEY,enabled INTEGER NOT NULL,url TEXT NOT NULL,secret TEXT NOT NULL);`)
	store.Register("pse_audiobook_tts", 2, `ALTER TABLE pse_audiobook_tts_config ADD COLUMN mode TEXT NOT NULL DEFAULT 'external'; ALTER TABLE pse_audiobook_tts_config ADD COLUMN voice TEXT NOT NULL DEFAULT 'fr_FR-siwis-medium';`)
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
	Mode     string `json:"mode"`
	Voice    string `json:"voice"`
	Enabled  bool   `json:"enabled"`
	URL      string `json:"url"`
	Token    string `json:"token,omitempty"`
	HasToken bool   `json:"hasToken"`
}

func (s *Service) settings(ctx context.Context, secrets bool) (Settings, error) {
	var c Settings
	var sealed string
	err := s.DB.QueryRowContext(ctx, "SELECT enabled,url,secret,mode,voice FROM pse_audiobook_tts_config WHERE id=1").Scan(&c.Enabled, &c.URL, &sealed, &c.Mode, &c.Voice)
	if err == sql.ErrNoRows {
		c.Mode = "local"
		c.Voice = "fr_FR-siwis-medium"
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.HasToken = sealed != ""
	if secrets && sealed != "" {
		raw, err := s.Sealer.Unseal("pse.audiobook-tts", sealed)
		if err != nil {
			return c, errors.New("jeton illisible ; enregistrez-le à nouveau")
		}
		c.Token = string(raw)
	}
	return c, nil
}
func (s *Service) Settings(ctx context.Context) (Settings, error) { return s.settings(ctx, false) }
func (s *Service) Save(ctx context.Context, c Settings) error {
	if !c.Enabled {
		_, err := s.DB.ExecContext(ctx, "DELETE FROM pse_audiobook_tts_config WHERE id=1")
		return err
	}
	if c.Mode == "local" {
		if !ValidVoice(c.Voice) {
			return errors.New("voix locale invalide")
		}
		_, err := s.DB.ExecContext(ctx, "INSERT INTO pse_audiobook_tts_config(id,enabled,url,secret,mode,voice) VALUES(1,1,'','','local',?) ON CONFLICT(id) DO UPDATE SET enabled=1,url='',secret='',mode='local',voice=excluded.voice", c.Voice)
		return err
	}
	if c.Mode != "" && c.Mode != "external" {
		return errors.New("mode invalide")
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
		if old.URL == c.URL && old.Enabled == c.Enabled {
			c.Token = old.Token
		}
	}
	if c.Token == "" || len(c.Token) < 32 || len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return errors.New("jeton API requis")
	}
	sealed, err := s.Sealer.Seal("pse.audiobook-tts", []byte(c.Token))
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, "INSERT INTO pse_audiobook_tts_config(id,enabled,url,secret) VALUES(1,?,?,?) ON CONFLICT(id) DO UPDATE SET enabled=excluded.enabled,url=excluded.url,secret=excluded.secret,mode='external'", c.Enabled, c.URL, sealed)
	return err
}

func (s *Service) Connection(ctx context.Context) (Settings, error) {
	c, err := s.settings(ctx, true)
	if err == nil && !c.Enabled {
		err = errors.New("worker désactivé")
	}
	return c, err
}
