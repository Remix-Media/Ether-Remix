package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/pluginitems"
	"github.com/braedonsaunders/ether/internal/pse/audiobookpath"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/pse/torrentclient"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

type bookReceipt struct {
	Job         debrid.BookJob
	Hash, Voice string
}

func (a *App) bookStreams(ctx context.Context, b requests.Audio) ([]core.KindItem, bool) {
	if !audiobookpath.Streaming() || a.libraries == nil || a.pluginsRT == nil || a.pluginsRT.pluginitems == nil {
		return nil, false
	}
	items := a.pluginsRT.pluginitems
	libs, err := a.libraries.List(ctx)
	if err != nil {
		return nil, true
	}
	var out []core.KindItem
	pending := false
	for _, lib := range libs {
		if lib.Hidden || lib.Source != core.LibraryPlugin {
			continue
		}
		rec, err := items.GetKindByLibrary(ctx, lib.ID)
		if err != nil || rec.Decl.Media != string(core.MediaClassAudiobook) {
			continue
		}
		policy, err := items.LibraryPolicy(ctx, lib)
		if err != nil {
			continue
		}
		loading, err := (&librariesConsole{app: a}).prepareAudiobookSearch(ctx, items, lib, b.Title)
		pending = pending || loading || err != nil
		page, err := items.Search(ctx, pluginitems.SearchQuery{LibraryID: lib.ID, Policy: policy.ForSearch(), Query: b.Title, Limit: 48})
		if err != nil {
			continue
		}
		for _, hit := range page.Items {
			if !hit.Playable || !audioName(hit.Title, b.Title) {
				continue
			}
			if bookAuthor(hit.Fields["authors"], b.Creator) {
				out = append(out, hit)
			}
		}
	}
	return out, pending
}

func bookAuthor(raw json.RawMessage, creator string) bool {
	if strings.TrimSpace(creator) == "" {
		return false
	}
	var authors []struct{ Name string }
	var names []string
	if json.Unmarshal(raw, &authors) == nil {
		for _, a := range authors {
			names = append(names, a.Name)
		}
	} else if json.Unmarshal(raw, &names) != nil {
		return false
	}
	for _, name := range names {
		if audioName(name, creator) {
			return true
		}
	}
	return false
}

func bookMatches(b requests.Audio, name string) bool {
	n := " " + releaseparse.NormalizeTitle(name) + " "
	for _, v := range []string{b.Title, b.Creator} {
		v = releaseparse.NormalizeTitle(v)
		if v == "" || !strings.Contains(n, " "+v+" ") {
			return false
		}
	}
	return true
}

func (a *App) bookReleases(ctx context.Context, b requests.Audio, torrent bool) []core.Release {
	if !audiobookpath.Downloads() || a.indexers == nil || a.debrid == nil {
		return nil
	}
	category := "3030"
	if b.Kind == "ebook" {
		category = "7020"
	}
	var only []string
	for _, ix := range a.cfg.Read().EffectiveIndexers() {
		if ix.Enabled && ix.IsProwlarr() && !ix.UsesBackend() && ix.IsTorrent() == torrent {
			only = append(only, ix.ID)
		}
	}
	if len(only) == 0 {
		return nil
	}
	result, err := a.indexers.SearchWithOptions(ctx, core.SearchRequest{Title: b.Title, Category: category}, core.IndexerSearchOptions{OnlyIndexers: only})
	if err != nil {
		return nil
	}
	var out []core.Release
	for _, r := range result.Releases {
		if !bookMatches(b, r.Name) || r.Size <= 0 || r.Size > 4<<30 || b.Kind == "ebook" && (r.Size > 128<<20 || !strings.Contains(strings.ToLower(r.Name), "epub")) {
			continue
		}
		if torrent && r.Protocol != core.ProtocolTorrent || !torrent && r.Protocol != core.ProtocolUsenet {
			continue
		}
		if r.NZBURL == "" {
			continue
		}
		out = append(out, r)
		if len(out) == 5 {
			break
		}
	}
	return out
}

