package newznab

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/store"
)

// A Prowlarr quota is per upstream feed over the last hour/day, not per
// Ether row or UTC date. The daily ledger and the provider's own reports
// remain independent gates. A reservation is durable before dispatch.
// Only an explicitly unsent request returns its slot.
func init() {
	store.Register("newznab_prowlarr", 1, `
 CREATE TABLE newznab_prowlarr_accounts (account TEXT PRIMARY KEY);
 CREATE TABLE newznab_prowlarr_events (
   token TEXT PRIMARY KEY, account TEXT NOT NULL, at_ns BIGINT NOT NULL,
   kind TEXT NOT NULL, background INTEGER NOT NULL, units INTEGER NOT NULL
 );
 CREATE INDEX newznab_prowlarr_events_by_feed ON newznab_prowlarr_events(account,at_ns);
 CREATE INDEX newznab_prowlarr_events_expiry ON newznab_prowlarr_events(at_ns);
 `)
}

type prowlarrWindow struct {
	key                                              string
	hours, queries, grabs, share, totalUTC, grabsUTC int
	ids, activeImports                               []string
}

func windowFor(cfg config.Indexer) prowlarrWindow {
	if !cfg.IsProwlarr() {
		return prowlarrWindow{}
	}
	return importedWindow(cfg)
}

func importedWindow(cfg config.Indexer) prowlarrWindow {
	q, g, h := cfg.ProwlarrWindow()
	w := prowlarrWindow{key: windowKey(cfg), hours: h, queries: q, grabs: g, share: cfg.ProwlarrBackgroundLimit(), grabsUTC: cfg.DailyGrabs, ids: []string{indexerIDFor(cfg)}}
	if cfg.IsProwlarr() && cfg.Enabled && !cfg.ProwlarrTagStopped && cfg.ID != "" {
		w.activeImports = []string{cfg.ID}
	}
	if !cfg.UnlimitedDailyLimit {
		w.totalUTC = cfg.DailyLimit
	}
	return w
}

// Canonicalize host, default ports and API suffixes. Neither a key rotation
// nor another local ID for the same feed must reset its quota.
func windowKey(cfg config.Indexer) string {
	raw, _ := windowEndpoint(cfg)
	return "prowlarr-window-" + prowlarrScope(raw)
}

func windowEndpoint(cfg config.Indexer) (feed, base string) {
	raw := paceKey(cfg.URL, cfg.URL)
	if raw == "" {
		return "id:" + indexerIDFor(cfg), ""
	}
	if idx := strings.LastIndexByte(raw, '/'); idx > 0 {
		if n, err := strconv.Atoi(raw[idx+1:]); err == nil && n > 0 {
			base = strings.TrimSuffix(raw[:idx], "/api/v1/indexer")
			return base + "/" + strconv.Itoa(n), base
		}
	}
	return raw, ""
}

type prowlarrWindows struct {
	mu        sync.Mutex
	policies  map[string]prowlarrWindow
	events    map[string][]windowEvent // only for a Manager without a database
	cooldowns map[string]time.Time
}

// A manually entered alias can point at an already imported proxy endpoint.
// Merge only the limits, without changing either row's configuration.
func (p *prowlarrWindows) configure(cfgs []config.Indexer) {
	policies := map[string]prowlarrWindow{}
	for _, cfg := range cfgs {
		if !cfg.IsProwlarr() {
			continue
		}
		w := windowFor(cfg)
		if old, ok := policies[w.key]; ok {
			w.queries = lowerLimit(w.queries, old.queries)
			w.grabs = lowerLimit(w.grabs, old.grabs)
			if old.hours == 0 || w.hours == 0 {
				w.hours = 0
			} else {
				w.hours = max(old.hours, w.hours)
			}
			w.share = min(old.share, w.share)
			w.totalUTC = lowerLimit(w.totalUTC, old.totalUTC)
			w.grabsUTC = lowerLimit(w.grabsUTC, old.grabsUTC)
			w.ids = append(w.ids, old.ids...)
			w.activeImports = append(w.activeImports, old.activeImports...)
		}
		policies[w.key] = w
	}
	if len(policies) > 0 {
		for _, cfg := range cfgs {
			if cfg.IsProwlarr() || cfg.UsesBackend() {
				continue
			}
			key := windowKey(cfg)
			if w, ok := policies[key]; ok {
				if !cfg.UnlimitedDailyLimit && cfg.DailyLimit > 0 {
					w.totalUTC = lowerLimit(w.totalUTC, cfg.DailyLimit)
					w.share = min(w.share, cfg.DailyLimit/20)
				}
				w.grabsUTC = lowerLimit(w.grabsUTC, cfg.DailyGrabs)
				w.ids = append(w.ids, indexerIDFor(cfg))
				policies[key] = w
			}
		}
	}
	p.mu.Lock()
	p.policies = policies
	p.mu.Unlock()
}

