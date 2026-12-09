package music

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/pse/mediaaccess"
)

var errSonicUnavailable = errors.New("AudioMuse indisponible ou titre non analysé")

type audioMuseMatch struct {
	ID       string    `json:"item_id"`
	Title    string    `json:"title"`
	Artist   string    `json:"author"`
	Distance *float64  `json:"distance"`
	Vector   []float64 `json:"embedding_vector"`
}
type sonicTrack struct {
	track      Track
	similarity float64
}

func validAudioMuseConfig(cfg AudioMuseConfig) bool {
	u, err := url.Parse(strings.TrimSpace(cfg.URL))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && strings.TrimSpace(cfg.Server) != ""
}

// All URLs originate in administrator configuration. Never follow redirects or
// propagate upstream errors, URLs, credentials or embedding vectors to clients.
func audioMuseGet(ctx context.Context, cfg AudioMuseConfig, endpoint string, q url.Values, dst any) error {
	if !validAudioMuseConfig(cfg) {
		return errSonicUnavailable
	}
	u, _ := url.Parse(strings.TrimSpace(cfg.URL))
	u.Path = strings.TrimRight(u.Path, "/") + "/api/" + endpoint
	q.Set("server", cfg.Server)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return errSonicUnavailable
	}
	if cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Token)
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return errSonicUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errSonicUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 {
		return errSonicUnavailable
	}
	if json.Unmarshal(raw, dst) != nil {
		return errSonicUnavailable
	}
	return nil
}
func (s *Server) audioMuseConfig() AudioMuseConfig {
	if s.o.AudioMuse != nil {
		return s.o.AudioMuse()
	}
	return audioMuseEnv()
}
func (s *Server) sonicSeed(ctx context.Context, viewer, id int64) (Track, error) {
	if s.o.Library == nil {
		return Track{}, ErrNotFound
	}
	// Reuse the same source ownership and exact-ID checks as scheduled AudioMuse
	// playlists. Remote catalog and iBroadcast IDs must not fall through here.
	a := &PlaylistAPI{Sync: &PlaylistSync{Store: &Playlists{DB: s.o.Library.db}}}
	return a.audioMuseSeed(ctx, viewer, id)
}
func (s *Server) sonicMatch(ctx context.Context, viewer int64, n audioMuseMatch) (Track, error) {
	kind, id, ok := parseID(n.ID)
	if !ok || kind != KindTrack || n.ID != trackID(id) {
		return Track{}, ErrNotFound
	}
	t, err := s.sonicSeed(ctx, viewer, id)
	if err != nil || flowName(t.Title) != flowName(n.Title) || flowName(t.Artist.Name) != flowName(n.Artist) {
		return Track{}, ErrNotFound
	}
	return t, nil
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func (s *Server) sonicSimilar(ctx context.Context, cfg AudioMuseConfig, viewer, id int64, count int) ([]sonicTrack, error) {
	if _, err := s.sonicSeed(ctx, viewer, id); err != nil {
		return nil, ErrNotFound
	}
	if count == 0 {
		return []sonicTrack{}, nil
	}
	var neighbors []audioMuseMatch
	if err := audioMuseGet(ctx, cfg, "similar_tracks", url.Values{"item_id": {trackID(id)}, "n": {strconv.Itoa(count + 1)}, "eliminate_duplicates": {"true"}}, &neighbors); err != nil {
		return nil, err
	}
	if len(neighbors) > 101 {
		return nil, errSonicUnavailable
	}
	var scale struct {
		MaxDistance *float64 `json:"max_distance"`
	}
	if err := audioMuseGet(ctx, cfg, "max_distance", url.Values{"item_id": {trackID(id)}}, &scale); err != nil {
		return nil, err
	}
	if scale.MaxDistance == nil || !finite(*scale.MaxDistance) || *scale.MaxDistance < 0 {
		return nil, errSonicUnavailable
	}
	out := []sonicTrack{}
	seen := map[int64]bool{id: true}
	for _, n := range neighbors {
		if n.Distance == nil || !finite(*n.Distance) || *n.Distance < 0 || *n.Distance > *scale.MaxDistance {
			continue
		}
		t, err := s.sonicMatch(ctx, viewer, n)
		if err != nil || seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		similarity := 1.0
		if *scale.MaxDistance > 0 {
			similarity = 1 - *n.Distance / *scale.MaxDistance
		}
		out = append(out, sonicTrack{t, similarity})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].similarity > out[j].similarity })
	if len(out) > count {
		out = out[:count]
	}
	// Revalidate after remote I/O: a source may have been unshared meanwhile.
	for _, m := range out {
		if _, err := s.sonicSeed(ctx, viewer, m.track.ID); err != nil {
			return nil, ErrNotFound
		}
	}
	if _, err := s.sonicSeed(ctx, viewer, id); err != nil {
		return nil, ErrNotFound
	}
	return out, nil
}

