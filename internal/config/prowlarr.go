package config

import (
	"reflect"
	"slices"
)

// Prowlarr is an owner-managed source of Newznab indexers. Discovery is explicit
// and does not search or download from the indexers.
type Prowlarr struct {
	// Revision fences discoveries started before an owner save.
	Revision            uint64 `json:"revision,omitempty"`
	Disabled            bool   `json:"disabled,omitempty"`
	URL                 string `json:"url"`
	APIKey              string `json:"apiKey"`
	DailyLimit          int    `json:"dailyLimit"`
	UnlimitedDailyLimit bool   `json:"unlimitedDailyLimit,omitempty"`
	DailyGrabs          int    `json:"dailyGrabs"`
	Priority            int    `json:"priority"`
	// Tags are Prowlarr tag ids from /api/v1/tag. Empty syncs every enabled
	// Usenet and torrent indexer (the same import as before tags existed).
	// With ids set, only indexers carrying one of them are synced.
	Tags []int `json:"tags,omitempty"`
}

// Equal compares saved connection snapshots, including the revision.
func (p Prowlarr) Equal(other Prowlarr) bool {
	p.Tags = NormalizeProwlarrTags(p.Tags)
	other.Tags = NormalizeProwlarrTags(other.Tags)
	return reflect.DeepEqual(p, other)
}

// NormalizeProwlarrTags returns the positive tag ids in ids, deduped and
// sorted. Non-positive ids are dropped. An empty result is nil so it
// matches the "no tag filter" config.
func NormalizeProwlarrTags(ids []int) []int {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return out
}

// ProwlarrWindow returns the remote caps independently of local UTC-day settings.
// A missing field is unknown. An absent unit must not imply a daily allowance.
func (ix Indexer) ProwlarrWindow() (queries, grabs, hours int) {
	p := ix.ProwlarrImport
	if p == nil {
		return 0, 0, 0
	}
	if p.WindowHours == 1 || p.WindowHours == 24 {
		hours = p.WindowHours
	}
	return max(0, p.QueryLimit), max(0, p.GrabLimit), hours
}

// ProwlarrBackgroundLimit is the rolling search share for unattended work.
// Never round a fractional request up or infer a tracker quota from an
// import-wide default. Interactive playback can still use the remaining quota.
func (ix Indexer) ProwlarrBackgroundLimit() int {
	q, _, hours := ix.ProwlarrWindow()
	if q == 0 || hours == 0 {
		return 0
	}
	if !ix.UnlimitedDailyLimit && ix.DailyLimit > 0 {
		q = min(ix.DailyLimit, q)
	}
	return q / 20
}
