package collections

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/extend"
	"github.com/braedonsaunders/ether/internal/newznab"
)

type rssKind struct{}

func (rssKind) ID() string                { return "rss" }
func (rssKind) MinRefresh() time.Duration { return time.Hour }
func (rssKind) Describe() KindDescribe {
	return KindDescribe{Label: extend.T("RSS feeds"), Hint: extend.T("Discover films and series from a release feed; playback uses your configured sources"), Icon: "rss", Order: 25, Editor: "rss", Defaults: `{"url":""}`, MediaTypes: []string{"movie", "show", "mixed"}, Params: []extend.ParamField{
		{Name: "url", Kind: "text", Label: extend.T("RSS feed URL"), Required: true},
		{Name: "label", Kind: "text", Label: extend.T("Feed name")},
	}}
}
func validRSSURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}
func (rssKind) Validate(ve *ValidationError, path string, src core.CollectionSource) {
	if !config.IsSealed(src.URL) && !validRSSURL(src.URL) {
		ve.add(path+".url", "use an HTTP(S) RSS feed URL without userinfo or fragment")
	}
	if src.RSSProxy != nil {
		p := *src.RSSProxy
		if config.IsSealed(p.URL) {
			p.URL = "https://saved.invalid"
		}
		if newznab.ValidateRSSProxy(p) != nil {
			ve.add(path+".rssProxy", "invalid RSS proxy settings")
		}
	}
	if src.MaxItems < 0 || src.MaxItems > 500 {
		ve.add(path+".maxItems", "use at most 500 entries per feed")
	}
}

// RSSSourceID is an opaque origin identity; neither credentials nor URL paths
// may be exposed to clients, release diagnostics or event logs.
func RSSSourceID(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return "rss:" + hex.EncodeToString(h[:])
}
func (s *Service) rssURL(src core.CollectionSource) (string, error) {
	raw, _, err := config.OpenWith(s.sealer, src.URL, "collections", "rss-url")
	if err != nil || !validRSSURL(raw) {
		return "", fmt.Errorf("RSS URL unavailable; enter the feed URL again")
	}
	return raw, nil
}
func (s *Service) rssProxy(src core.CollectionSource) (core.RSSProxy, error) {
	if src.RSSProxy == nil {
		return core.RSSProxy{}, nil
	}
	p := *src.RSSProxy
	if p.Mode == "" || p.Mode == "direct" {
		return core.RSSProxy{Mode: p.Mode}, nil
	}
	var err error
	p.URL, _, err = config.OpenWith(s.sealer, p.URL, "collections", "rss-proxy-url")
	if err != nil {
		return p, fmt.Errorf("RSS proxy unavailable")
	}
	p.Auth, _, err = config.OpenWith(s.sealer, p.Auth, "collections", "rss-proxy-auth", p.Mode, p.URL)
	if err != nil {
		return p, fmt.Errorf("RSS proxy unavailable")
	}
	return p, newznab.ValidateRSSProxy(p)
}

func rssRoutedIndexer(raw, label string, p core.RSSProxy) config.Indexer {
	cfg := rssIndexer(raw, label)
	if p.Mode != "" {
		data, _ := json.Marshal(p)
		cfg.ID = RSSSourceID(raw + "\n" + string(data))
	}
	return cfg
}