func (c *Client) prowlarrWindow(cfg config.Indexer) prowlarrWindow {
	if c.hosts != nil && !cfg.UsesBackend() {
		p := &c.hosts.windows
		p.mu.Lock()
		var w prowlarrWindow
		if len(p.policies) > 0 {
			w = p.policies[windowKey(cfg)]
		}
		p.mu.Unlock()
		if w.key != "" {
			return w
		}
		// A numeric feed entered manually before the first sync is still
		// a Prowlarr feed. Its upstream allowance remains unknown.
		c.cfgMu.RLock()
		purl := c.prowlarrURL
		c.cfgMu.RUnlock()
		if !cfg.IsProwlarr() && purl != "" {
			if _, base := windowEndpoint(cfg); base != "" && base == paceKey(purl, purl) {
				return importedWindow(cfg)
			}
		}
	}
	return windowFor(cfg)
}

type windowEvent struct {
	token, kind string
	at          int64
	bg          bool
	units       int
}

type windowCounts struct{ hits, grabs, background, totalUTC, grabsUTC int }

func (w prowlarrWindow) cutoff(now time.Time) int64 {
	// With no unit, enforce any stated limit over the longest window.
	if w.hours == 1 {
		return now.Add(-time.Hour).UnixNano()
	}
	return now.Add(-24 * time.Hour).UnixNano()
}

// Caps replaces the original purpose. Recover it for the passive and
// staged checks, including warm-ups and rescues without a playback intent.
func protectedProwlarrWork(ctx context.Context) bool {
	if caller, _, caps := capsRequest(ctx); caps {
		ctx = caller
	}
	return pseenv.ProtectedWork(ctx)
}

func (c *Client) effectiveWindow(cfg config.Indexer) prowlarrWindow {
	w := c.prowlarrWindow(cfg)
	if w.share > 0 {
		if n := c.reportedLimit("hit"); n > 0 {
			w.share = min(w.share, n/20)
		}
	}
	return w
}

func (c *Client) windowUsage(ctx context.Context, w prowlarrWindow, now time.Time) (windowCounts, error) {
	if c.db != nil {
		return w.counts(ctx, c.db, now)
	}
	p := &c.hosts.windows
	p.mu.Lock()
	defer p.mu.Unlock()
	return w.memoryCounts(p.events[w.key], now), nil
}

func (w prowlarrWindow) check(n windowCounts, kind string, bg bool) error {
	exceeded := w.totalUTC > 0 && n.totalUTC >= w.totalUTC
	if kind == "grab" {
		exceeded = exceeded || (w.grabs > 0 && n.grabs >= w.grabs) || (w.grabsUTC > 0 && n.grabsUTC >= w.grabsUTC)
	} else {
		exceeded = exceeded || (w.queries > 0 && n.hits >= w.queries)
	}
	if bg && (w.share == 0 || kind == "grab" || n.background >= w.share) {
		return fmt.Errorf("Prowlarr background allowance: %w: %w: %w", errLocalBudget, errSpeculativeShare, core.ErrBudgetExhausted)
	}
	if exceeded {
		return fmt.Errorf("Prowlarr rolling allowance: %w: %w", errLocalBudget, core.ErrBudgetExhausted)
	}
	return nil
}

func (w prowlarrWindow) memoryCounts(events []windowEvent, now time.Time) windowCounts {
	var n windowCounts
	cutoff, day := w.cutoff(now), now.UTC().Truncate(24*time.Hour).UnixNano()
	for _, e := range events {
		if e.at >= day {
			n.totalUTC += e.units
			if e.kind == "grab" {
				n.grabsUTC += e.units
			}
		}
		if e.at <= cutoff {
			continue
		}
		if e.kind == "grab" {
			n.grabs += e.units
		} else {
			n.hits += e.units
		}
		if e.bg {
			n.background += e.units
		}
	}
	return n
}

