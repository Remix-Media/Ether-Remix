package music

import (
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("pse_music_radio", 1, `CREATE TABLE pse_music_radio (
 viewer_id INTEGER NOT NULL, id TEXT NOT NULL, name TEXT NOT NULL,
 stream_url TEXT NOT NULL, homepage_url TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(viewer_id,id));`)
	store.RegisterViewerTable("pse_music_radio", "pse_music_radio", "viewer_id", store.ViewerMergeMove, "id")
}

// Stations belong to the authenticated viewer. URLs are stored, never fetched
// or proxied by Remix: playback and TLS verification remain with the client.
func validRadioURL(raw string, optional bool) bool {
	if raw == "" {
		return optional
	}
	if len(raw) > 2048 || strings.ContainsFunc(raw, unicode.IsControl) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}
func (s *Server) getInternetRadioStations(c *call) {
	root := node("internetRadioStations")
	root.emptyLists = []string{"internetRadioStation"}
	if s.o.Library == nil {
		c.ok(root)
		return
	}
	rows, err := s.o.Library.db.QueryContext(c.r.Context(), `SELECT id,name,stream_url,homepage_url FROM pse_music_radio WHERE viewer_id=? ORDER BY name,id`, c.viewer)
	if err != nil {
		c.fail(errGeneric, "Stations indisponibles")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, stream, home string
		if err = rows.Scan(&id, &name, &stream, &home); err != nil {
			c.fail(errGeneric, "Stations indisponibles")
			return
		}
		root.item(node("internetRadioStation", "id", id, "name", name, "streamUrl", stream, "homePageUrl", home))
	}
	if rows.Err() != nil {
		c.fail(errGeneric, "Stations indisponibles")
		return
	}
	c.ok(root)
}
func (s *Server) saveInternetRadioStation(create bool) func(*call) {
	return func(c *call) {
		if s.o.Library == nil {
			c.fail(errGeneric, "Stockage des stations indisponible")
			return
		}
		name := strings.TrimSpace(c.param("name"))
		stream := strings.TrimSpace(c.param("streamUrl"))
		home := strings.TrimSpace(c.param("homepageUrl"))
		if name == "" || stream == "" {
			c.fail(errMissingParam, "Paramètres name et streamUrl requis")
			return
		}
		if utf8.RuneCountInString(name) > 120 || strings.ContainsFunc(name, unicode.IsControl) || !validRadioURL(stream, false) || !validRadioURL(home, true) {
			c.fail(errGeneric, "Station invalide : nom ou URL HTTP(S)")
			return
		}
		id := c.param("id")
		if !create && id == "" {
			c.fail(errMissingParam, "Paramètre id requis")
			return
		}
		ctx := c.r.Context()
		tx, err := s.o.Library.db.BeginTx(ctx, nil)
		if err != nil {
			c.fail(errGeneric, "Enregistrement impossible")
			return
		}
		defer tx.Rollback()
		if create {
			var count int
			err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM pse_music_radio WHERE viewer_id=?", c.viewer).Scan(&count)
			if err == nil && count >= 200 {
				c.fail(errGeneric, "Limite de 200 stations atteinte")
				return
			}
			if err == nil {
				id = newRef()
				_, err = tx.ExecContext(ctx, `INSERT INTO pse_music_radio(viewer_id,id,name,stream_url,homepage_url) VALUES(?,?,?,?,?)`, c.viewer, id, name, stream, home)
			}
		} else {
			var res sql.Result
			res, err = tx.ExecContext(ctx, `UPDATE pse_music_radio SET name=?,stream_url=?,homepage_url=? WHERE viewer_id=? AND id=?`, name, stream, home, c.viewer, id)
			if err == nil {
				var n int64
				n, err = res.RowsAffected()
				if err == nil && n == 0 {
					err = sql.ErrNoRows
				}
			}
		}
		if errors.Is(err, sql.ErrNoRows) {
			c.fail(errNotFound, "Station introuvable")
			return
		}
		if err != nil || tx.Commit() != nil {
			c.fail(errGeneric, "Enregistrement impossible")
			return
		}
		c.ok(nil)
	}
}
func (s *Server) deleteInternetRadioStation(c *call) {
	if c.param("id") == "" {
		c.fail(errMissingParam, "Paramètre id requis")
		return
	}
	if s.o.Library == nil {
		c.fail(errNotFound, "Station introuvable")
		return
	}
	res, err := s.o.Library.db.ExecContext(c.r.Context(), "DELETE FROM pse_music_radio WHERE viewer_id=? AND id=?", c.viewer, c.param("id"))
	if err != nil {
		c.fail(errGeneric, "Suppression impossible")
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		c.fail(errGeneric, "Suppression impossible")
		return
	}
	if n == 0 {
		c.fail(errNotFound, "Station introuvable")
		return
	}
	c.ok(nil)
}
