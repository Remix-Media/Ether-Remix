package debrid

import (
	"context"
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

func TestProtectedHeaderProbeSkipsDebrid(t *testing.T) {
	for _, key := range []string{"PSE_INDEXER_PASSIVE", "PSE_INDEXER_STAGED"} {
		t.Run(key, func(t *testing.T) {
			defer pseenv.Replace(map[string]string{key: "on"})()
			r := newDirectRig(t, config.Debrid{CachedOnly: true})
			rel := r.release("resolve")
			rel.DebridCached = []string{config.DebridRealDebrid}
			if _, ok := r.svc.ProbePayload(t.Context(), rel); ok || r.resolves.Load() != 0 || r.cdnHits.Load() != 0 {
				t.Errorf("background header probe: resolves=%d cdn=%d", r.resolves.Load(), r.cdnHits.Load())
			}
			bg := core.WithUnattendedSearch(t.Context())
			if _, err := r.svc.DirectPayload(bg, rel); !errors.Is(err, core.ErrForegroundOnly) {
				t.Errorf("direct stream probe: %v", err)
			}
			raw, err := r.svc.DirectPayload(core.WithExplicitPlay(t.Context()), rel)
			if err != nil || r.resolves.Load() != 1 || r.cdnHits.Load() != 1 {
				t.Fatalf("playback: %v, resolves=%d cdn=%d", err, r.resolves.Load(), r.cdnHits.Load())
			}
			eng := NewEngine(r.svc, EngineOptions{BlockSize: testBlock, HedgeDelay: -1, Logger: r.svc.log})
			defer eng.Close()
			if _, err := eng.CheckRelease(bg, rel.ID, raw); !errors.Is(err, core.ErrForegroundOnly) || r.cdnHits.Load() != 1 {
				t.Errorf("cached payload health check: %v, cdn=%d", err, r.cdnHits.Load())
			}
		})
	}
}

func TestProtectedPinUpkeepSkipsRealDebrid(t *testing.T) {
	for _, key := range []string{"PSE_INDEXER_PASSIVE", "PSE_INDEXER_STAGED"} {
		t.Run(key, func(t *testing.T) {
			defer pseenv.Replace(map[string]string{key: "on"})()
			f := &rdAccounts{t: t, lists: heldLists()}
			svc, _ := heldService(t, f.start(), rdAccount("rd-a", "key-a"))
			ctx := core.WithBackgroundBudget(t.Context(), func(context.Context, string, string, int64) error { return nil })
			if held, err := svc.HeldTorrents(ctx, []string{hx(1)}); err != nil || held[hx(1)] != HeldUnknown || f.count("key-a") != 0 {
				t.Fatalf("pin upkeep: held=%v, err=%v, calls=%d", held, err, f.count("key-a"))
			}
			if _, err := svc.HeldTorrents(core.WithReleaseHealthCheck(t.Context()), []string{hx(1)}); err != nil || f.count("key-a") != 1 {
				t.Fatalf("manual check: %v, calls=%d", err, f.count("key-a"))
			}
		})
	}
}
