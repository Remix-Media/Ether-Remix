package audiobookmetadata

import (
	"encoding/json"
	"html"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/braedonsaunders/ether/internal/core"
	"golang.org/x/text/unicode/norm"
)

func normalized(s string) string {
	var out strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}
func hasPerson(people []Person, name string) bool {
	for _, p := range people {
		if normalized(p.Name) == normalized(name) {
			return true
		}
	}
	return false
}
func SameDuration(local int, b Book) bool {
	return local > 0 && math.Abs(float64(local)-b.Duration*60) <= math.Max(60, b.Duration*60*0.01)
}

// Automatic selection needs edition evidence, not merely a title or a paper ISBN.
func Select(seed Seed, books []Book) (Book, bool) {
	if seed.Conflicting {
		return Book{}, false
	}
	var found Book
	count := 0
	for _, b := range books {
		if !validBook(b) {
			continue
		}
		if seed.ASIN != "" {
			if b.ASIN != NormalizeASIN(seed.ASIN) {
				continue
			}
			if seed.Duration > 0 && !SameDuration(seed.Duration, b) {
				continue
			}
			if seed.Author != "" && !hasPerson(b.Authors, seed.Author) {
				continue
			}
			if seed.Narrator != "" && !hasPerson(b.Narrators, seed.Narrator) {
				continue
			}
		} else {
			if normalized(seed.Title) != normalized(b.Title) || seed.Author == "" || !hasPerson(b.Authors, seed.Author) || seed.Narrator == "" || !hasPerson(b.Narrators, seed.Narrator) || !SameDuration(seed.Duration, b) {
				continue
			}
		}
		if count > 0 && found.ASIN == b.ASIN {
			continue
		}
		found = b
		count++
	}
	return found, count == 1
}

var tags = regexp.MustCompile(`<[^>]*>`)

func Plain(s string) string {
	return strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(s, " ")))
}

// Overlay changes descriptive fields only. File parts, keys and durations stay local.
func Overlay(item *core.KindItem, b Book) {
	item.Title = b.Title
	item.Summary = Plain(b.Summary)
	if item.Summary == "" {
		item.Summary = Plain(b.Description)
	}
	if len(item.Summary) > 16000 {
		item.Summary = item.Summary[:16000]
	}
	if d, e := time.Parse(time.RFC3339, b.Released); e == nil {
		item.Released = d.Unix()
		item.Year = d.Year()
	}
	if u, e := url.Parse(b.Image); e == nil && u.Scheme == "https" && u.User == nil && u.Hostname() == "m.media-amazon.com" && u.Port() == "" {
		item.Art = []core.KindArtRef{{Role: "poster", URL: u.String()}}
	}
	if item.Fields == nil {
		item.Fields = map[string]json.RawMessage{}
	}
	put := func(k string, v any) { raw, _ := json.Marshal(v); item.Fields[k] = raw }
	put("asin", b.ASIN)
	put("language", b.Language)
	put("publisher", b.Publisher)
	put("authors", b.Authors)
	// A match can omit narration credits. Preserve local names and never
	// send a null people field to the catalogue.
	if len(b.Narrators) > 0 {
		put("narrators", b.Narrators)
	}
	genres := []string{}
	for _, g := range b.Genres {
		genres = append(genres, g.Name)
	}
	put("genres", genres)
	if b.Series != nil {
		put("series", b.Series.Name)
		put("series_position", b.Series.Position)
	}
}
