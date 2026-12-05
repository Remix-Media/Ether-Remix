package music

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/updater"
	"golang.org/x/sync/singleflight"
)

// Lyrics are fetched on demand, independently of audio playback. Cache keys
// contain the complete recording metadata, never a provider-local track ID.
type lyricsClient struct {
	http       *http.Client
	base       string
	now        func() time.Time
	mu         sync.Mutex
	entries    map[string]lyricsEntry
	loads      singleflight.Group
	retryAfter time.Time
}
type lyricsEntry struct {
	lyrics core.Lyrics
	err    error
	until  time.Time
}

var errLyricsUnavailable = errors.New("music: paroles temporairement indisponibles")

func newLyricsClient() *lyricsClient {
	hc := egress.Client(egress.CapMetadata, 6*time.Second)
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &lyricsClient{http: hc, base: "https://lrclib.net/api/get", now: time.Now, entries: map[string]lyricsEntry{}}
}
func lyricsParams(t Track) url.Values {
	q := url.Values{"artist_name": {strings.TrimSpace(t.Artist.Name)}, "track_name": {strings.TrimSpace(t.Title)}}
	if album := strings.TrimSpace(t.Album.Title); album != "" {
		q.Set("album_name", album)
	}
	if t.Duration > 0 {
		q.Set("duration", strconv.Itoa(t.Duration))
	}
	return q
}
func validLyricsTrack(t Track) bool {
	return strings.TrimSpace(t.Title) != "" && strings.TrimSpace(t.Artist.Name) != "" && len(t.Title) <= 512 && len(t.Artist.Name) <= 512 && len(t.Album.Title) <= 512 && t.Duration <= 3600
}
func (l *lyricsClient) possible(t Track) bool {
	if !validLyricsTrack(t) {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[lyricsParams(t).Encode()]
	return !ok || !l.now().Before(e.until) || e.err != nil || lyricsFound(e.lyrics)
}
func lyricsFound(l core.Lyrics) bool { return len(l.Lines) > 0 || l.Plain != "" || l.Instrumental }

func (l *lyricsClient) get(ctx context.Context, t Track) (core.Lyrics, error) {
	if !validLyricsTrack(t) {
		return core.Lyrics{}, nil
	}
	if err := ctx.Err(); err != nil {
		return core.Lyrics{}, err
	}
	key := lyricsParams(t).Encode()
	result := l.loads.DoChan(key, func() (any, error) {
		l.mu.Lock()
		if e, ok := l.entries[key]; ok && l.now().Before(e.until) {
			l.mu.Unlock()
			return e, nil
		}
		if l.now().Before(l.retryAfter) {
			l.mu.Unlock()
			return lyricsEntry{err: errLyricsUnavailable}, nil
		}
		l.mu.Unlock()
		// One cancelled viewer must not cancel a shared fetch for other viewers.
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Second)
		defer cancel()
		lyrics, err := l.fetch(fetchCtx, key)
		ttl := 24 * time.Hour
		if !lyricsFound(lyrics) {
			ttl = time.Hour
		}
		if err != nil {
			ttl = time.Minute
		}
		e := lyricsEntry{lyrics: lyrics, err: err, until: l.now().Add(ttl)}
		l.mu.Lock()
		if len(l.entries) >= 4096 {
			l.entries = map[string]lyricsEntry{}
		}
		l.entries[key] = e
		l.mu.Unlock()
		return e, nil
	})
	select {
	case <-ctx.Done():
		return core.Lyrics{}, ctx.Err()
	case result := <-result:
		e := result.Val.(lyricsEntry)
		return e.lyrics, e.err
	}
}
func (l *lyricsClient) fetch(ctx context.Context, query string) (core.Lyrics, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.base+"?"+query, nil)
	if err != nil {
		return core.Lyrics{}, errLyricsUnavailable
	}
	req.Header.Set("User-Agent", "Ether-Remix/"+updater.Version+" (https://github.com/Remix-Media/Ether-Remix)")
	req.Header.Set("Accept", "application/json")
	resp, err := l.http.Do(req)
	if err != nil {
		return core.Lyrics{}, errLyricsUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return core.Lyrics{}, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		until := l.now().Add(time.Minute)
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
			until = l.now().Add(time.Duration(min(seconds, 86400)) * time.Second)
		} else if date, err := http.ParseTime(resp.Header.Get("Retry-After")); err == nil && date.After(until) {
			until = date
		}
		l.mu.Lock()
		l.retryAfter = until
		l.mu.Unlock()
	}
	if resp.StatusCode != http.StatusOK {
		return core.Lyrics{}, errLyricsUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(body) > 1<<20 {
		return core.Lyrics{}, errLyricsUnavailable
	}
	var answer struct {
		Plain        string `json:"plainLyrics"`
		Synced       string `json:"syncedLyrics"`
		Instrumental bool   `json:"instrumental"`
	}
	if json.Unmarshal(body, &answer) != nil || strings.Count(answer.Synced, "\n") > 4096 || strings.Count(answer.Synced, "[") > 8192 {
		return core.Lyrics{}, errLyricsUnavailable
	}
	return core.Lyrics{Plain: strings.TrimSpace(answer.Plain), Lines: core.ParseLRC(answer.Synced), Instrumental: answer.Instrumental, Source: "LRCLIB"}, nil
}