func (s *Service) sealRSSSources(sp core.CollectionSpec) (core.CollectionSpec, error) {
	sp = cloneSpec(sp)
	for i, src := range sp.Sources {
		if src.Kind != "rss" {
			continue
		}
		raw, err := s.rssURL(src)
		if err != nil {
			return sp, err
		}
		proxy, err := s.rssProxy(src)
		if err != nil {
			return sp, err
		}
		if !config.IsSealed(src.URL) {
			sp.Sources[i].URL, err = config.SealWith(s.sealer, raw, "collections", "rss-url")
			if err != nil {
				return sp, err
			}
		}
		if src.RSSProxy != nil {
			if proxy.Auth != "" && config.IsSealed(src.RSSProxy.Auth) {
				proxy.Auth = src.RSSProxy.Auth
			} else {
				proxy.Auth, err = config.SealWith(s.sealer, proxy.Auth, "collections", "rss-proxy-auth", proxy.Mode, proxy.URL)
			}
			if err != nil {
				return sp, err
			}
			if proxy.URL != "" && config.IsSealed(src.RSSProxy.URL) {
				proxy.URL = src.RSSProxy.URL
			} else {
				proxy.URL, err = config.SealWith(s.sealer, proxy.URL, "collections", "rss-proxy-url")
			}
			if err != nil {
				return sp, err
			}
			sp.Sources[i].RSSProxy = &proxy
		}
	}
	return sp, nil
}

// Shared between playback and background indexing. Only enabled, server-owned
// collections may supply retained references. The route is part of each ID.
func (s *Service) walkRSSOrigins(ctx context.Context, visit func(config.Indexer, core.RSSProxy) bool) error {
	rows, err := s.loadRows(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if bool(row.spec.Disabled) || row.owner != 0 {
			continue
		}
		for _, src := range row.spec.Sources {
			if src.Kind != "rss" {
				continue
			}
			raw, err := s.rssURL(src)
			if err != nil {
				continue
			}
			proxy, err := s.rssProxy(src)
			if err != nil {
				continue
			}
			cfg := rssRoutedIndexer(raw, src.Label, proxy)
			if !visit(cfg, proxy) {
				return nil
			}
		}
	}
	return nil
}

// RSSSourceIDs exposes opaque identities only, never the URLs or proxy settings.
func (s *Service) RSSSourceIDs(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.walkRSSOrigins(ctx, func(cfg config.Indexer, _ core.RSSProxy) bool {
		ids = append(ids, cfg.ID)
		return true
	})
	return ids, err
}

func (s *Service) rssOrigin(ctx context.Context, id string) (config.Indexer, core.RSSProxy, bool) {
	var origin config.Indexer
	var route core.RSSProxy
	_ = s.walkRSSOrigins(ctx, func(cfg config.Indexer, proxy core.RSSProxy) bool {
		if cfg.ID != id {
			return true
		}
		origin, route = cfg, proxy
		return false
	})
	return origin, route, origin.ID != ""
}

func (s *Service) RSSIndexer(ctx context.Context, id string) (config.Indexer, bool) {
	cfg, _, ok := s.rssOrigin(ctx, id)
	return cfg, ok
}

// RSSClient preserves the feed's route when a retained NZB is requested later.
func (s *Service) RSSClient(ctx context.Context, id string) *newznab.Client {
	cfg, proxy, ok := s.rssOrigin(ctx, id)
	if !ok {
		return nil
	}
	return s.newRSSClient(cfg, proxy)
}

// WithRSSIndexers shares upstream limits with feeds configured as collections.
func WithRSSIndexers(m *newznab.Manager) Option {
	return func(s *Service) { s.opts.rssIndexers = m }
}

