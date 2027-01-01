package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/notify"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/pse/seerrcatalog"
	"github.com/braedonsaunders/ether/internal/pse/themes"
	"time"
)

func (a *App) seerrRequestIndex(ctx context.Context, keys []core.RatingKey) (requests.Index, error) {
	if pseRuntimeOf(a).associationPending.Load() {
		return nil, errors.New("release association audit pending")
	}
	return a.newPSEIndexer().RequestIndex(ctx, keys)
}

// Both the SeerrCatalog HTTP integration and native requests delegate
// discovery here. Only native requests carry the unattended flag.
func (a *App) searchSeerrCatalog(ctx context.Context, req core.SearchRequest) ([]core.Release, error) {
	if pseenv.Staged() {
		return a.newPSEIndexer().SearchRequest(ctx, req)
	}
	return a.indexers.Search(ctx, req)
}

func (a *App) startSeerrCatalog() {
	rt := pseRuntimeOf(a)
	s := seerrcatalog.New(a.db, egress.Client(egress.CapMetadata, 15*time.Second))
	s.CachedReferences = func(ctx context.Context, req core.SearchRequest) []core.Release {
		if rt.associationPending.Load() {
			return nil
		}
		key := core.MovieKey(req.IDs.TMDB)
		if req.Type == core.TypeEpisode {
			key = core.EpisodeKey(req.IDs.TMDB, req.Season, req.Episode)
		}
		var out []core.Release
		indexers := a.cfg.Read().EffectiveIndexers()
		for _, rel := range a.releaseLibrary().Candidates(ctx, key) {
			if rel.Protocol != core.ProtocolTorrent || rel.InfoHash == "" || rel.TitleIDsEchoed || strictReferenceAdmission(req, rel) != "" {
				continue
			}
			for _, ix := range indexers {
				if ix.Enabled && ix.ID == rel.IndexerID {
					out = append(out, rel)
					break
				}
			}
		}
		return out
	}
	s.RequestContext = func(ctx context.Context) (context.Context, error) { return a.newPSEIndexer().RequestContext(ctx) }
	s.Submaker = a.pseSubmaker()
	s.Ensure = a.ensureSeerrCatalogMetadata
	s.Changed = func() {
		a.catalog.RefreshExternalEvidence()
		a.pseSeerrChanged() // PSE : collections SeerrCatalog et bibliothèque VOSTFR
	}
	s.Enrich = func(ctx context.Context, req core.SearchRequest) core.SearchRequest {
		key := core.MovieKey(req.IDs.TMDB)
		if req.Type == core.TypeEpisode {
			key = core.ShowKey(req.IDs.TMDB)
		}
		get := a.catalog.Get
		if core.ExplicitCachedIndexerSearch(ctx) {
			get = a.catalog.StoredTitle
		}
		if title, err := get(ctx, key); err == nil && title != nil {
			req.AlternativeTitles = append(append([]string{}, title.AlternativeTitles...), req.Title)
			req.Title, req.OriginalTitle, req.EnglishTitle = title.Title, title.OriginalTitle, title.EnglishTitle
			req.IDs.TVDB = title.IDs.TVDB
			if title.Year > 0 {
				req.Year = title.Year
			}
		}
		return req
	}
	rt.seerr = s
	if a.indexers != nil {
		a.indexers.SetRetainedSearch(func(ctx context.Context, req core.SearchRequest) ([]core.Release, bool) {
			if rs, ok := a.retainedReleaseLibrary(ctx, req); ok {
				return rs, true
			}
			return s.Lookup(ctx, req)
		})
		s.Search = a.searchSeerrCatalog
	}
	s.Start()
	a.closers = append(a.closers, s.Close)
	rt.requests = requests.Start(a.db, s, egress.Client(egress.CapMetadata, 15*time.Second), a.seerrRequestIndex, func() string { return a.newPSEIndexer().RequestSources() }, func(ctx context.Context, token string) bool {
		if a.plextv == nil {
			return false
		}
		account, err := a.plextv.User(ctx, token)
		return err == nil && account != nil && account.ID > 0
	}, func(ctx context.Context, key, msg string) error {
		if a.notifications == nil {
			return core.ErrNotFound
		}
		_, err := a.notifications.EmitOnce(ctx, key, notify.Event{Kind: "title.available", Title: "Remix · Seerr", Message: msg})
		return err
	})
	a.closers = append(a.closers, rt.requests.Close)
	a.startSeerrWatchlists(rt.requests, rt.themes)
	// Keep the existing EbookRequest poll independent of slow book transfers.
	a.workers.Start(a.seerrAudioLoop(a.pollSeerrConversions))
	a.workers.Start(a.seerrAudioLoop(a.receiveSeerrFile))
}

func (a *App) ensureSeerrCatalogMetadata(ctx context.Context, key core.RatingKey) error {
	_, err := a.catalog.Get(ctx, key)
	// Get materializes metadata but also enforces catalogue visibility. A hidden
	// title must not reject the source snapshot; visibility remains enforced by
	// the normal catalogue and playback paths. Require an actual stored record.
	if errors.Is(err, core.ErrNotFound) {
		_, err = a.catalog.StoredTitle(ctx, key)
	}
	return err
}

// pseSeerrSignature résume les titres SeerrCatalog (VF puis secours).
func pseSeerrSignature(vf, fallback []core.RatingKey) string {
	h := sha256.New()
	for _, k := range vf {
		fmt.Fprintf(h, "v%d,", k)
	}
	for _, k := range fallback {
		fmt.Fprintf(h, "f%d,", k)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// pseSeerrChanged relance le rangement des titres SeerrCatalog quand la
// liste a changé depuis le dernier passage.
func (a *App) pseSeerrChanged() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	vf, fallback, err := seerrcatalog.Keys(ctx, a.db)
	if err != nil {
		return
	}
	main, sub, e := requests.Keys(ctx, a.db)
	if e != nil {
		return
	}
	if prev, _ := pseRuntimeOf(a).seerrSig.Load().(string); prev == fmt.Sprint(requests.Load().Enabled)+pseSeerrSignature(vf, fallback)+pseSeerrSignature(main, sub) {
		return
	}
	a.pseLangExemptChanged()
}

// syncPSESeerrCollections range les titres SeerrCatalog : collection
// « SeerrCatalog » (tous) et « SeerrCatalog · VOSTFR » (versions de
// secours, dans la bibliothèque VOSTFR). Sans VF, ils n'apparaissent jamais
// dans Films ni Séries.
func (a *App) syncPSESeerrCollections(ctx context.Context, svc *themes.Service) error {
	if a.collections == nil || svc == nil {
		return nil
	}
	ed, ok := any(a.collections).(themes.Editor)
	if !ok {
		return nil
	}
	vf, fallback, err := seerrcatalog.Keys(ctx, a.db)
	if err != nil {
		return err
	}
	main, sub, err := requests.Keys(ctx, a.db)
	if err != nil {
		return err
	}
	enabled := requests.Load().Enabled
	sig := fmt.Sprint(enabled) + pseSeerrSignature(vf, fallback) + pseSeerrSignature(main, sub)
	if prev, _ := pseRuntimeOf(a).seerrSig.Load().(string); prev == sig {
		return nil
	}
	if err := svc.SyncSeerr(ctx, ed, vf, fallback); err != nil {
		return err
	}
	if enabled {
		main = append(main, vf...)
		sub = append(sub, fallback...)
	}
	if err = svc.SyncNative(ctx, ed, main, sub); err != nil {
		return err
	}
	pseRuntimeOf(a).seerrSig.Store(sig)
	return nil
}
