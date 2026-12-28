package requests

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/langtag"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
)

type Evidence struct {
	Indexed                             bool
	Language                            string
	Releases, Providers, Found, Ignored int
	Checked, Next                       int64
	Attempts                            int
}

var uhd = regexp.MustCompile("(?i)\\b(2160p?|4k|uhd)\\b")
var hd = regexp.MustCompile("(?i)\\b(720|1080|480)p\\b")
var imdb = regexp.MustCompile("^tt[0-9]{5,12}$")
var poster = regexp.MustCompile("^/[a-zA-Z0-9_-]+[.](jpg|png|webp)$")
var separator = regexp.MustCompile("[^a-z0-9]+")

func french(langs []string) bool {
	for _, l := range langs {
		if langtag.Normalize(l) == "fr" {
			return true
		}
	}
	return false
}
func assess(c Config, prior Evidence, result seerrcatalog.Result, four bool, now int64) Evidence {
	e := Evidence{Found: len(result.Streams), Ignored: result.Ignored, Checked: now, Next: now + int64(c.Hours)*3600}
	for _, lang := range []string{"VF", "VOSTFR"} {
		seen := map[string]bool{}
		providers := map[string]bool{}
		count := 0
		for _, st := range result.Streams {
			if !uhd.MatchString(st.Title) && (four || !hd.MatchString(st.Title)) {
				continue
			}
			vf := french(st.Languages)
			if lang == "VF" && !vf || lang == "VOSTFR" && (vf || !(french(st.SubtitleLanguages) || st.ExternalSubtitle != nil && french([]string{st.ExternalSubtitle.Language}))) {
				continue
			}
			keys := []string{}
			if st.InfoHash != "" {
				keys = append(keys, "h"+strings.ToLower(st.InfoHash))
			}
			if u, err := url.Parse(st.URL); err == nil && u.Host != "" {
				keys = append(keys, "u"+strings.ToLower(u.Host)+u.Path)
			}
			if len(keys) == 0 || st.Source == "" {
				continue
			}
			if name := separator.ReplaceAllString(strings.ToLower(st.Title), ""); name != "" {
				keys = append(keys, "n"+name)
			}
			providers[st.Source] = true
			dup := false
			for _, k := range keys {
				dup = dup || seen[k]
				seen[k] = true
			}
			if dup {
				continue
			}
			count++
		}
		if count > e.Releases {
			e.Releases = count
			e.Providers = len(providers)
		}
		if count >= c.Minimum && len(providers) >= c.Providers {
			e.Language = lang
			e.Releases = count
			e.Providers = len(providers)
			if lang == "VF" {
				e.Next = 0
			}
			return e
		}
	}
	if e.Releases == 1 {
		e.Attempts = prior.Attempts + 1
		if e.Attempts == 2 {
			e.Next += int64(c.Hours) * 3600
		}
	}
	if prior.Language == "VOSTFR" {
		e.Language = prior.Language
	}
	return e
}

type Details struct {
	ID                                                         int64
	Title, Name, ReleaseDate, FirstAirDate, Status, PosterPath string
	ExternalIDs                                                struct{ IMDBID string }
	Seasons                                                    []struct{ SeasonNumber, EpisodeCount int }
	Episodes                                                   []struct {
		SeasonNumber, EpisodeNumber int
		AirDate                     string
	}
}
type Job struct {
	Indexed                                          bool
	Cached                                           int
	Notified                                         string
	Request                                          Request
	Title, Poster, State, Problem                    string
	Last, Next, First                                int64
	Checks                                           map[string]Evidence
	Total, Ready, Original, Searches, Shared, Errors int
	Manual, Migrated                                 bool
}

func (j Job) key() core.RatingKey {
	if j.Request.Type == "movie" {
		return core.MovieKey(j.Request.Media.TMDBID)
	}
	return core.ShowKey(j.Request.Media.TMDBID)
}
func (j Job) active(c Config) bool {
	return j.Request.Status == 2 || j.Request.Status == 5 || j.Request.Status == 4 && c.Adopt
}

