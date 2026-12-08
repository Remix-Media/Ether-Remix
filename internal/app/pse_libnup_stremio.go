package app

import (
	"context"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/stremio"
	"net/url"
	"path"
	"strings"
	"time"
)

// ResolveLibnupStremio resolves only the selected account item and original file.
func (a *App) libnupStremio(ctx context.Context, cfg config.DebridProvider, r core.Release, wanted debrid.File) (debrid.Payload, error) {
	manifest := ""
	for _, ix := range a.cfg.Get().Indexers {
		if ix.ID == cfg.Libnup.StremioSourceID && ix.Enabled && ix.IsStremio() {
			manifest = ix.URL
			break
		}
	}
	if manifest == "" {
		return debrid.Payload{}, core.ErrNoSources
	}
	item, _, ok := strings.Cut(wanted.ID, "_")
	if !ok {
		return debrid.Payload{}, core.ErrNotAvailable
	}
	ctx = egress.WithSourceProxy(ctx, cfg.Proxy)
	client := egress.SourceClient(egress.Client(egress.CapStremio, 20*time.Second), cfg.Proxy)
	streams, err := stremio.LibnupAccountStreams(ctx, client, manifest, item)
	if err != nil {
		return debrid.Payload{}, core.ErrNotAvailable
	}
	expected := path.Base(strings.ReplaceAll(wanted.Path, "\\", "/"))
	var matching []stremio.Stream
	for _, stream := range streams {
		if stream.URL == "" || !strings.Contains(strings.ToLower(stream.Name), "original") {
			continue
		}
		filename := path.Base(strings.ReplaceAll(stream.BehaviorHints.Filename, "\\", "/"))
		if !strings.EqualFold(filename, expected) && !strings.Contains(strings.ToLower(stream.Title), strings.ToLower(expected)) {
			continue
		}
		u, err := url.Parse(stream.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			continue
		}
		matching = append(matching, stream)
	}
	if len(matching) != 1 {
		return debrid.Payload{}, core.ErrNotAvailable
	}
	base, err := stremio.BaseURL(manifest)
	if err != nil {
		return debrid.Payload{}, core.ErrNotAvailable
	}
	candidate := core.Release{ID: r.ID, Name: r.Name, FileName: expected, Size: wanted.Size, Protocol: core.ProtocolHTTP, StreamURL: matching[0].URL, StreamOrigin: base.Scheme + "://" + base.Host, Target: r.Target}
	raw, err := a.debrid.DirectPayload(ctx, candidate)
	if err != nil {
		return debrid.Payload{}, core.ErrNotAvailable
	}
	p, err := debrid.DecodePayload(raw)
	if err != nil {
		return p, err
	}
	p.PlaybackMode = "stremio"
	p.StreamProvider = "libnup"
	return p, nil
}
