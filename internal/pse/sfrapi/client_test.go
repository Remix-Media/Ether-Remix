package sfrapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const cleTest = "cle-de-test-0123456789"

func nouveau(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(srv.URL+"/api/torrents/v1", cleTest)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewValide(t *testing.T) {
	for _, u := range []string{"", "ftp://h/x", "http://u:p@h/x", "http:///x", "h:8080"} {
		if _, err := New(u, cleTest); err == nil {
			t.Errorf("%q devrait être refusée", u)
		}
	}
	if _, err := New("http://h", ""); err == nil {
		t.Error("clé vide acceptée")
	}
}

func TestEtatEtPerimetre(t *testing.T) {
	var uri, cle string
	c := nouveau(t, func(w http.ResponseWriter, r *http.Request) {
		uri, cle = r.URL.RequestURI(), r.Header.Get("torrents-key")
		io.WriteString(w, `{"version":1,"revision":"r1","categories":["public"],"categories_autorisees":["public","inconnu"],"journal_actif":true}`)
	})
	e, err := c.Etat(context.Background(), Perimetre{})
	if err != nil || e.Revision != "r1" || !e.JournalActif || len(e.CategoriesAutorisees) != 2 {
		t.Fatalf("etat=%+v err=%v", e, err)
	}
	if uri != "/api/torrents/v1/etat" || cle != cleTest {
		t.Errorf("uri=%q cle=%q", uri, cle)
	}
	c.Etat(context.Background(), Perimetre{Prives: true, Inconnus: true})
	if uri != "/api/torrents/v1/etat?prives=true&inconnus=true" {
		t.Errorf("uri=%q", uri)
	}
	c.Etat(context.Background(), Perimetre{Inconnus: true})
	if uri != "/api/torrents/v1/etat?inconnus=true" {
		t.Errorf("uri=%q", uri)
	}
}

func TestTitresPagination(t *testing.T) {
	var corps []map[string]any
	c := nouveau(t, func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		corps = append(corps, m)
		if m["apres"] == nil {
			io.WriteString(w, `{"elements":[{"tmdb_id":1,"media_type":"movie","releases":2,"langues":{"fr":1,"multi":1,"vostfr":0},"saisons":[],"maj":10}],"suivant":"p2"}`)
			return
		}
		io.WriteString(w, `{"elements":[{"tmdb_id":2,"media_type":"tv","releases":1,"langues":{"fr":1,"multi":0,"vostfr":0},"saisons":null,"maj":11}],"suivant":null}`)
	})
	var apres *string
	var ids []int
	for {
		pg, err := c.Titres(context.Background(), Perimetre{}, apres, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range pg.Elements {
			ids = append(ids, e.TMDBID)
			if e.Saisons == nil {
				t.Error("saisons nil")
			}
		}
		if pg.Suivant == nil {
			break
		}
		apres = pg.Suivant
	}
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("ids=%v", ids)
	}
	if corps[0]["apres"] != nil || corps[1]["apres"] != "p2" || corps[0]["limite"] != float64(1) {
		t.Errorf("corps=%v", corps)
	}
	if _, ok := corps[0]["media_type"]; ok {
		t.Error("media_type devrait être omis")
	}
	if _, ok := corps[0]["filtres"]; ok {
		t.Error("filtres devrait être omis pour une API sans cette capacité")
	}
}

func TestTitresFiltresRefuseSelectionInvalide(t *testing.T) {
	for _, selection := range []string{
		`null`,
		`{"releases":-1}`,
		`{"releases":3,"expiration_cache":1800000000}`,
		`{"releases":1}`,
	} {
		t.Run(selection, func(t *testing.T) {
			c := nouveau(t, func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"elements":[{"releases":2,"selection":`+selection+`}]}`)
			})
			_, err := c.TitresFiltres(context.Background(), Perimetre{}, nil, 1, &FiltresTitres{EnCache: true})
			if !errors.Is(err, ErrProtocole) {
				t.Fatalf("sélection invalide, erreur %v", err)
			}
		})
	}
}

func TestRecherche(t *testing.T) {
	var m map[string]any
	c := nouveau(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&m)
		io.WriteString(w, `{"elements":[{"id":"a","confidentialite":"public","raw_title":"T","size":5,"info_hash":"h","tmdb_id":7,"tmdb_media_type":"tv","seasons":[1],"episodes":null,"languages":["fr"],"created_at":1,"updated_at":2}],"suivant":null}`)
	})
	s, e := 1, 3
	pg, err := c.Recherche(context.Background(), Perimetre{Prives: true}, Recherche{TMDBID: 7, MediaType: "tv", Saison: &s, Episode: &e, Limite: 10})
	if err != nil || len(pg.Elements) != 1 || pg.Suivant != nil || pg.Elements[0].Episodes == nil || pg.Elements[0].Size != 5 {
		t.Fatalf("pg=%+v err=%v", pg, err)
	}
	if m["tmdb_id"] != float64(7) || m["saison"] != float64(1) || m["episode"] != float64(3) || m["media_type"] != "tv" {
		t.Errorf("corps=%v", m)
	}
	if _, ok := m["mapping"]; ok {
		t.Error("mapping ne doit pas être envoyé")
	}
}

func TestErreurs(t *testing.T) {
	cas := map[int]error{401: ErrCle, 403: ErrInterdit, 404: ErrAbsent, 410: ErrCurseur, 422: ErrParametres, 503: ErrIndisponible, 500: ErrProtocole}
	for statut, attendu := range cas {
		c := nouveau(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(statut)
			// Un serveur indélicat qui renverrait la clé dans son code.
			io.WriteString(w, `{"detail":{"code":"`+cleTest+`"}}`)
		})
		_, err := c.Etat(context.Background(), Perimetre{})
		var e *Erreur
		if !errors.Is(err, attendu) || !errors.As(err, &e) || e.Statut != statut {
			t.Errorf("HTTP %d : err=%v", statut, err)
			continue
		}
		if strings.Contains(err.Error(), cleTest) {
			t.Errorf("HTTP %d : la clé figure dans l'erreur", statut)
		}
	}
	c := nouveau(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(410)
		io.WriteString(w, `{"detail":{"code":"curseur_invalide"}}`)
	})
	_, err := c.Titres(context.Background(), Perimetre{}, nil, 0)
	if !errors.Is(err, ErrCurseur) || !strings.Contains(err.Error(), "curseur_invalide") {
		t.Errorf("err=%v", err)
	}
}

func TestInjoignableSansCle(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c, _ := New(url, cleTest)
	_, err := c.Etat(context.Background(), Perimetre{})
	if !errors.Is(err, ErrInjoignable) || strings.Contains(err.Error(), cleTest) || strings.Contains(err.Error(), url) {
		t.Errorf("err=%v", err)
	}
}

func TestReponseTropGrosse(t *testing.T) {
	c := nouveau(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"revision":"`)
		io.WriteString(w, strings.Repeat("x", maxCorps+1))
		io.WriteString(w, `"}`)
	})
	if _, err := c.Etat(context.Background(), Perimetre{}); !errors.Is(err, ErrProtocole) {
		t.Errorf("err=%v", err)
	}
}

func TestContexteAnnule(t *testing.T) {
	c := nouveau(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Etat(ctx, Perimetre{}); !errors.Is(err, context.Canceled) {
		t.Errorf("err=%v", err)
	}
}