// Always resolve the track in the current viewer's source before reading the
// shared public lyrics cache; private local/iBroadcast libraries stay private.
func (s *Server) trackLyrics(ctx context.Context, id int64) (Track, core.Lyrics, error) {
	t, err := s.o.Source.Track(ctx, id)
	if err != nil {
		return Track{}, core.Lyrics{}, err
	}
	l, err := s.lyrics.get(ctx, t)
	return t, l, err
}
func plainLyrics(l core.Lyrics) string {
	if l.Plain != "" {
		return l.Plain
	}
	lines := make([]string, 0, len(l.Lines))
	for _, line := range l.Lines {
		lines = append(lines, line.Text)
	}
	if len(lines) == 0 && l.Instrumental {
		return "♪"
	}
	return strings.Join(lines, "\n")
}
func (s *Server) lyricsExtensions(c *call) {
	e := node("openSubsonicExtensions", "name", "songLyrics").numbers("versions", 1)
	e.list = true
	c.ok(e)
}

func (s *Server) getLyrics(c *call) {
	t := Track{Title: c.param("title"), Artist: Artist{Name: c.param("artist")}}
	var l core.Lyrics
	var err error
	if c.param("id") != "" {
		id, ok := s.idParam(c, KindTrack)
		if !ok {
			return
		}
		t, l, err = s.trackLyrics(c.r.Context(), id)
	} else {
		l, err = s.lyrics.get(c.r.Context(), t)
	}
	if err != nil {
		s.sourceError(c, err)
		return
	}
	c.ok(node("lyrics", "artist", t.Artist.Name, "title", t.Title).value(plainLyrics(l)))
}
func (s *Server) getLyricsBySongID(c *call) {
	id, ok := s.idParam(c, KindTrack)
	if !ok {
		return
	}
	t, l, err := s.trackLyrics(c.r.Context(), id)
	if err != nil {
		s.sourceError(c, err)
		return
	}
	list := node("lyricsList")
	list.emptyLists = []string{"structuredLyrics"}
	if lyricsFound(l) {
		e := node("structuredLyrics", "displayArtist", t.Artist.Name, "displayTitle", t.Title, "lang", "und", "offset", 0, "synced", len(l.Lines) > 0)
		for _, line := range l.Lines {
			e.item(node("line", "start", line.Start.Milliseconds()).value(line.Text))
		}
		if len(l.Lines) == 0 {
			for _, line := range strings.Split(plainLyrics(l), "\n") {
				e.item(node("line").value(line))
			}
		}
		list.item(e)
	}
	c.ok(list)
}
func (q *jfReq) lyrics(id int64) {
	_, l, err := q.s.trackLyrics(q.r.Context(), id)
	if errors.Is(err, ErrNotFound) || (err == nil && !lyricsFound(l)) {
		http.NotFound(q.w, q.r)
		return
	}
	if err != nil {
		q.w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	lines := make([]map[string]any, 0, len(l.Lines))
	for _, line := range l.Lines {
		lines = append(lines, map[string]any{"Text": line.Text, "Start": line.Start.Milliseconds() * 10000})
	}
	if len(l.Lines) == 0 {
		for _, text := range strings.Split(plainLyrics(l), "\n") {
			lines = append(lines, map[string]any{"Text": text})
		}
	}
	q.reply(map[string]any{"Metadata": map[string]any{"IsSynced": len(l.Lines) > 0}, "Lyrics": lines})
}