// SeerrNG uses null for a full season and an explicit list for a subset.
// Declined entries are history, never additional work.
func (r Request) selection() map[int][]int {
	out := make(map[int][]int)
	for _, season := range r.Seasons {
		if season.Status == 3 {
			continue
		}
		eps := slices.Clone(season.EpisodeNumbers)
		slices.Sort(eps)
		out[season.SeasonNumber] = slices.Compact(eps)
	}
	return out
}

func (j Job) seasons() []int {
	var n []int
	for _, v := range j.Request.Seasons {
		if v.Status != 3 {
			n = append(n, v.SeasonNumber)
		}
	}
	slices.Sort(n)
	return slices.Compact(n)
}

type cycle struct {
	index Index
	Client
	search    *seerrcatalog.Service
	remaining int
	cacheOnly bool
	cache     map[string]Evidence
}

func (b *cycle) check(ctx context.Context, j *Job, now int64) error {
	r := j.Request
	path := fmt.Sprintf("%s/%d", r.Type, r.Media.TMDBID)
	var d Details
	if err := b.call(ctx, path, nil, &d); err != nil {
		return err
	}
	if d.ID != r.Media.TMDBID {
		return invalid
	}
	j.Title = d.Title
	date := d.ReleaseDate
	if r.Type == "tv" {
		j.Title = d.Name
		date = d.FirstAirDate
	}
	if poster.MatchString(d.PosterPath) {
		j.Poster = d.PosterPath
	}
	if len(j.Title) > 500 || j.Title == "" {
		return invalid
	}
	t, e := time.Parse("2006-01-02", date)
	if e == nil && t.Unix() > now && j.active(b.Config) && !j.Migrated && !j.Manual {
		j.State = "future"
		j.Next = t.Unix()
		return nil
	}
	if !j.active(b.Config) || j.Manual || j.Migrated {
		return nil
	}

	if b.search.Ensure != nil {
		if err := b.search.Ensure(ctx, j.key()); err != nil {
			return invalid
		}
	}
	m := seerrcatalog.Media{Type: "movie", Title: j.Title, TMDB: d.ID, IMDB: d.ExternalIDs.IMDBID, Year: t.Year()}
	if e != nil {
		m.Year = 0
	}
	if j.Checks == nil {
		j.Checks = map[string]Evidence{}
	}
	unknown := false
	j.Total = 0
	j.Ready = 0
	j.Original = 0
	j.Next = 0
	schedule := func(v int64) {
		if v > 0 && (j.Next == 0 || v < j.Next) {
			j.Next = v
		}
	}
	visit := func(sn, ep int) error {
		k := fmt.Sprintf("%d/%d", sn, ep)
		ev, ok := j.Checks[k]
		j.Total++
		if hit, present := b.index[Coordinate{Key: j.key(), Season: sn, Episode: ep, UHD: r.Is4k}]; present {
			ev = Evidence{Language: hit.State, Checked: now, Indexed: true}
			j.Checks[k] = ev
		} else if !ok || ev.Indexed || ev.Next > 0 && ev.Next <= now {
			if ev.Indexed {
				ev = Evidence{}
				delete(j.Checks, k)
			}
			if !imdb.MatchString(d.ExternalIDs.IMDBID) {
				return invalid
			}
			shared := fmt.Sprintf("%d/%s/%t", j.key(), k, r.Is4k)
			input := seerrcatalog.SearchInput{Media: m, Season: sn, Episode: ep, ExternalSubtitles: true, SubtitleLanguage: "fr"}
			if cached, hit := b.cache[shared]; hit {
				ev = cached
				j.Shared++
			} else if b.remaining > 0 {
				// Only fresh local evidence can stand in for unavailable discovery.
				// assess carries prior VOSTFR forward, so evaluate the cache independently.
				local := assess(b.Config, Evidence{}, b.search.Cached(ctx, input), r.Is4k, now)
				next, err := b.discover(ctx, j, input, ev, local, now)
				if err != nil {
					return err
				}
				ev = next
				b.cache[shared] = ev
			} else {
				schedule(now + 60)
				return nil
			}
			j.Checks[k] = ev
		}
		schedule(ev.Next)
		if ev.Language != "" {
			j.Ready++
			unknown = unknown || ev.Language == "indexed"
			if ev.Language == "VOSTFR" {
				j.Original++
			}
		}
		return nil
	}
	complete := true
	if r.Type == "movie" {
		if err := visit(0, 0); err != nil {
			return err
		}
	} else {
		m.Type = "series"
		wanted := j.seasons()
		selection := r.selection()
		if len(wanted) == 0 || len(wanted) > 100 {
			return invalid
		}
		complete = d.Status == "Ended" || d.Status == "Canceled"
		counts := map[int]int{}
		for _, season := range d.Seasons {
			counts[season.SeasonNumber] = season.EpisodeCount
			if season.SeasonNumber > 0 && !slices.Contains(wanted, season.SeasonNumber) {
				complete = false
			}
		}
		for _, sn := range wanted {
			if sn < 0 || counts[sn] <= 0 {
				return invalid
			}
			selected := selection[sn]
			if selected != nil {
				if len(selected) == 0 || selected[0] < 1 {
					return invalid
				}
				complete = false
			}
			var season Details
			if err := b.call(ctx, fmt.Sprintf("%s/season/%d", path, sn), nil, &season); err != nil {
				return err
			}
			if len(season.Episodes) != counts[sn] {
				return invalid
			}
			seen := map[int]bool{}
			for _, ep := range season.Episodes {
				if ep.SeasonNumber != sn || ep.EpisodeNumber < 1 || seen[ep.EpisodeNumber] {
					return invalid
				}
				seen[ep.EpisodeNumber] = true
				if selected != nil {
					if _, wanted := slices.BinarySearch(selected, ep.EpisodeNumber); !wanted {
						continue
					}
				}
				air, err := time.Parse("2006-01-02", ep.AirDate)
				if err != nil || air.Unix() > now {
					complete = false
					continue
				}
				if err = visit(sn, ep.EpisodeNumber); err != nil {
					return err
				}
			}
			for _, n := range selected {
				if !seen[n] {
					return invalid
				}
			}
		}
		if !complete || j.Total > 0 {
			schedule(now + 86400)
		}
	}
	j.Last = now
	j.State = "search"
	if j.Total == 0 {
		j.State = "future"
	} else if j.Ready > 0 {
		j.State = "partial"
		if j.Ready == j.Total && complete {
			j.State = "VF"
			if unknown {
				j.State = "indexed"
			}
			if j.Original > 0 {
				j.State = "VOSTFR"
			}
			if j.First == 0 {
				j.First = now
			}
		}
	}
	return nil
}

