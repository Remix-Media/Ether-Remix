package resolver

import (
	"context"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

type pseFirstMapper struct {
	enabled bool
	calls   int
}

func (m *pseFirstMapper) PSEFirstEpisodeMapping() bool { return m.enabled }
func (m *pseFirstMapper) LookupCour(_ context.Context, req core.SearchRequest) (core.CourMapping, bool, error) {
	m.calls++
	return core.CourMapping{TVDBSeason: 3, TVDBEpisode: 1}, true, nil
}
func TestPSEFirstEpisodeOptIn(t *testing.T) {
	title := &core.Title{Type: core.TypeEpisode, ShowIDs: core.IDs{TMDB: 20}, Season: 2, Episode: 1, Language: "ja", Genres: []string{"Animation"}}
	for _, enabled := range []bool{false, true} {
		mapper := &pseFirstMapper{enabled: enabled}
		svc := &Service{animeCour: mapper}
		req := svc.searchRequest(context.Background(), title)
		if enabled && (mapper.calls != 1 || req.CourTVDBSeason != 3 || req.CourTVDBEpisode != 1) {
			t.Fatalf("enabled: %+v calls=%d", req, mapper.calls)
		}
		if !enabled && (mapper.calls != 0 || req.CourTVDBSeason != 0) {
			t.Fatal("disabled triggered mapping")
		}
		if req.IDs.TMDB != 20 || req.Season != 2 || req.Episode != 1 {
			t.Fatal("canonical coordinates changed")
		}
	}
}
