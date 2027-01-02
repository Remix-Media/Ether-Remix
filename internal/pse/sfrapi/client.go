package sfrapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Erreurs typées (à tester avec errors.Is). Aucune ne contient l'adresse ni la clé.
var (
	ErrCle          = errors.New("clé de lecture refusée par StreamFusion")         // 401
	ErrInterdit     = errors.New("accès refusé par StreamFusion")                   // 403
	ErrAbsent       = errors.New("API des torrents absente ou désactivée")          // 404
	ErrCurseur      = errors.New("curseur périmé : reprendre le parcours")          // 410
	ErrParametres   = errors.New("paramètres refusés par StreamFusion")             // 422
	ErrIndisponible = errors.New("API des torrents indisponible côté StreamFusion") // 503
	ErrInjoignable  = errors.New("StreamFusion injoignable")
	ErrProtocole    = errors.New("réponse inattendue de StreamFusion")
)

// Erreur est une réponse d'erreur HTTP ; Code vient de detail.code.
type Erreur struct {
	Statut int
	Code   string
	base   error
}

func (e *Erreur) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("%v (HTTP %d)", e.base, e.Statut)
	}
	return fmt.Sprintf("%v (HTTP %d, %s)", e.base, e.Statut, e.Code)
}

func (e *Erreur) Unwrap() error { return e.base }

// maxCorps borne la lecture d'une réponse en mémoire.
const maxCorps = 16 << 20

// Client lit l'API des torrents de StreamFusion Reborn.
type Client struct {
	base string
	cle  string
	hc   *http.Client
}

// New valide l'adresse de base, qui INCLUT le préfixe de l'API
// (ex. http://hôte:8080/api/torrents/v1). Seuls http et https sont admis,
// sans identifiants dans l'URL. Les délais se règlent par contexte.
func New(baseURL, cle string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("adresse StreamFusion invalide")
	}
	if cle == "" {
		return nil, errors.New("clé StreamFusion absente")
	}
	u.RawQuery, u.Fragment = "", ""
	return &Client{
		base: strings.TrimRight(u.String(), "/"),
		cle:  cle,
		hc: &http.Client{
			Transport: &http.Transport{
				Proxy:                 nil, // adresse interne : jamais de proxy d'environnement
				DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 60 * time.Second,
				MaxIdleConns:          2,
				IdleConnTimeout:       60 * time.Second,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (p Perimetre) query() string {
	var q []string
	if p.Prives {
		q = append(q, "prives=true")
	}
	if p.Inconnus {
		q = append(q, "inconnus=true")
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + strings.Join(q, "&")
}

func (c *Client) do(ctx context.Context, methode, chemin string, p Perimetre, corps, out any) error {
	var rd io.Reader
	if corps != nil {
		raw, err := json.Marshal(corps)
		if err != nil {
			return ErrProtocole
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, methode, c.base+chemin+p.query(), rd)
	if err != nil {
		return ErrProtocole
	}
	req.Header.Set("torrents-key", c.cle)
	req.Header.Set("Accept", "application/json")
	if corps != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrInjoignable // l'erreur de transport contient l'adresse : jamais relayée
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCorps+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrInjoignable
	}
	if len(data) > maxCorps {
		return ErrProtocole
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.erreur(resp.StatusCode, data)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return ErrProtocole
	}
	return nil
}

func (c *Client) erreur(statut int, data []byte) error {
	base := ErrProtocole
	switch statut {
	case http.StatusUnauthorized:
		base = ErrCle
	case http.StatusForbidden:
		base = ErrInterdit
	case http.StatusNotFound:
		base = ErrAbsent
	case http.StatusGone:
		base = ErrCurseur
	case http.StatusUnprocessableEntity:
		base = ErrParametres
	case http.StatusServiceUnavailable:
		base = ErrIndisponible
	}
	var d struct {
		Detail struct {
			Code string `json:"code"`
		} `json:"detail"`
	}
	code := ""
	if json.Unmarshal(data, &d) == nil {
		code = d.Detail.Code
	}
	// Le code est relayé tel quel dans les messages : on le borne et on écarte la clé.
	if len(code) > 64 || strings.Contains(code, c.cle) {
		code = ""
	}
	return &Erreur{Statut: statut, Code: code, base: base}
}

// Etat lit GET /etat.
func (c *Client) Etat(ctx context.Context, p Perimetre) (Etat, error) {
	var e Etat
	if err := c.do(ctx, http.MethodGet, "/etat", p, nil, &e); err != nil {
		return Etat{}, err
	}
	return e, nil
}

type titresCorps struct {
	Filtres   *FiltresTitres `json:"filtres,omitempty"`
	Limite    int            `json:"limite"`
	Apres     *string        `json:"apres"`
	MediaType string         `json:"media_type,omitempty"`
}

// Titres lit une page de POST /titres. apres nil : première page ; limite 0 :
// valeur par défaut du serveur (2 000). Le parcours s'arrête quand Suivant est nil.
func (c *Client) Titres(ctx context.Context, p Perimetre, apres *string, limite int) (PageTitres, error) {
	return c.TitresFiltres(ctx, p, apres, limite, nil)
}

// TitresFiltres conserve les compteurs généraux et ajoute la sélection si demandée.
func (c *Client) TitresFiltres(ctx context.Context, p Perimetre, apres *string, limite int, filtres *FiltresTitres) (PageTitres, error) {
	return c.titres(ctx, p, titresCorps{Limite: limite, Apres: apres, Filtres: filtres})
}

// TitresDuType est comme Titres, limité à "movie" ou "tv".
func (c *Client) TitresDuType(ctx context.Context, p Perimetre, mediaType string, apres *string, limite int) (PageTitres, error) {
	return c.titres(ctx, p, titresCorps{Limite: limite, Apres: apres, MediaType: mediaType})
}

func (c *Client) titres(ctx context.Context, p Perimetre, corps titresCorps) (PageTitres, error) {
	if corps.Limite == 0 {
		corps.Limite = 2000
	}
	var w struct {
		Elements []Titre `json:"elements"`
		Suivant  *string `json:"suivant"`
	}
	if err := c.do(ctx, http.MethodPost, "/titres", p, corps, &w); err != nil {
		return PageTitres{}, err
	}
	for i := range w.Elements {
		if f := corps.Filtres; f != nil {
			s := w.Elements[i].Selection
			if s == nil || s.Releases < 0 || s.Releases > w.Elements[i].Releases ||
				(f.EnCache && s.Releases > 0 && s.ExpirationCache <= 0) {
				return PageTitres{}, ErrProtocole
			}
		}
		if w.Elements[i].Saisons == nil {
			w.Elements[i].Saisons = []int{}
		}
	}
	return PageTitres{Elements: w.Elements, Suivant: w.Suivant}, nil
}

// Recherche lit une page de POST /recherche.
func (c *Client) Recherche(ctx context.Context, p Perimetre, req Recherche) (PageReleases, error) {
	var w struct {
		Elements []Release `json:"elements"`
		Suivant  *string   `json:"suivant"`
	}
	if err := c.do(ctx, http.MethodPost, "/recherche", p, req, &w); err != nil {
		return PageReleases{}, err
	}
	for i := range w.Elements {
		r := &w.Elements[i]
		if r.Seasons == nil {
			r.Seasons = []int{}
		}
		if r.Episodes == nil {
			r.Episodes = []int{}
		}
		if r.Languages == nil {
			r.Languages = []string{}
		}
	}
	return PageReleases{Elements: w.Elements, Suivant: w.Suivant}, nil
}
