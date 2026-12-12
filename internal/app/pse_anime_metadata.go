package app

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/braedonsaunders/ether/internal/animemap"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func (a *App) pseAnimeOptions(dir string, log *slog.Logger) animemap.Options {
	return animemap.Options{CacheDir: dir, Logger: log.With("component", "animemap"), PSEEpisodeMappings: func() bool { return pseenv.Get("PSE_ANIME_EPISODE_MAPPINGS") == "on" }}
}
func (a *App) pseAnimeMetadataAPI(w http.ResponseWriter, r *http.Request) {
	ctx, actor, admin := a.ownedActor(r)
	if actor <= 0 || !admin {
		http.Error(w, "administrateur requis", 403)
		return
	}
	s := pseRuntimeOf(a).animeMap.Load()
	if s == nil {
		http.Error(w, "service indisponible", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "GET" && r.URL.Path == "/anime-metadata/status" {
		_ = json.NewEncoder(w).Encode(s.PSEStatus())
		return
	}
	if r.Method != "POST" || r.URL.Path != "/anime-metadata/lookup" {
		http.NotFound(w, r)
		return
	}
	var input struct {
		TMDB    int64 `json:"tmdb"`
		Season  int   `json:"season"`
		Episode int   `json:"episode"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || input.TMDB <= 0 || input.Season < 0 || input.Season > 10000 || input.Episode <= 0 || input.Episode > 100000 {
		http.Error(w, "coordonnées invalides", 400)
		return
	}
	req := core.SearchRequest{Type: core.TypeEpisode, Season: input.Season, Episode: input.Episode, Anime: true}
	req.IDs.TMDB = input.TMDB
	type result struct {
		Database string `json:"database"`
		ID       int64  `json:"id"`
		Episode  int    `json:"episode"`
		Matched  bool   `json:"matched"`
	}
	results := []result{}
	for _, db := range []string{animemap.AniDB, animemap.AniList, animemap.MAL, animemap.Kitsu} {
		id, ep, ok, err := s.Lookup(ctx, req, db)
		if err != nil {
			http.Error(w, "cache indisponible ; réessayez après le délai de reprise", 503)
			return
		}
		results = append(results, result{db, id, ep, ok})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"results": results, "cache": s.PSEStatus()})
}
