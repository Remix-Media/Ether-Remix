package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/pluginitems"
	"github.com/braedonsaunders/ether/internal/pse/audiobookpath"
	"github.com/braedonsaunders/ether/internal/pse/audiobooktts"
	"github.com/braedonsaunders/ether/internal/pse/localmedia"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"github.com/braedonsaunders/ether/internal/pse/torrentclient"
	"github.com/braedonsaunders/ether/internal/releaseparse"
	"github.com/braedonsaunders/ether/internal/store"
)

type bookReceipt struct {
	Pending     bool `json:",omitempty"`
	Import      *bookImport
	Job         debrid.BookJob
	Hash, Voice string
	Hydranos    string `json:",omitempty"`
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
		if lib.Hidden || lib.Source != core.LibraryPlugin || !audiobookpath.PlaybackAllowed(lib.PluginID) || !a.localAudiobookLibraryAllowed(ctx, lib) {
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
		query := pluginitems.SearchQuery{LibraryID: lib.ID, Policy: policy.ForSearch(), Query: b.Title, Limit: 48}
		local := strings.HasPrefix(lib.PluginID, localmedia.AudiobookPluginPrefix)
		if local {
			query.Level = "book"
		}
		page, err := items.Search(ctx, query)
		if err != nil {
			pending = true
			continue
		}
		for _, hit := range page.Items {
			if !audioName(hit.Title, b.Title) || !bookAuthor(hit.Fields["authors"], b.Creator) {
				continue
			}
			if local {
				// Local books carry the title and author. Start one edition at
				// its first part even if no chapter title matches the book.
				parts, err := items.Browse(ctx, pluginitems.BrowseQuery{
					LibraryID: lib.ID, ParentRef: hit.Ref, Level: "part", Sort: "index",
					Policy: query.Policy, Limit: 1, NoTotal: true,
				})
				if err != nil {
					pending = true
					continue
				}
				if len(parts.Items) == 0 || parts.Items[0].Index != 1 {
					continue
				}
				title := hit.Title
				hit = parts.Items[0]
				hit.Title = title
			}
			if hit.Playable {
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

// Some indexers ignore the requested category. Never offer an album with
// a matching artist/title as an audiobook. A generic audio category may
// have been supplied by Newznab itself when the feed omitted the category.
func bookEdition(b requests.Audio, r core.Release) bool {
	if r.NZBURL == "" || r.Size <= 0 || r.Size > 4<<30 || !bookMatches(b, r.Name) {
		return false
	}
	if b.Kind == "ebook" {
		return r.Protocol == core.ProtocolTorrent && (r.Category == 0 || r.Category == 7000 || r.Category == 7020) &&
			r.Size <= audiobooktts.MaxEPUBBytes && strings.Contains(strings.ToLower(r.Name), "epub")
	}
	if b.Kind != "audiobook" || (r.Protocol != core.ProtocolUsenet && r.Protocol != core.ProtocolTorrent) {
		return false
	}
	switch r.Category {
	case 3030:
		return true
	case 0, 3000, 7000:
		name := " " + releaseparse.NormalizeTitle(r.Name) + " "
		for _, marker := range []string{"m4b", "audiobook", "audio book", "livre audio", "livre lu"} {
			if strings.Contains(name, " "+marker+" ") {
				return true
			}
		}
	}
	return false
}

func (a *App) bookIndexers(torrent bool) []string {
	var only []string
	for _, ix := range a.cfg.Read().EffectiveIndexers() {
		if ix.Enabled && ix.IsProwlarr() && !ix.UsesBackend() && ix.IsTorrent() == torrent {
			only = append(only, ix.ID)
		}
	}
	return only
}

func (a *App) bookReleases(ctx context.Context, b requests.Audio, torrent bool) []core.Release {
	if !audiobookpath.Downloads() || a.indexers == nil || a.debrid == nil {
		return nil
	}
	if torrent && !a.debrid.CanSubmitLibnup("torrent") || !torrent && !a.debrid.CanDownloadNZB() {
		return nil
	}
	category := "3030"
	if b.Kind == "ebook" {
		category = "7020"
	}
	only := a.bookIndexers(torrent)
	if len(only) == 0 {
		return nil
	}
	result, err := a.indexers.SearchWithOptions(ctx, core.SearchRequest{Title: b.Title, Category: category}, core.IndexerSearchOptions{OnlyIndexers: only})
	if err != nil {
		return nil
	}
	var out []core.Release
	for _, r := range result.Releases {
		if !bookEdition(b, r) || torrent != (r.Protocol == core.ProtocolTorrent) {
			continue
		}
		out = append(out, r)
		if len(out) == 5 {
			break
		}
	}
	return out
}

// Bind the receipt to the configured endpoint and account without
// writing an address or credential to the request table.
func bookTarget(c torrentclient.ClientConf) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.URL+"\x00"+c.Key)))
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

func (a *App) sendBook(ctx context.Context, b requests.Audio, r core.Release, voice string, prepare func(*sql.Tx, bookReceipt) error) (bookReceipt, error) {
	var receipt bookReceipt
	if !audiobookpath.Downloads() || a.debrid == nil || a.indexers == nil || !bookEdition(b, r) ||
		!slices.Contains(a.bookIndexers(r.Protocol == core.ProtocolTorrent), r.IndexerID) {
		return receipt, core.ErrDownloadRefused
	}
	protocol := "nzb"
	if r.Protocol == core.ProtocolTorrent {
		protocol = "torrent"
		ctx = core.WithTorrentUpload(ctx)
	}
	if !a.debrid.CanSubmitLibnup(protocol) || b.Kind == "audiobook" && !a.bookImportReady(ctx) {
		return receipt, core.ErrDownloadRefused
	}
	data, err := a.indexers.FetchNZB(ctx, r)
	if err != nil {
		return receipt, errors.Join(core.ErrNotSubmitted, err)
	}
	hash := ""
	receipt.Voice = voice
	receipt.Job, err = a.debrid.SubmitBook(ctx, protocol, r.Size, data, func(tx *sql.Tx, job debrid.BookJob) error {
		if protocol == "torrent" {
			if r.InfoHash != "" && !strings.EqualFold(job.InfoHash, r.InfoHash) {
				return core.ErrWrongContent
			}
			hash = job.InfoHash
		}
		saveErr := prepare(tx, bookReceipt{Job: job, Voice: voice})
		if saveErr != nil && job.Refused {
			// Keep evidence of the refusal even if the database is unavailable.
			if diskErr := a.saveBookAck(job); diskErr != nil {
				a.log.Error("SeerrNG : refus Libnup non enregistré, vérifier la réservation", "request", b.ID)
			}
		}
		return saveErr
	})
	if err != nil && receipt.Job.Refused {
		// Do not retry or fall back until local cleanup is confirmed.
		return receipt, core.ErrSubmissionUncertain
	}
	if err != nil && receipt.Job.ID != "" {
		// The provider accepted the book but the source ledger write failed.
		// Keep the acknowledgement independent of the unavailable database.
		if saveErr := a.saveBookAck(receipt.Job); saveErr != nil {
			a.log.Error("SeerrNG : reçu Libnup non enregistré, vérifier le transfert", "request", b.ID)
		}
		return receipt, core.ErrSubmissionUncertain
	}
	if errors.Is(err, debrid.ErrStorageFull) && !errors.Is(err, core.ErrSubmissionUncertain) && protocol == "torrent" {
		target, q, e := hydraBooks()
		if e != nil {
			return receipt, errors.Join(core.ErrNotSubmitted, e)
		}
		// Storage may be full at /user (no claim yet) or refused at
		// /add (move the existing claim without releasing the source).
		if hash == "" {
			hash = receipt.Job.InfoHash
			if hash == "" || r.InfoHash != "" && !strings.EqualFold(hash, r.InfoHash) {
				return receipt, errors.Join(core.ErrNotSubmitted, core.ErrWrongContent)
			}
		}
		receipt.Hash, receipt.Hydranos = hash, bookTarget(target)
		if err := a.debrid.ReserveBookFallback(ctx, hash, func(tx *sql.Tx, source string) error {
			receipt.Job.SourceKey = source
			return prepare(tx, receipt)
		}); err != nil {
			return receipt, errors.Join(core.ErrNotSubmitted, err)
		}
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
	if r.Hydranos != bookTarget(c) {
		return nil, "", 0, core.ErrSubmissionUncertain
	}
	t, err := q.Get(ctx, r.Hash)
	if err != nil || t == nil || !t.Done {
		return nil, "", 0, core.ErrDownloadQueued
	}
	if t.Category != "Remix Ebooks" {
		return nil, "", 0, core.ErrWrongContent
	}
	if err := q.VerifyTarget(ctx, "Remix Ebooks", "VPN1"); err != nil {
		return nil, "", 0, core.ErrSubmissionUncertain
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
	if !pseenv.StreamFirst() || !audiobookpath.Downloads() {
		return
	}
	for _, state := range []string{"uncertain", "importing", "acquiring"} {
		jobs, err := s.AudioList(ctx, c, state)
		if err != nil {
			return
		}
		for i := len(jobs) - 1; i >= 0; i-- {
			if ctx.Err() != nil || requests.Load() != c || !pseenv.StreamFirst() || !audiobookpath.Downloads() {
				return
			}
			run, stop := context.WithTimeout(ctx, 2*time.Hour)
			a.receiveOneSeerrFile(run, c, s, jobs[i])
			stop()
		}
	}
}

// An unavailable voice or incomplete transfer must not starve newer jobs.
func (a *App) receiveOneSeerrFile(ctx context.Context, c requests.Config, s *requests.Service, b requests.Audio) {
	var receipt bookReceipt
	if json.Unmarshal([]byte(b.Receipt), &receipt) != nil {
		return
	}
	audio := b.Kind == "audiobook"
	if audio && !audiobookpath.Local() {
		return
	}
	if b.State == "uncertain" {
		if receipt.Pending {
			a.recoverBookTransfer(ctx, c, s, b, receipt)
		}
		return
	}
	if audio {
		// Another poll must not reclaim a live copy. PostgreSQL may have
		// several workers, while SQLite runs a single transfer loop.
		unlock, acquired, err := store.TrySessionLock(ctx, a.db, fmt.Sprintf("seerr-audio-import/%d", b.ID))
		if err != nil || !acquired {
			return
		}
		if unlock != nil {
			defer unlock()
		}
		if current, err := s.AudioItem(ctx, c, b.ID); err != nil || current.State != b.State || current.Receipt != b.Receipt {
			return
		}
	}
	if b.State == "importing" {
		if audio {
			a.finishBookImport(ctx, c, s, b, receipt)
		}
		return
	}
	if a.debrid == nil {
		return
	}
	if !audio && (receipt.Voice == "" || a.localVoice(ctx, a.audioBooks()) != receipt.Voice) {
		return
	}
	reader, name, size, e := a.openSeerrFile(ctx, receipt, audio)
	if e != nil {
		if receipt.Hash != "" && errors.Is(e, core.ErrSubmissionUncertain) {
			// A changed destination must be visible to the owner. Reconcile
			// only a bound receipt after restoring the original settings.
			receipt.Pending = receipt.Hydranos != ""
			if raw, err := json.Marshal(receipt); err == nil {
				_ = s.MoveAudio(ctx, c, b, "uncertain", string(raw), "")
			}
		} else if errors.Is(e, core.ErrWrongContent) || errors.Is(e, core.ErrDownloadRefused) {
			_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
		}
		return
	}
	defer reader.Close()
	if size <= 0 || size > 4<<30 || !audio && size > audiobooktts.MaxEPUBBytes {
		_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
		return
	}
	if audio {
		a.importSeerrAudio(ctx, c, s, b, receipt, name, size, reader)
		return
	}
	data, err := io.ReadAll(io.LimitReader(reader, size+1))
	if err != nil || int64(len(data)) != size {
		return
	}
	a.ebookConfigMu.RLock()
	defer a.ebookConfigMu.RUnlock()
	if a.localVoice(ctx, a.audioBooks()) != receipt.Voice {
		return
	}
	worker, transport, err := a.audiobookLocal.Ensure(ctx)
	if err == nil {
		a.startSeerrConversion(ctx, s, c, b, worker, transport, receipt.Voice, data)
	}
}

// Probe the actual destination before committing to a remote download.
// A writable network mount does not necessarily allow hard links.
func (a *App) bookImportReady(ctx context.Context) bool {
	root := filepath.Clean(pseenv.Get("PSE_BOOK_AUDIO_ROOT"))
	if !audiobookpath.Local() || !filepath.IsAbs(root) {
		return false
	}
	var id string
	if a.db.QueryRowContext(ctx, "SELECT id FROM pse_local_roots WHERE path=? AND kind='audiobook'", root).Scan(&id) != nil {
		return false
	}
	probe, err := os.CreateTemp(root, ".link-test-")
	if err != nil {
		return false
	}
	defer os.Remove(probe.Name())
	link := probe.Name() + ".link"
	if probe.Close() != nil || os.Link(probe.Name(), link) != nil {
		return false
	}
	return os.Remove(link) == nil
}

// Reserve the stage before creating it. A crash during the bounded copy
// leaves the provider receipt and both names needed to reclaim the file.
func (a *App) importSeerrAudio(ctx context.Context, c requests.Config, s *requests.Service, b requests.Audio, receipt bookReceipt, name string, size int64, reader io.Reader) {
	root := filepath.Clean(pseenv.Get("PSE_BOOK_AUDIO_ROOT"))
	if !filepath.IsAbs(root) || !debrid.BookFile(name, true) || size <= 0 || size > 4<<30 || b.State != "acquiring" {
		return
	}
	var rootID string
	if a.db.QueryRowContext(ctx, "SELECT id FROM pse_local_roots WHERE path=? AND kind='audiobook'", root).Scan(&rootID) != nil {
		return
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return
	}
	defer dir.Close()
	p := &bookImport{Staged: ".partial-rmx-" + rand.Text(), Root: rootID, Ext: filepath.Ext(name), Size: size, Copying: true, Named: true}
	receipt.Import = p
	raw, err := json.Marshal(receipt)
	if err != nil || s.MoveAudio(ctx, c, b, "importing", string(raw), "") != nil {
		return
	}
	b.State, b.Receipt = "importing", string(raw)
	st, err := p.copyStage(dir, reader)
	if errors.Is(err, os.ErrExist) || errors.Is(err, errBookStageChanged) {
		_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
		return
	}
	if err != nil {
		a.finishBookImport(ctx, c, s, b, receipt)
		return
	}
	if !audiobookpath.Local() || !audiobookpath.Downloads() || !pseenv.StreamFirst() {
		return
	}
	p.Copying, p.Modified = false, st.ModTime().UnixNano()
	raw, err = json.Marshal(receipt)
	if err != nil || s.MoveAudio(ctx, c, b, "importing", string(raw), "") != nil {
		return
	}
	b.Receipt = string(raw)
	a.finishBookImport(ctx, c, s, b, receipt)
}

type bookImport struct {
	Root, Ext, Staged string
	Size, Modified    int64
	Copying           bool           `json:",omitempty"`
	Named             bool           `json:",omitempty"`
	ProbeRetried      bool           `json:",omitempty"`
	Cleanup           *bookPartialID `json:",omitempty"`
}

// A partial copy can be shorter than the expected book. Record its actual
// identity while both names still prove ownership, before removing either.
type bookPartialID struct {
	Device, Inode  uint64
	Size, Modified int64
}

// Old stages had a decimal suffix from os.CreateTemp. New stages have an
// independent hard link as ownership evidence even while size/mtime change.
func (p bookImport) hasOwnerLink() bool {
	suffix, ok := strings.CutPrefix(p.Staged, ".partial-rmx-")
	return ok && len(suffix) >= 26 && strings.Trim(suffix, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

func (p bookImport) copyStage(dir *os.Root, reader io.Reader) (info os.FileInfo, err error) {
	f, err := dir.OpenFile(p.Staged, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	if err = dir.Link(p.Staged, p.Staged+".owner"); err != nil {
		return nil, err
	}
	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if err = checkBookLink(dir, p.Staged+".owner", info); err != nil {
		return nil, err
	}
	n, err := io.Copy(f, io.LimitReader(reader, p.Size+1))
	if err != nil || n != p.Size {
		return nil, core.ErrWrongContent
	}
	if err = f.Sync(); err != nil {
		return nil, err
	}
	if err = checkBookLink(dir, p.Staged+".owner", info); err != nil {
		return nil, err
	}
	return f.Stat()
}

var errBookStageChanged = fmt.Errorf("audiobook stage no longer matches its owner link: %w", core.ErrWrongContent)

func checkBookLink(dir *os.Root, name string, expected os.FileInfo) error {
	current, err := dir.Lstat(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if current == nil || !current.Mode().IsRegular() || !os.SameFile(expected, current) {
		return errBookStageChanged
	}
	return nil
}

func (p bookImport) discardPartial(root string, persist func(bookPartialID) error) error {
	if !p.Copying || !p.hasOwnerLink() {
		return core.ErrWrongContent
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	stage, err := dir.Lstat(p.Staged)
	owner, other := dir.Lstat(p.Staged + ".owner")
	if errors.Is(err, os.ErrNotExist) && errors.Is(other, os.ErrNotExist) {
		return nil // stopped before creation or after cleanup
	}
	if (err != nil && !errors.Is(err, os.ErrNotExist)) || (other != nil && !errors.Is(other, os.ErrNotExist)) {
		return errors.Join(err, other)
	}
	if owner == nil || !owner.Mode().IsRegular() || (stage == nil && p.Cleanup == nil) {
		return core.ErrWrongContent
	}
	if stage != nil && (!stage.Mode().IsRegular() || !os.SameFile(stage, owner)) {
		return core.ErrWrongContent
	}
	f, err := dir.Open(p.Staged + ".owner")
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	dev, ino, ok := core.OpenFileID(f, info)
	f.Close()
	if !ok || !info.Mode().IsRegular() || !os.SameFile(info, owner) {
		return errBookStageChanged
	}
	id := bookPartialID{Device: dev, Inode: ino, Size: info.Size(), Modified: info.ModTime().UnixNano()}
	if p.Cleanup == nil {
		if persist == nil {
			return core.ErrWrongContent
		}
		if err := persist(id); err != nil {
			return err
		}
	} else if *p.Cleanup != id {
		return errBookStageChanged
	}
	remove := func(name string) error {
		st, err := dir.Lstat(name)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || !os.SameFile(info, st) || st.Size() != id.Size || st.ModTime().UnixNano() != id.Modified {
			return errBookStageChanged
		}
		return dir.Remove(name)
	}
	if stage != nil {
		if err := remove(p.Staged); err != nil {
			return err
		}
	}
	return remove(p.Staged + ".owner")
}

// Keep a single portable component and leave room for the ID and extension.
// Older receipts may already have linked the ID-only name before a restart.
func (p bookImport) filename(b requests.Audio) string {
	name := fmt.Sprintf("SeerrNG-%d", b.ID)
	if p.Named {
		var title strings.Builder
		for _, r := range b.Title {
			if !unicode.IsPrint(r) || strings.ContainsRune("<>:\"/\\|?*", r) {
				r = ' '
			}
			if title.Len()+utf8.RuneLen(r) > 180 {
				break
			}
			title.WriteRune(r)
		}
		if text := strings.Trim(strings.Join(strings.Fields(title.String()), " "), ". "); text != "" {
			name += " - " + text
		}
	}
	return name + p.Ext
}

var errBookFilesMissing = errors.New("both staged and published book files are missing")

var errBookLinkUnsupported = errors.New("audiobook library does not support hard links")

func permanentBookLinkError(err error) bool {
	return errors.Is(err, os.ErrPermission) || errors.Is(err, errors.ErrUnsupported) ||
		errors.Is(err, syscall.EOPNOTSUPP) || errors.Is(err, syscall.ENOSYS) ||
		errors.Is(err, syscall.EXDEV) || errors.Is(err, syscall.EROFS)
}

// publish links a completed transfer without overwriting an existing file.
// The same operation runs on first publication and on crash recovery.
func (p bookImport) publish(root, name string) error {
	if p.Copying {
		return core.ErrWrongContent
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	matches := func(st os.FileInfo) bool {
		return st.Mode().IsRegular() && st.Size() == p.Size && st.ModTime().UnixNano() == p.Modified
	}
	var staged os.FileInfo
	var owner os.FileInfo
	if p.Staged != "" {
		suffix, ok := strings.CutPrefix(p.Staged, ".partial-")
		if !p.hasOwnerLink() && (!ok || suffix == "" || strings.Trim(suffix, "0123456789") != "") {
			return core.ErrWrongContent
		}
		staged, err = dir.Lstat(p.Staged)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if p.hasOwnerLink() {
			owner, err = dir.Lstat(p.Staged + ".owner")
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if owner != nil && (staged == nil || !os.SameFile(staged, owner)) {
				return core.ErrWrongContent
			}
			if staged != nil && owner == nil {
				// Removing the proof is safe only once the final link exists.
				target, err := dir.Lstat(name)
				if err != nil || !os.SameFile(staged, target) {
					return core.ErrWrongContent
				}
			}
		}
		if staged != nil {
			if !matches(staged) {
				return core.ErrWrongContent
			}
			// A previous run may have linked the file just before stopping.
			if err = dir.Link(p.Staged, name); err != nil && !errors.Is(err, os.ErrExist) && !errors.Is(err, os.ErrNotExist) {
				if permanentBookLinkError(err) {
					return errors.Join(errBookLinkUnsupported, err)
				}
				return err
			}
		}
	}
	st, err := dir.Lstat(name)
	if staged == nil && errors.Is(err, os.ErrNotExist) {
		return errBookFilesMissing
	}
	if err != nil {
		return err
	}
	if !matches(st) || staged != nil && !os.SameFile(staged, st) {
		return core.ErrWrongContent
	}
	if staged != nil {
		if owner != nil {
			if err = checkBookLink(dir, p.Staged+".owner", st); err != nil {
				return err
			}
			if err = dir.Remove(p.Staged + ".owner"); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if err = checkBookLink(dir, p.Staged, st); err != nil {
			return err
		}
		if err = dir.Remove(p.Staged); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (a *App) finishBookImport(ctx context.Context, c requests.Config, s *requests.Service, b requests.Audio, receipt bookReceipt) {
	p := receipt.Import
	if p == nil || p.Ext != filepath.Ext(p.Ext) || !debrid.BookFile(p.Ext, true) {
		return
	}
	root := filepath.Clean(pseenv.Get("PSE_BOOK_AUDIO_ROOT"))
	if !filepath.IsAbs(root) {
		return
	}
	var rootID string
	if a.db.QueryRowContext(ctx, "SELECT id FROM pse_local_roots WHERE path=? AND kind='audiobook'", root).Scan(&rootID) != nil || rootID != p.Root {
		return
	}
	name := p.filename(b)
	if ctx.Err() != nil {
		return
	}
	if p.Copying {
		err := p.discardPartial(root, func(id bookPartialID) error {
			p.Cleanup = &id
			raw, err := json.Marshal(receipt)
			if err != nil {
				return err
			}
			return s.MoveAudio(ctx, c, b, "importing", string(raw), "")
		})
		if err != nil {
			if errors.Is(err, core.ErrWrongContent) {
				_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
			}
			return
		}
		receipt.Import = nil
		if raw, err := json.Marshal(receipt); err == nil {
			_ = s.MoveAudio(ctx, c, b, "acquiring", string(raw), "")
		}
		return
	}
	if err := p.publish(root, name); err != nil {
		if errors.Is(err, errBookFilesMissing) && (receipt.Hash != "" || receipt.Job.ID != "") {
			// The stage was lost (or predates Staged). Reopen only the
			// existing provider job. Never submit the release a second time.
			receipt.Import = nil
			if raw, e := json.Marshal(receipt); e == nil {
				_ = s.MoveAudio(ctx, c, b, "acquiring", string(raw), "")
			}
		} else if errors.Is(err, core.ErrWrongContent) || errors.Is(err, errBookFilesMissing) || errors.Is(err, errBookLinkUnsupported) {
			_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
		}
		return
	}
	a.ownedMedia()
	hint := localmedia.File{RootID: rootID, Path: name, Name: b.Title, Author: b.Creator, Size: p.Size, Modified: p.Modified}
	if err := pseRuntimeOf(a).local.ScanImportedBook(ctx, hint); err != nil {
		// Retry this file on the next poll without resubmitting the transfer.
		// A repeated probe failure needs inspection, not an endless rescan.
		if errors.Is(err, localmedia.ErrBookProbe) && ctx.Err() == nil {
			if p.ProbeRetried {
				_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
			} else {
				p.ProbeRetried = true
				if raw, e := json.Marshal(receipt); e == nil {
					_ = s.MoveAudio(ctx, c, b, "importing", string(raw), "")
				}
			}
		}
		return
	}
	var id int64
	err := a.db.QueryRowContext(ctx, "SELECT id FROM pse_local_files WHERE root_id=? AND path=? AND kind='audiobook' AND size=? AND modified=?", rootID, name, p.Size, p.Modified).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		_ = s.MoveAudio(ctx, c, b, "uncertain", b.Receipt, "")
	} else if err == nil {
		_ = s.MoveAudio(ctx, c, b, "local", b.Receipt, "")
	}
}

// Neither a configured EbookRequest account nor a direct EPUB release
// takes precedence over the other. The owner chooses exactly one.
func addSeerrEPUBChoices(voice, revision string, releases []core.Release, add func(string, audioChoice) error) error {
	if voice == "" {
		return nil
	}
	for _, r := range releases {
		if err := add("Libnup / VPN1 · "+r.Name+" · Piper · "+voice, audioChoice{Release: &r, Voice: voice}); err != nil {
			return err
		}
	}
	if revision != "" {
		return add("EbookRequest · EPUB · Piper · "+voice, audioChoice{Voice: voice, Revision: revision})
	}
	return nil
}

func (a *App) audiobookChoices(ctx context.Context, b requests.Audio, stage string, add func(string, audioChoice) error) (bool, error) {
	if !pseenv.StreamFirst() || b.Kind != "audiobook" {
		return false, nil
	}
	if stage == "choices" {
		list, pending := a.bookStreams(ctx, b)
		for _, hit := range list {
			label := "Streaming · " + hit.Title + " · " + b.Creator
			var source string
			if json.Unmarshal(hit.Fields["source"], &source) == nil {
				label += " · " + source
			}
			if err := add(label, audioChoice{Stream: int64(consoleKindItem(hit).Key)}); err != nil {
				return false, err
			}
		}
		if len(list) > 0 || pending {
			return true, nil
		}
	}
	if stage != "torrent" {
		if releases := a.bookReleases(ctx, b, false); len(releases) > 0 {
			for _, r := range releases {
				if err := add("Usenet · Libnup · "+r.Name, audioChoice{Release: &r}); err != nil {
					return false, err
				}
			}
			return true, nil
		}
	}
	if stage == "download" {
		return false, nil
	}
	if releases := a.bookReleases(ctx, b, true); len(releases) > 0 {
		for _, r := range releases {
			if err := add("Libnup / VPN1 · "+r.Name, audioChoice{Release: &r}); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	return false, nil
}
