package resolver

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/releasehealth"
)

// resolveQuick keeps discovery, ranking and validation inside each source.
// In particular, neither the feed nor a remembered pin can jump the queue.
func (s *Service) resolveQuick(ctx context.Context, req core.ResolveRequest, profile core.QualityProfile) (*core.Resolution, error) {
	if s.quickSearch == nil {
		return nil, core.ErrNoSources
	}
	ctx = context.WithValue(ctx, requestBookkeepingKey{}, true)
	cfg := s.resolverCfg().SourceOrder.Quick
	// A manual preference or old pin must not relax mandatory filters or
	// select a source before the earlier enabled ones have been exhausted.
	req.Prefer, req.PreferredOnly = "", false
	search := s.searchRequest(ctx, req.Title)
	trace := Trace{TitleKey: req.Title.Key, TitleName: consoleTitleName(req.Title), Profile: profile.Name, At: s.now(), Failover: len(req.Exclude) > 0 || len(req.ExcludeReleases) > 0,
		ClientID: req.Client.ClientID, Speculative: core.IsSpeculative(ctx) || core.SpeculativeIndexerWork(ctx)}
	if req.User != nil {
		trace.UserID = req.User.ID
	}
	trace.Limits = &TraceLimits{ProfileMinHeight: profile.MinHeight, ProfileMaxHeight: profile.MaxHeight, ProfileConfiguredMaxHeight: traceConfiguredMaxHeight(profile), ClientMaxHeight: req.Client.MaxHeight, ClientMaxBitrateKbps: req.Client.MaxBitrateKbps, AllowHDR: profile.AllowHDR, AllowDolbyVision: profile.AllowDolbyVision}
	started := time.Now()
	defer func() {
		trace.TotalDuration = time.Since(started)
		if !core.IsSpeculative(ctx) && !channelAvailabilityCheck(ctx) {
			s.logPlayDecision(ctx, &trace)
		}
		s.addTrace(trace)
		s.queueHistory(trace, nil)
	}()
	seenSources := map[string]bool{}
	seen := map[string]bool{}
	var failures []error
	var torrentResults []core.Release
	var torrentErr error
	torrentSearched := false
	order := []string{}
	if !cfg.Explicit {
		cfg.Order = append(append([]string(nil), cfg.Order...), "addons")
	}
	for _, source := range cfg.Order {
		switch source {
		case "alko", "usenet", "debrid", "torrent", "seedstrem", "addons":
			order = append(order, source)
			if source == "addons" {
				order = append(order, "addons-rescue")
			}
		}
	}
	for _, source := range order {
		if seenSources[source] || (s.quickReady != nil && !s.quickReady(source)) {
			continue
		}
		switch source {
		case "alko", "usenet", "debrid", "torrent", "seedstrem", "addons", "addons-rescue":
		default:
			continue
		}
		seenSources[source] = true
		stageSource := source
		if source == "addons-rescue" {
			stageSource = "addons"
		}
		stage := core.WithQuickSource(ctx, stageSource, nil)
		searchStart := time.Now()
		torrentStage := source == "torrent" || source == "debrid"
		var results []core.Release
		var err error
		if torrentStage && torrentSearched {
			results = append([]core.Release(nil), torrentResults...)
			err = torrentErr
		} else {
			results, err = s.quickSearch(stage, search, source, cfg.SeedstremID)
			if torrentStage {
				torrentSearched = true
				torrentResults = append([]core.Release(nil), results...)
				torrentErr = err
			}
		}
		trace.SearchDuration += time.Since(searchStart)
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failures = append(failures, err)
		}
		trace.Discovery = append(trace.Discovery, DiscoveryTrace{Path: "quick:" + source, Count: len(results), Rescue: stageSource == "addons"})
		eligible := make([]core.Release, 0, len(results))
		for _, r := range s.normalizeSearchResults(search, results) {
			// The same hash may still work on the local client after a debrid miss.
			key := r.ID
			if source == "debrid" {
				key = "debrid:" + key
			}
			if seen[key] || !quickReleaseAllowed(stageSource, r) {
				continue
			}
			seen[key] = true
			eligible = append(eligible, r)
		}
		s.rememberReleases(req.Title, eligible)
		candidates, _, err := s.rankCandidates(stage, req, search, profile, eligible, &trace, "")
		if err != nil {
			failures = append(failures, err)
			continue
		}
		strict := candidates[:0]
		for _, c := range candidates {
			if c.fallback || c.belowScore || !c.langOK {
				trace.Candidates[c.trace].Rejected = true
				trace.Candidates[c.trace].Reason = "quick mode: language or quality requirements not met"
				continue
			}
			if source == "usenet" {
				// Use the same title for validation and queueing even if
				// the playback policy changes during a read-only probe.
				c.rel.QueueTitleKey = req.Title.Key
			}
			strict = append(strict, c)
		}
		candidates = strict
		if pseenv.StreamFirst() && stageSource == "addons" {
			sort.SliceStable(candidates, func(i, j int) bool { return streamPriority(candidates[i].rel) < streamPriority(candidates[j].rel) })
		}
		if source == "usenet" && pseenv.StreamFirst() && !cfg.AllowQueue {
			// Validation may still follow an existing NZB, even when another
			// account permits submissions but this playback policy does not.
			stage = core.WithoutDownloadQueue(stage)
		}
		// The ordinary bounded validator retains download guards, health caches,
		// network policy and compatibility checks. No cross-source preparation.
		index, payload, err := s.validateCandidates(stage, candidates, &trace, 1)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Streaming retains its normal ranking. Only when a queue is needed,
		// prefer an existing selection that still passes the active filters.
		if index < 0 && len(candidates) > 1 && (source == "usenet" || source == "torrent") && pseenv.StreamFirst() {
			s.preferQueuedSelection(req.Title.Key, candidates)
		}
		if index < 0 && source == "torrent" && (!cfg.Explicit || cfg.AllowQueue) && core.PlaybackIntent(ctx) && !core.NoDownloadQueue(ctx) { // PSE-HOOK: recherche sans file de téléchargement - voir docs/pse/FORK.fr.md
			if queuedIndex, queuedPayload, queuedErr, handled := s.uncachedOutcome(stage, candidates, eligible, &trace); handled {
				index, payload, err = queuedIndex, queuedPayload, queuedErr
			}
		}
		if errors.Is(err, core.ErrSubmissionUncertain) || errors.Is(err, core.ErrDownloadWaiting) || errors.Is(err, core.ErrDownloadQueued) || errors.Is(err, context.Canceled) {
			return nil, err
		}
		if index < 0 && source == "usenet" && pseenv.StreamFirst() && cfg.AllowQueue && core.PlaybackIntent(stage) && !core.NoDownloadQueue(stage) && len(candidates) > 0 {
			rel := candidates[0].rel
			ct := &trace.Candidates[candidates[0].trace]
			if queue, ok := s.indexer.(interface {
				QueueUsenet(context.Context, core.Release) ([]byte, error)
			}); ok && s.quickUsenetQueueAllowed(stage, rel, ct.err) {
				if s.releaseHealth != nil && !core.IsOwnerPinnedRelease(stage, rel.ID) {
					stage = debrid.WithOriginalUsenetCheck(stage, s.checkReleaseChoice)
				}
				if data, e := queue.QueueUsenet(stage, rel); e == nil {
					// The Libnup payload supersedes the failed native attempt.
					// No health result for the descriptor applies to this file.
					ct.Attempted, ct.Rejected, ct.Healthy = true, false, true
					ct.err, ct.Reason = nil, ""
					ct.HealthChecked, ct.reusedVerified, ct.stagedHealth, ct.HealthDuration = false, false, nil, 0
					index, payload, err = 0, data, nil
				} else if ctx.Err() != nil {
					return nil, ctx.Err()
				} else if !canSkipUsenet(e) {
					return nil, e
				} else {
					failures = append(failures, e)
				}
			}
		}
		if index >= 0 && err == nil {
			trace.Err = ""
			trace.Routing = "quick:" + stageSource
			return s.acceptResolution(stage, req.Title.Key, candidates, index, payload, &trace), nil
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	trace.Err = "quick sources exhausted"
	return nil, errors.Join(append(failures, core.ErrNotAvailable)...)
}

// A completed job can return without fetching the original descriptor. It
// replaces native delivery, not a local rejection or a negative NZB verdict.
func (s *Service) quickUsenetQueueAllowed(ctx context.Context, rel core.Release, err error) bool {
	if errors.Is(err, core.ErrReleaseRejected) || errors.Is(err, releasehealth.ErrBlocked) ||
		errors.Is(err, core.ErrWrongContent) || errors.Is(err, core.ErrUnauthorized) ||
		errors.Is(err, core.ErrPolicyUnconfirmed) || errors.Is(err, core.ErrPlaybackContentPolicy) ||
		errors.Is(err, core.ErrContentRating) || errors.Is(err, core.ErrForegroundOnly) {
		return false
	}
	if core.IsOwnerPinnedRelease(ctx, rel.ID) {
		return true
	}
	if s.isBadRelease(rel) || s.rejectedFor(rel.QueueTitleKey, rel) {
		return false
	}
	// Validation may have learned a content identity after ranking.
	urlKey, hash, contentID := s.usenetVerdictKeys(rel, nil)
	verdict, ok := s.usenetVerdicts.Lookup(s.now(), urlKey, hash, contentID)
	return !ok || verdict.Available
}

func (s *Service) preferQueuedSelection(title core.RatingKey, candidates []candidate) {
	queues, ok := s.indexer.(interface {
		QueuedSelection(core.RatingKey) func(core.Release) bool
	})
	if !ok {
		return
	}
	match := queues.QueuedSelection(title)
	if match == nil {
		return
	}
	for i, c := range candidates {
		if match(c.rel) {
			copy(candidates[1:i+1], candidates[:i])
			candidates[0] = c
			return
		}
	}
}

func canSkipUsenet(err error) bool {
	// Joined errors can carry a provider status from a follow-up GET.
	// An accepted or ambiguous submission always takes precedence.
	if errors.Is(err, context.Canceled) || errors.Is(err, core.ErrSubmissionUncertain) || errors.Is(err, core.ErrDownloadWaiting) || errors.Is(err, core.ErrDownloadQueued) {
		return false
	}
	return errors.Is(err, core.ErrNotSubmitted) || errors.Is(err, core.ErrNotAvailable) || errors.Is(err, debrid.ErrStorageFull)
}

// Only use source metadata. An addon URL may contain credentials.
func streamPriority(r core.Release) int {
	label := strings.ToLower(r.Indexer + " " + r.StreamProvider + " " + r.StreamOrigin)
	if strings.Contains(label, "lumio") || strings.Contains(label, "streamfusion") {
		return 0
	}
	return 1
}

func quickReleaseAllowed(source string, r core.Release) bool {
	switch source {
	case "alko":
		return strings.HasPrefix(r.ID, "sfr-alko:") && core.IsVerifiedFile(r) && r.InfoHash == "" && r.MagnetURL == ""
	case "usenet":
		return r.Protocol == core.ProtocolUsenet
	case "debrid":
		return r.Protocol == core.ProtocolTorrent
	case "torrent":
		// Magnet sans tracker, torrents privés non signalés : StreamFusion ne sert
		// que par debrid, jamais par le client BitTorrent natif.
		return r.Protocol == core.ProtocolTorrent && r.IndexerID != core.SFRSearchIndexerID // PSE-HOOK: StreamFusion jamais par le client torrent natif — voir docs/pse/FORK.fr.md
	case "seedstrem":
		return r.Protocol == core.ProtocolHTTP && r.StreamURL != "" && r.StreamDebrid == ""
	case "addons":
		if pseenv.StreamFirst() {
			return r.Protocol == core.ProtocolHTTP && r.StreamURL != "" && !r.AddonMarkedUncached() && r.StreamDebrid == ""
		}
		return true
	}
	return false
}
