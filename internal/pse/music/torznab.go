package music

import (
	"context"
	"errors"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// IndexerFinder utilise les mêmes clients que les recherches vidéo pour
// partager les limites, les délais de reprise et les règles de connexion.
type IndexerFinder struct {
	Indexers *newznab.Manager
}

func (f *IndexerFinder) FindAlbum(ctx context.Context, query string) ([]TorrentHit, error) {
	releases, err := f.Indexers.SearchMusic(ctx, query)
	if errors.Is(err, core.ErrNoSources) {
		return nil, errors.New("music: aucun indexeur Torznab actif dans Ether")
	}
	if err != nil {
		return nil, err
	}
	hits := make([]TorrentHit, 0, len(releases))
	for i := range releases {
		r := &releases[i]
		h := TorrentHit{Source: r.Indexer, Title: strings.TrimSpace(r.Name), InfoHash: r.InfoHash,
			Magnet: r.TorrentMagnet(), Download: r.NZBURL, Seeders: r.Seeders, Size: r.Size}
		if h.Magnet == "" && newznab.IsMagnetLink(r.GUID) {
			h.Magnet = r.GUID
		}
		if h.InfoHash == "" {
			h.InfoHash = newznab.InfoHashFromMagnet(h.Magnet)
		}
		if h.Magnet == "" && h.InfoHash != "" {
			h.Magnet = newznab.MagnetFor(h.InfoHash, h.Title, nil)
		}
		if h.Magnet == "" && h.Download != "" {
			// Éviter de garder toutes les réponses en mémoire pour un seul
			// candidat restant dans le cache d'un album.
			origin := *r
			h.release = &origin
		}
		hits = append(hits, h)
	}
	return hits, nil
}

// Magnet conserve l'origine établie par le client Torznab. Une URL seule
// ne doit jamais permettre un téléchargement hors du compteur de la source.
func (f *IndexerFinder) Magnet(ctx context.Context, h TorrentHit) (TorrentHit, error) {
	if h.Magnet != "" || h.Download == "" {
		return h, nil
	}
	if pseenv.ProtectedWork(ctx) {
		return h, core.ErrForegroundOnly
	}
	if f.Indexers == nil || h.release == nil || h.release.IndexerID == "" {
		return h, core.ErrNoSources
	}
	r, err := f.Indexers.ResolveTorrent(ctx, *h.release)
	if err != nil {
		return h, err
	}
	h.InfoHash, h.Magnet, h.Download, h.release = r.InfoHash, r.TorrentMagnet(), "", nil
	return h, nil
}