func (s *Service) newRSSClient(cfg config.Indexer, proxy core.RSSProxy) *newznab.Client {
	var opts newznab.Options
	if m := s.opts.rssIndexers; m != nil {
		opts = m.RSSOptions()
	}
	opts.HTTPClient, opts.RSSProxy = s.opts.httpClient, proxy
	return newznab.New(cfg, s.db, opts)
}
func rssIndexer(raw, label string) config.Indexer {
	if strings.TrimSpace(label) == "" {
		label = "RSS"
	}
	return config.Indexer{ID: RSSSourceID(raw), Name: label, URL: raw, Enabled: true}
}
func WithRSSRetain(fn func(context.Context, core.Title, []core.Release) error) Option {
	return func(s *Service) { s.opts.rssRetain = fn }
}
func (rssKind) Gather(g *Gather) {
	raw, err := g.Svc.rssURL(g.Src)
	if err != nil {
		g.Fail(err)
		return
	}
	proxy, err := g.Svc.rssProxy(g.Src)
	if err != nil {
		g.Fail(err)
		return
	}
	client := g.Svc.newRSSClient(rssRoutedIndexer(raw, g.Src.Label, proxy), proxy)
	rs, err := client.ReadRSS(g.Ctx)
	if err != nil {
		g.Fail(err)
		return
	}
	limit := 100
	if g.Src.MaxItems > 0 {
		limit = g.Src.MaxItems
	}
	if IsPreview(g.Ctx) {
		limit = min(limit, PreviewItems)
	}
	if len(rs) > limit {
		g.Warn("RSS feed limited to %d releases per refresh", limit)
		rs = rs[:limit]
	}
	g.Res.rssDates = map[core.RatingKey]int64{}
	g.Res.rssReleases = map[core.RatingKey][]core.Release{}
	// One metadata lookup per distinct work, while retaining every release of it.
	type match struct{ title *core.Title }
	matched := map[string]match{}
	for _, r := range rs {
		if g.Ctx.Err() != nil {
			g.Fail(g.Ctx.Err())
			return
		}
		if r.Category > 0 && r.Category/1000 != 2 && r.Category/1000 != 5 {
			continue
		}
		typ := "movie"
		if len(r.Info.Seasons) > 0 || len(r.Info.Episodes) > 0 || r.Info.FullSeason || r.Category/1000 == 5 || r.TitleIDs.TVDB > 0 {
			typ = "show"
		}
		if g.Spec.MediaType != "mixed" && g.Spec.MediaType != typ {
			continue
		}
		ref := ExternalRef{Type: typ, TMDB: r.TitleIDs.TMDB, IMDB: r.TitleIDs.IMDB, TVDB: r.TitleIDs.TVDB, Title: r.Info.Title, Year: r.Info.Year}
		if ref.TMDB == 0 && ref.IMDB == "" && ref.TVDB == 0 && (ref.Title == "" || (typ == "movie" && ref.Year == 0)) {
			g.Warn("An RSS release could not be identified reliably")
			continue
		}
		identity := fmt.Sprintf("%s|%d|%s|%d|%s|%d", typ, ref.TMDB, ref.IMDB, ref.TVDB, ref.Title, ref.Year)
		m, seen := matched[identity]
		if !seen {
			ts, _ := g.ResolveExternal("RSS", []ExternalRef{ref}, 0)
			if len(ts) == 1 {
				t := ts[0]
				m.title = &t
			}
			matched[identity] = m
		}
		if m.title == nil {
			continue
		}
		key := m.title.Key
		if d := r.PubDate.Unix(); !r.PubDate.IsZero() && d > g.Res.rssDates[key] {
			g.Res.rssDates[key] = d
		}
		g.Res.rssReleases[key] = append(g.Res.rssReleases[key], r)
	}
}

func WithRSSPublish(fn func(context.Context, core.CollectionSpec) error) Option {
	return func(s *Service) { s.opts.rssPublish = fn }
}
func (s *Service) syncRSSHome(ctx context.Context, sp core.CollectionSpec) error {
	hasRSS := false
	for _, src := range sp.Sources {
		if src.Kind == "rss" {
			hasRSS = true
		}
	}
	if !hasRSS && !sp.RSSHome && sp.RSSCatalog == nil {
		return nil
	}
	if !hasRSS {
		sp.RSSHome = false
		sp.RSSCatalog = nil
	}
	if s.opts.rssPublish != nil {
		if err := s.opts.rssPublish(ctx, sp); err != nil {
			return err
		}
	}
	if p, ok := s.personalScorer().(interface {
		SetRSSHome(context.Context, core.CollectionSpec) error
	}); ok {
		return p.SetRSSHome(ctx, sp)
	}
	return nil
}