type uhdRequestKey struct{}

// WithUHDRequest carries the quality constraint through delegated discovery.
func WithUHDRequest(ctx context.Context) context.Context {
	return context.WithValue(ctx, uhdRequestKey{}, true)
}

func RequiresUHD(ctx context.Context) bool { return ctx.Value(uhdRequestKey{}) == true }

// Prefer French audio but keep qualifying cached subtitles until the next check.
func (b *cycle) discover(ctx context.Context, j *Job, input seerrcatalog.SearchInput, prior, local Evidence, now int64) (Evidence, error) {
	if local.Language == "VF" {
		j.Cached++
		return local, nil
	}
	var err error = core.ErrBudgetExhausted
	if !b.cacheOnly {
		if j.Request.Is4k {
			ctx = WithUHDRequest(ctx)
		}
		// Mark configured searches before adding our own unattended flag.
		// WithRemixSourceSearch preserves a cache-only parent by design.
		if pseenv.Staged() {
			ctx = core.WithRemixSourceSearch(ctx)
		}
		out, code := b.search.Discover(core.WithUnattendedSearch(ctx), input, true)
		if code == 429 {
			b.cacheOnly = true
		} else {
			b.remaining--
			j.Searches++
			if code == 200 && out.Conclusive {
				remote := assess(b.Config, prior, out, j.Request.Is4k, now)
				if remote.Language == "VF" || local.Language != "VOSTFR" {
					return remote, nil
				}
			} else {
				j.Errors++
				err = fmt.Errorf("sources %d", code)
			}
		}
	}
	if local.Language == "VOSTFR" {
		j.Cached++
		return local, nil
	}
	return Evidence{}, err
}
