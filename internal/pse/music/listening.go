package music

import (
	"context"
	"sort"
	"strconv"
	"time"

	_ "github.com/braedonsaunders/ether/internal/stats"
)

type ListeningBucket struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Plays int    `json:"plays"`
}
type ListeningCell struct {
	Weekday int `json:"weekday"`
	Hour    int `json:"hour"`
	Plays   int `json:"plays"`
}
type ListeningSummary struct {
	AudiobookPlays  int               `json:"audiobookPlays"`
	Audiobooks      int               `json:"audiobooks"`
	AudiobookTitles []ListeningBucket `json:"audiobookTitles"`
	Plays           int               `json:"plays"`
	Tracks          int               `json:"tracks"`
	Artists         int               `json:"artists"`
	Listeners       int               `json:"listeners"`
	Daily           []ListeningBucket `json:"daily"`
	Titles          []ListeningBucket `json:"titles"`
	ArtistRanks     []ListeningBucket `json:"artistsRanked"`
	Albums          []ListeningBucket `json:"albums"`
	Users           []ListeningBucket `json:"users"`
	Heatmap         []ListeningCell   `json:"heatmap"`
}

// Listening aggregates the entire filtered period, independently of history pagination.
// Counts are reported listens; track length is not measured listening time.
func (l *Library) Listening(ctx context.Context, from, to time.Time, viewer int64, tz int) (ListeningSummary, error) {
	out := ListeningSummary{Daily: []ListeningBucket{}, Heatmap: []ListeningCell{}}
	where := " WHERE played_at>=? AND played_at<?"
	args := []any{from.Unix(), to.Unix()}
	if viewer > 0 {
		where += " AND viewer_id=?"
		args = append(args, viewer)
	}
	audioWhere := " WHERE media_class='audiobook' AND attempt_ms IS NULL AND (bytes>0 OR watched_ms>0 OR completed=1) AND started>=? AND started<?"
	if viewer > 0 {
		audioWhere += " AND user_id=?"
	}
	rows, err := l.db.QueryContext(ctx,
		`SELECT viewer_id,title,artist,album,played_at,'music',0 FROM pse_music_plays`+where+
			` UNION ALL SELECT user_id,title,'','',started,'audiobook',rating_key FROM stats_plays`+audioWhere,
		append(args, args...)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	loc := time.FixedZone("browser", min(840, max(-840, tz))*60)
	daily := map[string]*ListeningBucket{}
	titles := map[string]*ListeningBucket{}
	books := map[string]*ListeningBucket{}
	artists := map[string]*ListeningBucket{}
	albums := map[string]*ListeningBucket{}
	users := map[string]*ListeningBucket{}
	var heat [7][24]int
	add := func(m map[string]*ListeningBucket, key, label string) {
		if m[key] == nil {
			m[key] = &ListeningBucket{Key: key, Label: label}
		}
		m[key].Plays++
	}
	for rows.Next() {
		var id, at int64
		var title, artist, album, media string
		var keyID int64
		if err := rows.Scan(&id, &title, &artist, &album, &at, &media, &keyID); err != nil {
			return out, err
		}
		out.Plays++
		date := time.Unix(at, 0).In(loc)
		day := date.Format("2006-01-02")
		add(daily, day, day)
		heat[int(date.Weekday())][date.Hour()]++
		// Include artist and album in identity so homonymous tracks are not collapsed.
		if media == "audiobook" {
			out.AudiobookPlays++
			add(books, strconv.FormatInt(keyID, 10), title)
		} else {
			add(titles, artist+"\x00"+album+"\x00"+title, title+" · "+artist)
			if artist != "" {
				add(artists, artist, artist)
			}
			if album != "" {
				add(albums, artist+"\x00"+album, album+" · "+artist)
			}
		}
		key := strconv.FormatInt(id, 10)
		add(users, key, key)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.Tracks = len(titles)
	out.Artists = len(artists)
	out.Listeners = len(users)
	rank := func(m map[string]*ListeningBucket) []ListeningBucket {
		a := []ListeningBucket{}
		for _, b := range m {
			a = append(a, *b)
		}
		sort.Slice(a, func(i, j int) bool {
			if a[i].Plays == a[j].Plays {
				return a[i].Key < a[j].Key
			}
			return a[i].Plays > a[j].Plays
		})
		return a[:min(10, len(a))]
	}
	out.Titles = rank(titles)
	out.Audiobooks = len(books)
	out.AudiobookTitles = rank(books)
	out.ArtistRanks = rank(artists)
	out.Albums = rank(albums)
	out.Users = rank(users)
	for d := time.Date(from.In(loc).Year(), from.In(loc).Month(), from.In(loc).Day(), 0, 0, 0, 0, loc); d.Before(to); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		b := ListeningBucket{Key: key, Label: key}
		if daily[key] != nil {
			b = *daily[key]
		}
		out.Daily = append(out.Daily, b)
	}
	for day := 0; day < 7; day++ {
		for hour := 0; hour < 24; hour++ {
			out.Heatmap = append(out.Heatmap, ListeningCell{day, hour, heat[day][hour]})
		}
	}
	return out, nil
}