func hydraBooks() (torrentclient.ClientConf, *torrentclient.QBittorrent, error) {
	cfg := torrentclient.LoadSettings()
	if !cfg.Enabled || !cfg.Download || len(cfg.Clients) == 0 || cfg.Clients[0].Kind != "hydranos" {
		return torrentclient.ClientConf{}, nil, core.ErrDownloadRefused
	}
	c := cfg.Clients[0]
	q, err := torrentclient.NewHydranos(c.URL, c.Key, nil)
	return c, q, err
}

func (a *App) sendBook(ctx context.Context, b requests.Audio, r core.Release, voice string) (bookReceipt, error) {
	var receipt bookReceipt
	if !audiobookpath.Downloads() || a.debrid == nil || !bookMatches(b, r.Name) {
		return receipt, core.ErrDownloadRefused
	}
	protocol := "nzb"
	if r.Protocol == core.ProtocolTorrent {
		protocol = "torrent"
		ctx = core.WithTorrentUpload(ctx)
	} else if r.Protocol != core.ProtocolUsenet || b.Kind != "audiobook" {
		return receipt, core.ErrDownloadRefused
	}
	data, err := a.indexers.FetchNZB(ctx, r)
	if err != nil {
		return receipt, err
	}
	hash := ""
	if protocol == "torrent" {
		meta, err := newznab.ParseTorrent(data)
		if err != nil || r.InfoHash != "" && !strings.EqualFold(meta.InfoHash, r.InfoHash) {
			return receipt, core.ErrWrongContent
		}
		hash = meta.InfoHash
	}
	receipt.Voice = voice
	receipt.Job, err = a.debrid.SubmitBook(ctx, protocol, r.Size, data)
	if errors.Is(err, debrid.ErrStorageFull) && protocol == "torrent" {
		_, q, e := hydraBooks()
		if e != nil {
			return receipt, e
		}
		receipt.Hash = hash
		return receipt, q.AddBook(ctx, data, "Remix Ebooks", "VPN1", hash)
	}
	return receipt, err
}