func (p *prowlarrWindows) reserve(w prowlarrWindow, now time.Time, e windowEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.events == nil {
		p.events = map[string][]windowEvent{}
	}
	events := p.events[w.key]
	keep := events[:0]
	for _, old := range events {
		if old.at > now.Add(-24*time.Hour).UnixNano() {
			keep = append(keep, old)
		}
	}
	p.events[w.key] = keep
	if err := w.check(w.memoryCounts(keep, now), e.kind, e.bg); err != nil {
		return err
	}
	p.events[w.key] = append(keep, e)
	return nil
}

func (p *prowlarrWindows) refund(w prowlarrWindow, token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	events := p.events[w.key]
	for i, e := range events {
		if e.token == token {
			p.events[w.key] = append(events[:i], events[i+1:]...)
			return
		}
	}
}

const rollingCountsSQL = `
 SELECT COALESCE(SUM(CASE WHEN at_ns>? AND kind='hit' THEN units ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN at_ns>? AND kind='grab' THEN units ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN at_ns>? AND background=1 THEN units ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN at_ns>=? THEN units ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN at_ns>=? AND kind='grab' THEN units ELSE 0 END),0)`

// The previous ledger has second resolution. Round to the end of the
// second for the rolling allowance so an old charge cannot expire early.
const previousRequestsSQL = `
    (at+1)*1000000000-1 AS at_ns, CASE WHEN kind='grab' THEN 'grab' ELSE 'hit' END AS kind,
    background,count AS units FROM newznab_request_usage WHERE indexer_id=? AND at>=?`

func (w prowlarrWindow) counts(ctx context.Context, db budgetQueryer, now time.Time) (windowCounts, error) {
	var n windowCounts
	cutoff, day := w.cutoff(now), now.UTC().Truncate(24*time.Hour).UnixNano()
	err := db.QueryRowContext(ctx, rollingCountsSQL+`
 FROM newznab_prowlarr_accounts a LEFT JOIN newznab_prowlarr_events e ON a.account=e.account AND e.at_ns>=?
 WHERE a.account=? GROUP BY a.account`, cutoff, cutoff, cutoff, day, day, min(day, cutoff), w.key).Scan(&n.hits, &n.grabs, &n.background, &n.totalUTC, &n.grabsUTC)
	if err != sql.ErrNoRows {
		return n, err
	}
	// A read-only report can precede the first admission after an upgrade.
	// Reflect the same history the writer will import without creating rows.
	for _, id := range w.ids {
		var old windowCounts
		err := db.QueryRowContext(ctx, rollingCountsSQL+` FROM (SELECT `+previousRequestsSQL+`) AS previous`, cutoff, cutoff, cutoff, day, day, id, now.Add(-24*time.Hour).Unix()).Scan(&old.hits, &old.grabs, &old.background, &old.totalUTC, &old.grabsUTC)
		if err != nil {
			return n, err
		}
		n.hits += old.hits
		n.grabs += old.grabs
		n.background += old.background
		n.totalUTC += old.totalUTC
		n.grabsUTC += old.grabsUTC
	}
	return n, nil
}

func (w prowlarrWindow) charge(ctx context.Context, tx *sql.Tx, now time.Time, e windowEvent) error {
	// Serialize aliases and dates on the same row, including when two nodes
	// reserve the last slot at the same time.
	r, err := tx.ExecContext(ctx, "INSERT INTO newznab_prowlarr_accounts(account) VALUES(?) ON CONFLICT DO NOTHING", w.key)
	if err != nil {
		return err
	}
	inserted, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 0 {
		if _, err = tx.ExecContext(ctx, "UPDATE newznab_prowlarr_accounts SET account=account WHERE account=?", w.key); err != nil {
			return err
		}
	} else {
		// Carry over the last day's recorded traffic after upgrading. The snapshot
		// is seeded once, never added again to the newly recorded reservations.
		for _, id := range w.ids {
			_, err = tx.ExecContext(ctx, `INSERT INTO newznab_prowlarr_events(token,account,at_ns,kind,background,units)
   SELECT ? || ':' || CAST(at AS TEXT) || ':' || kind || ':' || CAST(background AS TEXT),?,
    `+previousRequestsSQL, e.token+":"+prowlarrScope(id), w.key, id, now.Add(-24*time.Hour).Unix())
			if err != nil {
				return err
			}
		}
	}
	n, err := w.counts(ctx, tx, now)
	if err != nil {
		return err
	}
	if err = w.check(n, e.kind, e.bg); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO newznab_prowlarr_events(token,account,at_ns,kind,background,units) VALUES(?,?,?,?,?,1)", e.token, w.key, e.at, e.kind, store.BoolInt(e.bg))
	return err
}