// Angular similarity comes from AudioMuse's actual audio vectors. Never fill
// missing scores with a rank, a genre match or an invented constant.
func angularSimilarity(a, b []float64) (float64, bool) {
	if len(a) == 0 || len(a) != len(b) || len(a) > 4096 {
		return 0, false
	}
	var dot, aa, bb float64
	for i, x := range a {
		y := b[i]
		if !finite(x) || !finite(y) {
			return 0, false
		}
		dot += x * y
		aa += x * x
		bb += y * y
	}
	if aa <= 0 || bb <= 0 || !finite(aa) || !finite(bb) || !finite(dot) {
		return 0, false
	}
	cosine := dot / math.Sqrt(aa) / math.Sqrt(bb)
	return 1 - math.Acos(math.Max(-1, math.Min(1, cosine)))/math.Pi, true
}
func (s *Server) sonicPath(ctx context.Context, cfg AudioMuseConfig, viewer, start, end int64, count int) ([]sonicTrack, error) {
	for _, id := range []int64{start, end} {
		if _, err := s.sonicSeed(ctx, viewer, id); err != nil {
			return nil, ErrNotFound
		}
	}
	if start == end {
		t, _ := s.sonicSeed(ctx, viewer, start)
		return []sonicTrack{{t, 1}}, nil
	}
	var result struct {
		Path []audioMuseMatch `json:"path"`
	}
	if err := audioMuseGet(ctx, cfg, "find_path", url.Values{"start_song_id": {trackID(start)}, "end_song_id": {trackID(end)}, "max_steps": {strconv.Itoa(count)}, "path_fix_size": {"true"}, "path_space": {"audio"}}, &result); err != nil {
		return nil, err
	}
	if len(result.Path) < 2 || len(result.Path) > count || result.Path[0].ID != trackID(start) || result.Path[len(result.Path)-1].ID != trackID(end) {
		return nil, errSonicUnavailable
	}
	out := []sonicTrack{}
	seen := map[int64]bool{}
	for i, n := range result.Path {
		t, err := s.sonicMatch(ctx, viewer, n)
		if err != nil || seen[t.ID] {
			return nil, errSonicUnavailable
		}
		seen[t.ID] = true
		prev := n.Vector
		if i > 0 {
			prev = result.Path[i-1].Vector
		}
		score, ok := angularSimilarity(prev, n.Vector)
		if !ok {
			return nil, errSonicUnavailable
		}
		if i == 0 {
			score = 1
		}
		out = append(out, sonicTrack{t, score})
	}
	for _, m := range out {
		if _, err := s.sonicSeed(ctx, viewer, m.track.ID); err != nil {
			return nil, ErrNotFound
		}
	}
	return out, nil
}
func (s *Server) sonicReady(c *call, cfg AudioMuseConfig) bool {
	if !validAudioMuseConfig(cfg) || s.o.Library == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 3*time.Second)
	defer cancel()
	rows, err := s.o.Library.db.QueryContext(ctx, `SELECT item_id FROM pse_music_owned WHERE kind='track' AND provider LIKE 'local:%' AND `+mediaaccess.Predicate("provider", c.viewer)+` ORDER BY item_id LIMIT 3`)
	if err != nil {
		return false
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) != nil {
			rows.Close()
			return false
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return false
	}
	for _, id := range ids {
		matches, err := s.sonicSimilar(ctx, cfg, c.viewer, id, 1)
		if err == nil && len(matches) > 0 {
			if _, err = s.sonicPath(ctx, cfg, c.viewer, id, matches[0].track.ID, 2); err == nil {
				return true
			}
		}
		if ctx.Err() != nil {
			return false
		}
	}
	return false
}
func (s *Server) openSubsonicExtensions(c *call) {
	e := node("openSubsonicExtensions", "name", "songLyrics").numbers("versions", 1)
	e.list = true
	response := root("ok").add(e)
	if s.sonicReady(c, s.audioMuseConfig()) {
		response.item(node("openSubsonicExtensions", "name", "sonicSimilarity").numbers("versions", 1))
	}
	send(c.w, c.r, response)
}

func sonicCount(c *call, def, max, min int) (int, bool) {
	raw := c.param("count")
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min {
		c.fail(errGeneric, "Paramètre count invalide")
		return 0, false
	}
	if n > max {
		n = max
	}
	return n, true
}
func (s *Server) sonicResponse(c *call, matches []sonicTrack, err error) {
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			c.fail(errNotFound, "Titre local inaccessible")
		} else {
			c.fail(errGeneric, "AudioMuse indisponible, titre non analysé ou réponse incompatible")
		}
		return
	}
	e := root("ok")
	e.emptyLists = []string{"sonicMatch"}
	for _, m := range matches {
		e.item(node("sonicMatch", "similarity", m.similarity).add(s.songEl("entry", m.track, s.state(c.r.Context(), c.viewer, KindTrack, m.track.ID))))
	}
	send(c.w, c.r, e)
}
func (s *Server) getSonicSimilarTracks(c *call) {
	id, ok := s.idParam(c, KindTrack)
	if !ok {
		return
	}
	count, ok := sonicCount(c, 10, 100, 0)
	if !ok {
		return
	}
	cfg := s.audioMuseConfig()
	if !validAudioMuseConfig(cfg) {
		c.fail(errGeneric, "AudioMuse non configuré")
		return
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 10*time.Second)
	defer cancel()
	matches, err := s.sonicSimilar(ctx, cfg, c.viewer, id, count)
	s.sonicResponse(c, matches, err)
}
func (s *Server) findSonicPath(c *call) {
	ids := []int64{}
	for _, key := range []string{"startSongId", "endSongId"} {
		if c.param(key) == "" {
			c.fail(errMissingParam, "Paramètres startSongId et endSongId requis")
			return
		}
		kind, id, ok := parseID(c.param(key))
		if !ok || kind != KindTrack {
			c.fail(errNotFound, "Identifiant inconnu")
			return
		}
		ids = append(ids, id)
	}
	minimum := 2
	if ids[0] == ids[1] {
		minimum = 1
	}
	count, ok := sonicCount(c, 25, 50, minimum)
	if !ok {
		return
	}
	cfg := s.audioMuseConfig()
	if !validAudioMuseConfig(cfg) {
		c.fail(errGeneric, "AudioMuse non configuré")
		return
	}
	ctx, cancel := context.WithTimeout(c.r.Context(), 10*time.Second)
	defer cancel()
	matches, err := s.sonicPath(ctx, cfg, c.viewer, ids[0], ids[1], count)
	s.sonicResponse(c, matches, err)
}