func (a *App) openSeerrFile(ctx context.Context, r bookReceipt, audio bool) (io.ReadCloser, string, int64, error) {
	if r.Hash == "" {
		return a.debrid.OpenBook(ctx, r.Job, audio)
	}
	c, q, err := hydraBooks()
	if err != nil {
		return nil, "", 0, err
	}
	t, err := q.Get(ctx, r.Hash)
	if err != nil || t == nil || !t.Done {
		return nil, "", 0, core.ErrDownloadQueued
	}
	if t.Category != "Remix Ebooks" {
		return nil, "", 0, core.ErrWrongContent
	}
	files, err := q.Files(ctx, *t)
	if err != nil {
		return nil, "", 0, err
	}
	var chosen torrentclient.File
	for _, f := range files {
		if !debrid.BookFile(f.Path, audio) {
			continue
		}
		if chosen.Path != "" {
			return nil, "", 0, core.ErrWrongContent
		}
		chosen = f
	}
	local, ok := c.Local(chosen.Path)
	if !ok || chosen.Path == "" {
		return nil, "", 0, core.ErrWrongContent
	}
	base := pseenv.Get("PSE_BOOK_MOUNT")
	name, err := filepath.Rel(base, local)
	if err != nil || base == "" || !filepath.IsLocal(name) {
		return nil, "", 0, core.ErrWrongContent
	}
	f, err := os.OpenInRoot(base, name)
	if err != nil {
		return nil, "", 0, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != chosen.Size {
		f.Close()
		return nil, "", 0, core.ErrWrongContent
	}
	return f, name, chosen.Size, nil
}

func (a *App) receiveSeerrFile(ctx context.Context, c requests.Config, s *requests.Service) {
	if !pseenv.StreamFirst() || !audiobookpath.Downloads() || a.debrid == nil {
		return
	}
	jobs, err := s.AudioList(ctx, c, "acquiring")
	if err != nil {
		return
	}
	for i := len(jobs) - 1; i >= 0; i-- {
		b := jobs[i]
		var receipt bookReceipt
		if json.Unmarshal([]byte(b.Receipt), &receipt) != nil {
			continue
		}
		audio := b.Kind == "audiobook"
		if audio && !audiobookpath.Local() {
			continue
		}
		reader, name, size, e := a.openSeerrFile(ctx, receipt, audio)
		if e != nil {
			if errors.Is(e, core.ErrWrongContent) || errors.Is(e, core.ErrDownloadRefused) {
				_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
			}
			continue
		}
		defer reader.Close()
		if size <= 0 || size > 4<<30 || !audio && size > 128<<20 {
			_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
			return
		}
		if audio {
			root := pseenv.Get("PSE_BOOK_AUDIO_ROOT")
			if root == "" || !filepath.IsAbs(root) {
				return
			}
			temp, err := os.CreateTemp(root, ".partial-")
			if err != nil {
				return
			}
			defer os.Remove(temp.Name())
			n, err := io.Copy(temp, io.LimitReader(reader, size+1))
			if closeErr := temp.Close(); err != nil || closeErr != nil || n != size {
				return
			}
			if s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "") != nil {
				return
			}
			target := filepath.Join(root, fmt.Sprintf("SeerrNG-%d%s", b.ID, filepath.Ext(name)))
			if os.Link(temp.Name(), target) != nil {
				return
			}
			a.ownedMedia()
			if pseRuntimeOf(a).local.Scan(ctx) != nil {
				return
			}
			b.State = "uncertain"
			_ = s.MoveAudio(ctx, c, b, "local", b.Receipt, "")
			return
		}
		if receipt.Voice == "" || a.localVoice(ctx, a.audioBooks()) != receipt.Voice {
			return
		}
		data, err := io.ReadAll(io.LimitReader(reader, size+1))
		if err != nil || int64(len(data)) != size {
			return
		}
		worker, transport, err := a.audiobookLocal.Ensure(ctx)
		if err != nil || s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "") != nil {
			return
		}
		job, err := queueSeerrEPUB(ctx, worker, transport, receipt.Voice, data)
		if err == nil {
			b.State = "uncertain"
			_ = s.MoveAudio(ctx, c, b, "conversion", job, receipt.Voice)
		}
		return
	}
}

func (a *App) bookChoices(ctx context.Context, b requests.Audio, stage string, add func(string, audioChoice) error) bool {
	if !pseenv.StreamFirst() || b.Kind == "music" {
		return false
	}
	if b.Kind == "audiobook" && stage == "choices" {
		list, pending := a.bookStreams(ctx, b)
		for _, hit := range list {
			label := "Streaming · " + hit.Title + " · " + b.Creator
			var source string
			if json.Unmarshal(hit.Fields["source"], &source) == nil {
				label += " · " + source
			}
			_ = add(label, audioChoice{Stream: int64(consoleKindItem(hit).Key)})
		}
		if len(list) > 0 || pending {
			return true
		}
	}
	voice := ""
	if b.Kind == "ebook" {
		voice = a.localVoice(ctx, a.audioBooks())
		if voice == "" {
			return true
		}
	}
	if b.Kind == "audiobook" && stage != "torrent" {
		if releases := a.bookReleases(ctx, b, false); len(releases) > 0 {
			for _, r := range releases {
				_ = add("Usenet · Libnup · "+r.Name, audioChoice{Release: &r})
			}
			return true
		}
	}
	if releases := a.bookReleases(ctx, b, true); len(releases) > 0 {
		for _, r := range releases {
			_ = add("Libnup / VPN1 · "+r.Name, audioChoice{Release: &r, Voice: voice})
		}
		return true
	}
	return false
}
