package debrid

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/egress"
	"github.com/braedonsaunders/ether/internal/newznab"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.Register("debrid", 8, `
CREATE TABLE libnup_jobs (
 account TEXT NOT NULL,
 release_key TEXT NOT NULL,
 remote_id TEXT NOT NULL DEFAULT '',
 metadata TEXT NOT NULL,
 snapshot TEXT NOT NULL,
 protected INTEGER NOT NULL DEFAULT 0,
 created_at INTEGER NOT NULL,
 PRIMARY KEY(account, release_key)
);
CREATE TABLE libnup_submissions(account TEXT NOT NULL,source_key TEXT NOT NULL,remote_id TEXT NOT NULL DEFAULT '',PRIMARY KEY(account,source_key));
CREATE TABLE libnup_watched(account TEXT NOT NULL,remote_id TEXT NOT NULL,file_id TEXT NOT NULL,PRIMARY KEY(account,remote_id,file_id));
CREATE TABLE libnup_deletions(account TEXT NOT NULL,remote_id TEXT NOT NULL,reason TEXT NOT NULL,protocol TEXT NOT NULL,media TEXT NOT NULL,bytes INTEGER NOT NULL,deleted_at INTEGER NOT NULL);
`)
	store.RegisterMoveRowID("libnup_deletions", "debrid", 8)
	store.Register("debrid", 9, `ALTER TABLE libnup_jobs ADD COLUMN file_id TEXT NOT NULL DEFAULT ''; ALTER TABLE libnup_jobs ADD COLUMN source_key TEXT NOT NULL DEFAULT '';`)
	store.Register("debrid", 10, `ALTER TABLE libnup_jobs ADD COLUMN owned INTEGER NOT NULL DEFAULT 0;`)
	store.Register("debrid", 13, `
ALTER TABLE libnup_jobs ADD COLUMN title_key TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX libnup_jobs_by_title ON libnup_jobs(title_key) WHERE title_key<>'';
`)
	store.Register("debrid", 14, `CREATE INDEX libnup_submissions_unconfirmed_source
		ON libnup_submissions(source_key) WHERE remote_id='';`)
	// Confirmed receipts must also survive account changes. Preserve any
	// historical duplicates while indexing all receipts by descriptor.
	store.Register("debrid", 15, `CREATE INDEX libnup_submissions_by_source ON libnup_submissions(source_key);
		DROP INDEX libnup_submissions_unconfirmed_source;`)
}

type LibnupDownload struct {
	Key          string    `json:"key"`
	Release      string    `json:"release"`
	Source       string    `json:"source"`
	Protocol     string    `json:"protocol"`
	Job          LibnupJob `json:"job"`
	Protected    bool      `json:"protected"`
	File         string    `json:"file,omitempty"`
	PlaybackMode string    `json:"playbackMode,omitempty"`
}

func libnupAccount(p *libnup) string {
	sum := sha256.Sum256([]byte(p.cfg.ID + "\x00" + p.cfg.APIKey))
	return hex.EncodeToString(sum[:])
}
func libnupProtocol(r core.Release) string {
	switch r.Protocol {
	case core.ProtocolTorrent:
		return "torrent"
	case core.ProtocolUsenet:
		return "nzb"
	default:
		return "link"
	}
}
func (s *Service) libnupEntries(protocol string) []*entry {
	var out []*entry
	for _, e := range s.active() {
		if p, ok := e.p.(*libnup); ok && ((protocol == "torrent" && p.cfg.Libnup.Torrent) || (protocol == "nzb" && p.cfg.Libnup.Usenet) || (protocol == "link" && p.cfg.Libnup.DDL)) {
			out = append(out, e)
		}
	}
	return out
}
func (s *Service) CanDownloadNZB() bool {
	return s.CanSubmitLibnup("nzb")
}

// CanPlayNZB also admits accounts that can only follow persisted jobs.
// The release and account are matched at playback, before any provider I/O.
func (s *Service) CanPlayNZB() bool {
	return s != nil && s.db != nil && s.hasLibnup("nzb")
}

// CanSubmitLibnup checks both the global cache policy and per-account opt-in.
func (s *Service) CanSubmitLibnup(protocol string) bool {
	if s == nil || s.Config().CachedOnly {
		return false
	}
	for _, e := range s.libnupEntries(protocol) {
		if !e.p.(*libnup).cfg.Libnup.AvailableOnly {
			return true
		}
	}
	return false
}

func (s *Service) hasLibnup(protocol string) bool {
	return s != nil && len(s.libnupEntries(protocol)) > 0
}

const libnupSourceReceipts = `SELECT account,remote_id<>'' FROM libnup_submissions WHERE source_key=?`

// A terminal failure releases the title, not the receipt. Reject that
// edition without adding it again only if every receipt and alias agrees.
// A book-only receipt or an obsolete snapshot cannot prove failure.
func checkNativeLibnupSource(ctx context.Context, tx *sql.Tx, source string) error {
	rows, err := tx.QueryContext(ctx, `SELECT s.remote_id,
		CASE WHEN j.remote_id=s.remote_id AND j.title_key='' THEN j.snapshot ELSE '' END
		FROM libnup_submissions s LEFT JOIN libnup_jobs j ON j.account=s.account AND j.source_key=s.source_key
		WHERE s.source_key=?`, source)
	if err != nil {
		return err
	}
	defer rows.Close()
	var failed bool
	for rows.Next() {
		var remote, snapshot string
		if err := rows.Scan(&remote, &snapshot); err != nil {
			return err
		}
		var job LibnupJob
		if remote == "" || json.Unmarshal([]byte(snapshot), &job) != nil || job.ID != remote || job.Status != "failed" {
			return errors.Join(errTransferClaimed, core.ErrSubmissionUncertain)
		}
		failed = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if failed {
		return core.ErrReleaseRejected
	}
	return nil
}

// Account order and credentials can change during a transfer. Only an
// accessible, confirmed job can be followed. Any other receipt still owns
// the descriptor until its exact refusal or retention cleanup removes it.
func (s *Service) libnupSourceEntry(ctx context.Context, tx *sql.Tx, entries []*entry, source string) (*entry, error) {
	rows, err := tx.QueryContext(ctx, libnupSourceReceipts, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	receipts := make(map[string]bool)
	for rows.Next() {
		var account string
		var confirmed bool
		if err := rows.Scan(&account, &confirmed); err != nil {
			return nil, err
		}
		receipts[account] = confirmed
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(receipts) == 0 {
		return nil, nil
	}
	var pending *entry
	for _, e := range entries {
		p := e.p.(*libnup)
		confirmed, found := receipts[libnupAccount(p)]
		if !found || p.cfg.Libnup.AvailableOnly || e.blocked(s.now()) != nil {
			continue
		}
		if confirmed {
			return e, nil
		}
		if pending == nil {
			pending = e
		}
	}
	if pending != nil {
		// The book callback can recover the original attempt token. The
		// reservation still requires an ID before it can commit a follow.
		return pending, nil
	}
	return nil, errors.Join(errTransferClaimed, core.ErrSubmissionUncertain)
}

// Native submissions fetch the selected descriptor from its original indexer,
// never send indexer URLs to Libnup, and never run during background search.
func (s *Service) acquireLibnup(ctx context.Context, r core.Release, fetch func(context.Context, core.Release) ([]byte, error)) ([]byte, error) {
	return s.acquireLibnupForTitle(ctx, r, fetch, "", nil)
}

func (s *Service) acquireLibnupForTitle(ctx context.Context, r core.Release, fetch func(context.Context, core.Release) ([]byte, error), title string, claim *queuedDownload) ([]byte, error) {
	if core.IsBackgroundCheck(ctx) {
		return nil, core.ErrNotCached
	}
	if s.db == nil {
		return nil, errors.New("libnup: persistent database required")
	}
	protocol := libnupProtocol(r)
	entries := s.libnupEntries(protocol)
	followOnly := claim != nil && claim.libnupKey != ""
	if len(entries) == 0 && !followOnly {
		return nil, ErrNoProvider
	}
	if id, _ := ctx.Value(libnupSelectedAccount{}).(string); id != "" {
		entries = slices.DeleteFunc(entries, func(e *entry) bool { return e.config().ID != id })
	}
	key := payloadKey(r)
	// First look for a durable job on every eligible account. This must
	// precede any network call, even when its provider is in cooldown.
	for _, e := range entries {
		p := e.p.(*libnup)
		account := libnupAccount(p)
		if followOnly && claim.libnupAccount != "" && claim.libnupAccount != account {
			continue
		}
		var remote, meta, source, owner string
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(j.remote_id,''),s.remote_id,''),j.metadata,j.source_key,j.title_key
			FROM libnup_jobs j LEFT JOIN libnup_submissions s ON j.account=s.account AND j.source_key=s.source_key
			WHERE j.account=? AND j.release_key=?`, account, key).Scan(&remote, &meta, &source, &owner)
		if err == nil {
			var saved core.Release
			if err = json.Unmarshal([]byte(meta), &saved); err != nil {
				return nil, err
			}
			if protocol == "nzb" && (saved.Protocol != r.Protocol || saved.IndexerID != r.IndexerID) {
				continue
			}
			if claim != nil {
				claim.libnupAccount = account
				if owner == "" && exactLibnupRelease(saved, r) {
					attached, err := s.attachLibnupTitle(ctx, account, key, source, title, meta)
					if !attached {
						// A failed read of an already finished job must not
						// recreate a queue entry after the poll released it.
						defer s.forgetQueuedKey(queueKey(r), *claim)
					}
					if err != nil {
						return nil, err
					}
				}
			}
			if err := e.blocked(s.now()); err != nil {
				return nil, errors.Join(core.ErrSubmissionUncertain, err)
			}
			if remote == "" {
				return nil, fmt.Errorf("libnup: %w; inspect account before retrying", core.ErrSubmissionUncertain)
			}
			j, jerr := s.followLibnup(ctx, p, remote)
			if jerr != nil {
				return nil, jerr
			}
			return s.finishLibnup(ctx, p, key, saved, j)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	if followOnly {
		return nil, core.ErrSubmissionUncertain
	}
	// A read-only probe has no descriptor fetcher. A miss does not imply
	// an uncertain submission unless we were following an in-memory claim.
	if protocol == "nzb" && fetch == nil {
		return nil, core.ErrNotAvailable
	}
	var errs []error
	for _, e := range entries {
		if err := e.blocked(s.now()); err != nil {
			errs = append(errs, err)
			continue
		}
		p := e.p.(*libnup)
		account := libnupAccount(p)
		var err error
		// Available-only never submits; /check supports torrents and links, not NZBs.
		if p.cfg.Libnup.AvailableOnly {
			if protocol != "torrent" || normalizeBareHash(r.InfoHash) == "" {
				errs = append(errs, core.ErrNotCached)
				continue
			}
			id, err := p.Find(ctx, r.InfoHash)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if id == "" {
				errs = append(errs, core.ErrNotCached)
				continue
			}
			j, err := p.job(ctx, id)
			if err != nil {
				return nil, err
			}
			if j.Status != "completed" {
				return nil, core.ErrNotCached
			}
			// Track reused account items for renewal, without claiming ownership.
			saved := core.Release{ID: r.ID, Name: r.Name, Indexer: r.Indexer, IndexerID: r.IndexerID, Protocol: r.Protocol, InfoHash: r.InfoHash, Target: r.Target, Info: r.Info, Size: r.Size, FileCount: r.FileCount, TitleIDs: r.TitleIDs}
			metadata, _ := json.Marshal(saved)
			snapshot, _ := json.Marshal(libnupSnapshot(j, saved))
			if _, err = s.db.ExecContext(ctx, `INSERT INTO libnup_jobs(account,release_key,remote_id,metadata,snapshot,created_at) VALUES(?,?,?,?,?,?) ON CONFLICT(account,release_key) DO NOTHING`, account, key, j.ID, string(metadata), string(snapshot), time.Now().Unix()); err != nil {
				return nil, err
			}
			return s.finishLibnup(ctx, p, key, saved, j)
		}
		var payload []byte
		link := ""
		if protocol == "link" {
			link = r.StreamURL
		} else if protocol == "torrent" && r.NZBURL == "" && len(r.TorrentData()) == 0 {
			link = r.MagnetURL
			if link == "" {
				link = bareMagnet(r.InfoHash)
			}
			hash := newznab.InfoHashFromMagnet(link)
			if r.Private || core.PrivateHashSeen(hash) {
				return nil, core.ErrPrivateUncached
			}
			if hash == "" || r.InfoHash != "" && normalizeBareHash(r.InfoHash) != hash {
				return nil, errors.Join(core.ErrNotSubmitted, core.ErrWrongContent)
			}
			// A magnet may be the only source of the hash or encode it as
			// base32. Reserve the same hex key as the book's descriptor.
			r.InfoHash = hash
		} else {
			// A resolved plugin reference drops its URL and keeps the original
			// metainfo in memory. Validate it just like a fresh descriptor.
			inMemory := protocol == "torrent" && r.NZBURL == ""
			if inMemory {
				payload = r.TorrentData()
			}
			if len(payload) == 0 {
				payload, err = fetch(core.WithTorrentUpload(ctx), r)
				if err != nil {
					return nil, errors.Join(core.ErrNotSubmitted, err)
				}
			}
			if protocol == "torrent" {
				meta, err := newznab.ParseTorrent(payload)
				if err != nil {
					return nil, errors.Join(core.ErrNotSubmitted, err)
				}
				// A plugin descriptor is not an explicit native indexer upload.
				// It may contain private tracker credentials even if the hint
				// omitted the private flag.
				if inMemory && (r.Private || meta.Private || core.PrivateHashSeen(meta.InfoHash)) {
					return nil, errors.Join(core.ErrNotSubmitted, core.ErrPrivateUncached)
				}
				if r.InfoHash != "" && !strings.EqualFold(r.InfoHash, meta.InfoHash) {
					return nil, errors.Join(core.ErrNotSubmitted, core.ErrWrongContent)
				}
				r.InfoHash = meta.InfoHash
			}
		}
		// Reject locally before reserving either the job or its source. A
		// failure after a real POST can still be ambiguous.
		if len(payload) == 0 && !validLibnupLink(link) {
			return nil, errors.Join(core.ErrNotSubmitted, core.ErrReleaseRejected)
		}
		saved := core.Release{ID: r.ID, Name: r.Name, Indexer: r.Indexer, IndexerID: r.IndexerID, Protocol: r.Protocol, InfoHash: r.InfoHash, Target: r.Target, Info: r.Info, Size: r.Size, FileCount: r.FileCount, TitleIDs: r.TitleIDs}
		saved.NZBURL = ""
		saved.MagnetURL = ""
		saved.StreamURL = ""
		saved.StreamHeaders = nil
		saved.StreamOrigin = ""
		saved.UseTorrentSource(nil)
		saved.TorrentFiles = nil
		raw, _ := json.Marshal(saved)
		// Reserve before POST. A crash or transport failure stays ambiguous rather
		// than resubmitting a billable add. The unique key also fences other nodes.
		fallback := r.IndexerID + "\x00" + r.ID + "\x00" + r.NZBURL + "\x00" + link
		sourceKey := libnupSourceKey(protocol, r.InfoHash, payload, fallback)
		play := libnupPlayback{key: key, title: title, metadata: string(raw)}
		if protocol == "nzb" && r.InfoHash == "" && (r.ID != "" || r.NZBURL != "") {
			// Older versions hashed the original locator, including empty
			// components. Require at least one descriptor identifier. Never
			// guess a changed ID or URL from the sanitized metadata.
			play.legacyNZB = libnupSourceKey(protocol, "", nil, fallback)
		}
		e, id, err := s.reserveLibnup(ctx, entries, e, sourceKey, play, nil)
		if err != nil {
			return nil, err
		}
		p = e.p.(*libnup)
		account = libnupAccount(p)
		if claim != nil {
			claim.libnupAccount = account
		}
		if id != "" {
			j, err := s.followLibnup(ctx, p, id)
			if err != nil {
				return nil, err
			}
			return s.finishLibnup(ctx, p, key, saved, j)
		}
		required := int64(0)
		if protocol == "torrent" {
			required = r.Size
		}
		if err = s.libnupSpace(ctx, p, required); err != nil {
			return nil, errors.Join(core.ErrNotSubmitted, err, s.releaseLibnup(ctx, account, key, sourceKey))
		}
		existing, err := p.jobInventory(ctx)
		if err != nil {
			return nil, errors.Join(core.ErrNotSubmitted, err, s.releaseLibnup(ctx, account, key, sourceKey))
		}
		j, err := p.add(ctx, protocol, payload, link)
		if err != nil {
			// Only a definite refusal releases the reservation. A transport
			// error or malformed response may follow a successful submission.
			if libnupRefused(err) {
				err = errors.Join(core.ErrNotSubmitted, err, s.releaseLibnup(ctx, account, key, sourceKey))
			} else {
				err = errors.Join(core.ErrSubmissionUncertain, err)
			}
			s.observe(e, err)
			return nil, err
		}
		if err := s.ackLibnup(ctx, account, sourceKey, j.ID, !existing[j.ID]); err != nil {
			return nil, errors.Join(core.ErrSubmissionUncertain, err)
		}
		if j.Status == "" {
			return nil, core.ErrDownloadQueued
		}
		return s.finishLibnup(ctx, p, key, saved, j)
	}
	return nil, errors.Join(core.ErrNotSubmitted, errors.Join(errs...))
}

// The old metadata has no plugin title key. Only an exact playback
// selection can supply it. Do not infer it from a name or other editions.
func exactLibnupRelease(saved, r core.Release) bool {
	if saved.ID == "" || saved.ID != r.ID || saved.Protocol != r.Protocol || saved.IndexerID != r.IndexerID {
		return false
	}
	if r.Protocol == core.ProtocolTorrent {
		hash := normalizeBareHash(saved.InfoHash)
		return hash != "" && hash == normalizeBareHash(r.InfoHash)
	}
	return r.Protocol == core.ProtocolUsenet
}

func (s *Service) attachLibnupTitle(ctx context.Context, account, key, source, title, metadata string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, errors.Join(core.ErrSubmissionUncertain, err)
	}
	defer tx.Rollback()
	if err := s.lockLibnupTransfer(ctx, tx, source, title); err != nil {
		if errors.Is(err, errTransferClaimed) {
			return false, err
		}
		return false, errors.Join(core.ErrSubmissionUncertain, err)
	}
	var snapshot, file string
	err = tx.QueryRowContext(ctx, `SELECT snapshot,file_id FROM libnup_jobs
		WHERE account=? AND release_key=? AND source_key=? AND metadata=? AND title_key=''`, account, key, source, metadata).Scan(&snapshot, &file)
	if err != nil {
		return false, errors.Join(core.ErrSubmissionUncertain, err)
	}
	var job libnupStoredJob
	if err := json.Unmarshal([]byte(snapshot), &job); err != nil {
		return false, errors.Join(core.ErrSubmissionUncertain, err)
	}
	if job.terminal() || job.Status == "completed" && file != "" {
		return false, nil
	}
	// A concurrent poll can finish the job while the title lock is held.
	// Never attach a stale snapshot to a new or already finished row.
	result, err := tx.ExecContext(ctx, `UPDATE libnup_jobs SET title_key=?
		WHERE account=? AND release_key=? AND source_key=? AND metadata=? AND title_key='' AND snapshot=? AND file_id=?`,
		title, account, key, source, metadata, snapshot, file)
	if err != nil {
		return false, errors.Join(core.ErrSubmissionUncertain, err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return false, core.ErrSubmissionUncertain
	}
	if err := tx.Commit(); err != nil {
		return false, errors.Join(core.ErrSubmissionUncertain, err)
	}
	return true, nil
}

// Older versions could stop between acknowledging a source and recording
// the same ID on the job. The account and source must both match.
const libnupTitleReceipt = `COALESCE(NULLIF(j.remote_id,''),s.remote_id,'')
	FROM libnup_jobs j LEFT JOIN libnup_submissions s ON j.account=s.account AND j.source_key=s.source_key
	WHERE j.title_key<>'' AND j.title_key=?`

// Keep only a digest of the title in the database. The stable queue key
// can be a plugin rating key that is absent from the sanitized metadata.
func (s *Service) loadLibnupClaim(ctx context.Context, title string) (queuedDownload, bool, error) {
	var account, key, remote, metadata string
	err := s.db.QueryRowContext(ctx, `SELECT j.account,j.release_key,j.metadata,`+libnupTitleReceipt, title).Scan(&account, &key, &metadata, &remote)
	if errors.Is(err, sql.ErrNoRows) {
		return queuedDownload{}, false, nil
	}
	if err != nil {
		return queuedDownload{}, false, err
	}
	var r core.Release
	if err := json.Unmarshal([]byte(metadata), &r); err != nil {
		return queuedDownload{}, false, err
	}
	return queuedDownload{libnupKey: libnupProtocol(r) + "|" + key, libnupAccount: account, hash: r.InfoHash, uncertain: remote == ""}, true, nil
}

// A competing node can own the title without owning the source. Lock in
// the same order (source, then title) for both Libnup and native fallbacks.
func (s *Service) lockTransferTitle(ctx context.Context, tx *sql.Tx, title string) error {
	if err := store.LockKey(ctx, store.DialectOf(s.db), tx, "libnup/title/"+title); err != nil {
		return err
	}
	var remote string
	err := tx.QueryRowContext(ctx, "SELECT "+libnupTitleReceipt, title).Scan(&remote)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	case remote == "":
		return errors.Join(errTransferClaimed, core.ErrSubmissionUncertain)
	default:
		return errors.Join(errTransferClaimed, core.ErrDownloadQueued)
	}
}

var errTransferClaimed = errors.New("another transfer owns the title or source")

// The provider has already accepted the transfer. Finish the two local
// writes together even if the player disconnected while reading the reply.
func (s *Service) ackLibnup(ctx context.Context, account, source, id string, owned bool) error {
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(save, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(save, `UPDATE libnup_submissions SET remote_id=? WHERE account=? AND source_key=? AND (remote_id='' OR remote_id=?)`, id, account, source, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return core.ErrSubmissionUncertain
	}
	if _, err = tx.ExecContext(save, `UPDATE libnup_jobs SET remote_id=?,owned=? WHERE account=? AND source_key=? AND remote_id=''`, id, owned, account, source); err != nil {
		return err
	}
	return tx.Commit()
}

// A queued ID can be replaced by the final ID. Advance all references
// together, so a restart or another edition never follows the obsolete ID.
func (s *Service) followLibnup(ctx context.Context, p *libnup, id string) (LibnupJob, error) {
	if id == "" {
		return LibnupJob{}, core.ErrSubmissionUncertain
	}
	j, err := p.job(ctx, id)
	if err != nil {
		return j, errors.Join(core.ErrSubmissionUncertain, err)
	}
	return j, s.advanceLibnupID(ctx, p, id, j.ID)
}

// Keep local persistence errors separate from provider health observations.
func (s *Service) advanceLibnupID(ctx context.Context, p *libnup, id, next string) error {
	if next == id || s.db == nil {
		return nil
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(save, nil)
	if err != nil {
		return errors.Join(core.ErrSubmissionUncertain, err)
	}
	defer tx.Rollback()
	account := libnupAccount(p)
	for _, q := range []string{
		`UPDATE libnup_submissions SET remote_id=? WHERE account=? AND remote_id=?`,
		// Only the initial ID was compared with the pre-submit inventory.
		// The final ID may refer to a pre-existing, user-owned file.
		`UPDATE libnup_jobs SET remote_id=?,owned=0 WHERE account=? AND remote_id=?`,
	} {
		if _, err = tx.ExecContext(save, q, next, account, id); err != nil {
			return errors.Join(core.ErrSubmissionUncertain, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return errors.Join(core.ErrSubmissionUncertain, err)
	}
	return nil
}

// A book and a playback request can refer to the same source through
// unrelated request IDs or signed URLs. Preserve the torrent key format.
func libnupSourceKey(protocol, hash string, payload []byte, fallback string) string {
	switch {
	case protocol == "torrent" && hash != "":
		fallback = strings.ToLower(hash)
	case protocol == "nzb" && len(payload) > 0:
		sum := sha256.Sum256(payload)
		return "nzb:" + hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256([]byte(fallback))
	return hex.EncodeToString(sum[:])
}

func libnupRefused(err error) bool {
	return errors.Is(err, ErrAuth) || errors.Is(err, ErrQuotaExceeded) || errors.Is(err, ErrTooLarge) || errors.Is(err, ErrRateLimited) || errors.Is(err, ErrDownloadLimit) || errors.Is(err, ErrStorageFull)
}

func (s *Service) lockLibnupTransfer(ctx context.Context, tx *sql.Tx, sourceKey, title string) error {
	// Different requests may hold opposite snapshots of account order.
	// Serialize selection and reservation by descriptor across all nodes.
	if sourceKey != "" {
		if err := s.lockTransferSource(ctx, tx, sourceKey); err != nil {
			return err
		}
	}
	if title != "" {
		if err := s.lockTransferTitle(ctx, tx, title); err != nil {
			return err
		}
	}
	// A pending native fallback also owns this torrent if the owner
	// switches off stream-first before the next manual playback.
	var until int64
	err := tx.QueryRowContext(ctx, `SELECT confirmed_until FROM debrid_storage_fallbacks
		WHERE (source_key=? OR title_key=?) AND (confirmed_until=0 OR confirmed_until>?)
		ORDER BY confirmed_until LIMIT 1`, sourceKey, title, s.now().Unix()).Scan(&until)
	if err == nil {
		if until == 0 {
			return errors.Join(errTransferClaimed, core.ErrSubmissionUncertain)
		}
		return errors.Join(errTransferClaimed, core.ErrDownloadQueued)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

type libnupPlayback struct {
	key, title, metadata string
	legacyNZB            string // lookup only, never used for a fresh add
}

// Reserve both identities together. If another release already owns the
// source, only keep our job row when it can follow a known remote ID.
func (s *Service) reserveLibnup(ctx context.Context, entries []*entry, candidate *entry, sourceKey string, play libnupPlayback, prepare func(*sql.Tx, string, bool) (string, error)) (*entry, string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()
	if err := s.lockLibnupTransfer(ctx, tx, sourceKey, play.title); err != nil {
		return nil, "", err
	}
	prior, err := s.libnupSourceEntry(ctx, tx, entries, sourceKey)
	if err != nil {
		return nil, "", err
	}
	if prior == nil && play.legacyNZB != "" {
		prior, err = s.libnupSourceEntry(ctx, tx, entries, play.legacyNZB)
		if err != nil {
			return nil, "", err
		}
		if prior != nil {
			// Keep the original receipt. Do not equate freshly fetched bytes
			// with a previous descriptor whose digest was never recorded.
			sourceKey = play.legacyNZB
		}
	}
	if prior != nil {
		candidate = prior
	}
	// Check the selected account. A newly preferred but paused account
	// must not block reuse of a transfer held on another active account.
	if err := candidate.blocked(s.now()); err != nil {
		if prepare != nil && prior == nil {
			return nil, "", errors.Join(errBookAccountPaused, err)
		}
		return nil, "", err
	}
	account := libnupAccount(candidate.p.(*libnup))
	var bookToken string
	if prepare != nil {
		if bookToken, err = prepare(tx, account, prior != nil); err != nil {
			return nil, "", err
		}
	}
	// Book requests use their own receipt, without creating a playback
	// job or making it eligible for video retention policies.
	key := play.key
	if key != "" {
		result, err := tx.ExecContext(ctx, `INSERT INTO libnup_jobs(account,release_key,source_key,title_key,metadata,snapshot,created_at) VALUES(?,?,?,?,?,'{"status":"submitting"}',?) ON CONFLICT(account,release_key) DO NOTHING`, account, key, sourceKey, play.title, play.metadata, s.now().Unix())
		if err != nil {
			return nil, "", err
		}
		if n, err := result.RowsAffected(); err != nil {
			return nil, "", err
		} else if n == 0 {
			return nil, "", core.ErrDownloadQueued
		}
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO libnup_submissions(account,source_key,book_token) VALUES(?,?,?) ON CONFLICT(account,source_key) DO NOTHING`, account, sourceKey, bookToken)
	if err != nil {
		return nil, "", err
	}
	var id string
	if n, err := result.RowsAffected(); err != nil {
		return nil, "", err
	} else if n != 0 && prior != nil {
		// Retention or a refused attempt removed the row after selection.
		// Roll back the replacement. A follow must never become a paid add.
		return nil, "", errors.Join(errTransferClaimed, core.ErrSubmissionUncertain)
	} else if n == 0 {
		if err := tx.QueryRowContext(ctx, `SELECT remote_id FROM libnup_submissions WHERE account=? AND source_key=?`, account, sourceKey).Scan(&id); err != nil {
			return nil, "", err
		}
		if id == "" {
			// This transaction rolls back its playback row. Do not retain a
			// selection for the alias that would mask a later acknowledgement.
			return nil, "", errors.Join(errTransferClaimed, core.ErrSubmissionUncertain)
		}
		if key != "" {
			_, err = tx.ExecContext(ctx, `UPDATE libnup_jobs SET remote_id=?,owned=CASE WHEN EXISTS(
				SELECT 1 FROM libnup_jobs WHERE account=? AND source_key=? AND remote_id=? AND owned=1
			) THEN 1 ELSE 0 END WHERE account=? AND release_key=?`, id, account, sourceKey, id, account, key)
			if err != nil {
				return nil, "", err
			}
		}
	}
	// Only a COMMIT error returns a selected account alongside the error.
	// The receipt and reservation may both be durable despite a lost reply.
	return candidate, id, tx.Commit()
}

// A cancelled preflight never submitted anything. Removing only one row
// would leave the next play blocked or allow conflicting reservations.
func (s *Service) releaseLibnup(ctx context.Context, account, key, sourceKey string) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(cleanup, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(cleanup, `DELETE FROM libnup_jobs WHERE account=? AND release_key=? AND source_key=? AND remote_id=''`, account, key, sourceKey); err != nil {
		return err
	}
	if _, err := tx.ExecContext(cleanup, `DELETE FROM libnup_submissions WHERE account=? AND source_key=? AND remote_id=''`, account, sourceKey); err != nil {
		return err
	}
	return tx.Commit()
}

// Persist the distinction between an empty and a populated file list in
// the same write that releases the title. Resolving a playback URL can
// take much longer and only a successful resolution sets file_id.
type libnupStoredJob struct {
	LibnupJob
	FilesListed bool `json:"files_listed,omitempty"`
}

func (j libnupStoredJob) terminal() bool {
	return j.Status == "failed" || j.Status == "completed" && j.FilesListed
}

func libnupSnapshot(j LibnupJob, r core.Release) libnupStoredJob {
	listed := len(j.Files) > 0
	j.Name = r.Name
	j.CreatedAt = ""
	j.Files = nil
	if j.Error != nil {
		j.Error.Message = ""
	}
	return libnupStoredJob{LibnupJob: j, FilesListed: listed}
}

func (s *Service) finishLibnup(ctx context.Context, p *libnup, key string, r core.Release, j LibnupJob) ([]byte, error) {
	if j.ID == "" || j.Status == "" {
		return nil, errors.New("libnup: incomplete job snapshot")
	}
	saved := libnupSnapshot(j, r)
	snapshot, _ := json.Marshal(saved)
	account := libnupAccount(p)
	// As in fromJob, a completed job without its file list is still pending.
	terminal := saved.terminal()
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	res, err := s.db.ExecContext(save, `UPDATE libnup_jobs SET remote_id=?,snapshot=?,
		title_key=CASE WHEN ?=1 THEN '' ELSE title_key END
		WHERE account=? AND release_key=? AND (remote_id='' OR remote_id=?)`, j.ID, string(snapshot), store.BoolInt(terminal), account, key, j.ID)
	cancel()
	if err != nil {
		return nil, errors.Join(core.ErrSubmissionUncertain, err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return nil, core.ErrSubmissionUncertain
	}
	if terminal {
		// Polling has no in-memory queue key. Match the exact account and
		// release, including a possible duplicate on a different account.
		selection := libnupProtocol(r) + "|" + key
		s.queuedMu.Lock()
		for queueKey, q := range s.queued {
			if q.libnupKey == selection && q.libnupAccount == account {
				s.deleteQueuedLocked(queueKey, q.hash)
			}
		}
		s.queuedMu.Unlock()
	}
	acq, err := p.fromJob(j, func(files []File) (File, error) { return chooseReleaseFile(files, r) })
	if err != nil {
		if pendingTorrent(err) != "" {
			return nil, core.ErrDownloadQueued
		}
		return nil, err
	}
	hash := r.InfoHash
	if hash == "" {
		sum := sha256.Sum256([]byte(key))
		hash = hex.EncodeToString(sum[:])
	}
	payload := Payload{PlaybackMode: "native", SourceProtocol: libnupProtocol(r), Key: key, Provider: p.cfg.ID, Kind: config.DebridLibnup, ReleaseID: r.ID, InfoHash: hash, TorrentID: acq.TorrentID, FileID: acq.File.ID, Path: acq.File.Path, Size: acq.File.Size, Target: r.Target, Release: r.Name}
	if payload.Size <= 0 {
		return nil, core.ErrNotAvailable
	}
	if p.cfg.Libnup.Playback == "stremio" || p.cfg.Libnup.Playback == "hybrid" {
		var nativeErr error
		if p.cfg.Libnup.Playback == "hybrid" {
			dl, err := p.Link(ctx, payload.handle())
			nativeErr = err
			if err == nil {
				payload.URL = dl.URL
				payload.Expires = dl.Expires
			}
		}
		if p.cfg.Libnup.Playback == "stremio" || nativeErr != nil {
			if s.libnupFallback == nil {
				return nil, ErrUnsupported
			}
			fallback, err := s.libnupFallback(egress.WithSourceProxy(ctx, p.cfg.Proxy), p.cfg, r, acq.File)
			if err != nil {
				return nil, err
			}
			if fallback.Size != acq.File.Size {
				return nil, core.ErrWrongContent
			}
			native := payload.handle()
			fallback.LibnupNative = &native
			fallback.Provider = p.cfg.ID
			fallback.TorrentID = acq.TorrentID
			fallback.FileID = acq.File.ID
			fallback.SourceProtocol = libnupProtocol(r)
			fallback.Path = acq.File.Path
			fallback.Key = key
			fallback.ReleaseID = r.ID
			fallback.Release = r.Name
			payload = fallback
		}
	}
	payload.DebridOnly = core.QuickSource(ctx) == "debrid"
	s.savePayload(ctx, payload)
	_, err = s.db.ExecContext(ctx, `UPDATE libnup_jobs SET file_id=? WHERE account=? AND release_key=?`, acq.File.ID, libnupAccount(p), key)
	if err != nil {
		return nil, err
	}
	return payload.Encode(), nil
}

// StartLibnup follows durable jobs after a restart. No source payloads or keys
// are written to the queue. A completed job directly updates its saved target.
func (s *Service) StartLibnup(ctx context.Context) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			s.observeLibnupViewing(ctx)
			s.pollLibnup(ctx)
			s.maintainLibnup(ctx)
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}
func (s *Service) pollLibnup(ctx context.Context) {
	if s == nil || s.db == nil {
		return
	}
	for _, e := range s.active() {
		p, ok := e.p.(*libnup)
		if !ok {
			continue
		}
		rows, err := s.db.QueryContext(ctx, `SELECT j.release_key,COALESCE(NULLIF(j.remote_id,''),s.remote_id,''),j.metadata,j.snapshot,j.file_id FROM libnup_jobs j LEFT JOIN libnup_submissions s ON j.account=s.account AND j.source_key=s.source_key WHERE j.account=?`, libnupAccount(p))
		if err != nil {
			continue
		}
		type item struct{ key, id, meta, snap, file string }
		var items []item
		for rows.Next() {
			var v item
			if rows.Scan(&v.key, &v.id, &v.meta, &v.snap, &v.file) == nil {
				items = append(items, v)
			}
		}
		_ = rows.Close()
		for _, v := range items {
			if ctx.Err() != nil {
				return
			}
			var old LibnupJob
			_ = json.Unmarshal([]byte(v.snap), &old)
			if v.id == "" || old.Status == "failed" || old.Status == "completed" && v.file != "" {
				continue
			}
			if e.blocked(s.now()) != nil {
				break
			}
			c, cancel := context.WithTimeout(ctx, 20*time.Second)
			j, err := s.followLibnup(c, p, v.id)
			if err == nil {
				var r core.Release
				if json.Unmarshal([]byte(v.meta), &r) == nil {
					_, _ = s.finishLibnup(c, p, v.key, r, j)
				}
			}
			cancel()
		}
	}
}
func (s *Service) LibnupDownloads(ctx context.Context, id string) ([]LibnupDownload, error) {
	e := s.entryByID(id)
	if e == nil {
		return nil, ErrGone
	}
	p, ok := e.p.(*libnup)
	if !ok {
		return nil, ErrUnsupported
	}
	out := []LibnupDownload{}
	if s.db == nil {
		return out, nil
	}
	pending := s.verdictWriter.pendingPayloads(s.db)
	rows, err := s.db.QueryContext(ctx, `SELECT j.release_key,j.metadata,j.snapshot,j.protected,COALESCE(p.payload,'') FROM libnup_jobs j LEFT JOIN debrid_payloads p ON p.release_key=j.release_key WHERE j.account=? ORDER BY j.created_at DESC`, libnupAccount(p))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, meta, snap, raw string
		var protected int
		if err = rows.Scan(&key, &meta, &snap, &protected, &raw); err != nil {
			return nil, err
		}
		var r core.Release
		var j LibnupJob
		if json.Unmarshal([]byte(meta), &r) != nil || json.Unmarshal([]byte(snap), &j) != nil {
			continue
		}
		item := LibnupDownload{Key: key, Release: r.Name, Source: r.Indexer, Protocol: libnupProtocol(r), Job: j, Protected: protected != 0}
		// A completed job can be visible before its file reaches the cache.
		// A reused release key alone cannot identify the account's transfer.
		write := pending[key]
		for _, data := range [...]string{write.raw, raw} {
			if data == "" || j.ID == "" {
				continue
			}
			payload, err := DecodePayload([]byte(data))
			if err == nil && payload.Provider == id && payload.TorrentID == j.ID && !write.removes(payload) {
				item.File, item.PlaybackMode = payload.Path, payload.PlaybackMode
				break
			}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (s *Service) LibnupAccount(ctx context.Context, id string) (LibnupUser, error) {
	e := s.entryByID(id)
	if e == nil {
		return LibnupUser{}, ErrGone
	}
	p, ok := e.p.(*libnup)
	if !ok {
		return LibnupUser{}, ErrUnsupported
	}
	return p.user(ctx)
}
func (s *Service) ProtectLibnup(ctx context.Context, id, key string, protect bool) error {
	s.libnupMaintenance.Lock()
	defer s.libnupMaintenance.Unlock()
	e := s.entryByID(id)
	if e == nil {
		return ErrGone
	}
	p, ok := e.p.(*libnup)
	if !ok || s.db == nil {
		return ErrUnsupported
	}
	v := 0
	if protect {
		v = 1
	}
	result, err := s.db.ExecContext(ctx, `UPDATE libnup_jobs SET protected=? WHERE account=? AND release_key=?`, v, libnupAccount(p), key)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		return fmt.Errorf("libnup: job not found")
	}
	return nil
}

// SetLibnupStremio supplies the existing addon resolver before workers start.
func (s *Service) SetLibnupStremio(resolve func(context.Context, config.DebridProvider, core.Release, File) (Payload, error)) {
	s.libnupFallback = resolve
}

func (s *Service) prefersLibnup() bool {
	for _, e := range s.active() {
		if e.config().Kind == "libnup" {
			p, ok := e.p.(*libnup)
			if ok && p.cfg.Libnup.Torrent {
				return true
			}
			continue
		}
		return false
	}
	return false
}

// LibnupAddLink is an owner-initiated DDL submission. The original URL only
// exists during POST; neither the queue nor its snapshots retain it.
func (s *Service) LibnupAddLink(ctx context.Context, id, link, name string) error {
	e := s.entryByID(id)
	if e == nil {
		return ErrGone
	}
	p, ok := e.p.(*libnup)
	if !ok || !p.cfg.Libnup.DDL {
		return ErrUnsupported
	}
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return core.ErrReleaseRejected
	}
	if name == "" || len(name) > 160 {
		return core.ErrReleaseRejected
	}
	sum := sha256.Sum256([]byte(link))
	r := core.Release{ID: "libnup-ddl-" + hex.EncodeToString(sum[:]), Name: name, Protocol: core.ProtocolHTTP, StreamURL: link, Indexer: "DDL"}
	ctx = context.WithValue(ctx, libnupSelectedAccount{}, id)
	_, err = s.acquireLibnup(ctx, r, nil)
	if errors.Is(err, core.ErrDownloadQueued) {
		return nil
	}
	return err
}

type libnupSelectedAccount struct{}

func (s *Service) refreshLibnup(ctx context.Context, old Payload) (Payload, error) {
	e := s.entryByID(old.Provider)
	if e == nil || !e.config().Enabled {
		return old, ErrGone
	}
	p, ok := e.p.(*libnup)
	if !ok {
		return old, ErrGone
	}
	handle := old.handle()
	if old.LibnupNative != nil {
		handle = *old.LibnupNative
	}
	if p.cfg.Libnup.Playback != "stremio" {
		dl, err := p.Link(ctx, handle)
		if err == nil {
			native := old
			native.Kind = "libnup"
			native.StreamProvider = ""
			native.PlaybackMode = "native"
			native.LibnupNative = nil
			native.TorrentID = handle.TorrentID
			native.FileID = handle.FileID
			native.Link = ""
			native.Headers = nil
			native.Origin = ""
			native.URL = dl.URL
			native.Expires = dl.Expires
			if dl.Size > 0 && dl.Size != old.Size {
				return old, core.ErrWrongContent
			}
			s.savePayload(ctx, native)
			return native, nil
		}
		if p.cfg.Libnup.Playback != "hybrid" {
			return old, err
		}
	}
	if s.db == nil || s.libnupFallback == nil {
		return old, ErrUnsupported
	}
	var meta string
	if err := s.db.QueryRowContext(ctx, `SELECT metadata FROM libnup_jobs WHERE account=? AND release_key=?`, libnupAccount(p), old.Key).Scan(&meta); err != nil {
		return old, err
	}
	var r core.Release
	if err := json.Unmarshal([]byte(meta), &r); err != nil {
		return old, err
	}
	fallback, err := s.libnupFallback(egress.WithSourceProxy(ctx, p.cfg.Proxy), p.cfg, r, File{ID: handle.FileID, Path: old.Path, Size: old.Size})
	if err != nil {
		return old, err
	}
	if fallback.Size != old.Size {
		return old, core.ErrWrongContent
	}
	fallback.DebridOnly = old.DebridOnly
	fallback.LibnupNative = &handle
	fallback.Provider = p.cfg.ID
	fallback.TorrentID = handle.TorrentID
	fallback.FileID = handle.FileID
	fallback.Key = old.Key
	fallback.ReleaseID = old.ReleaseID
	fallback.Path = old.Path
	fallback.Release = old.Release
	fallback.SourceProtocol = old.SourceProtocol
	fallback.PlaybackMode = "stremio"
	s.savePayload(ctx, fallback)
	return fallback, nil
}

type LibnupDeletion struct {
	Media    string `json:"media"`
	Reason   string `json:"reason"`
	Protocol string `json:"protocol"`
	Bytes    int64  `json:"bytes"`
	At       int64  `json:"at"`
}

func (s *Service) LibnupDeletions(ctx context.Context, id string) ([]LibnupDeletion, error) {
	e := s.entryByID(id)
	if e == nil {
		return nil, ErrGone
	}
	p, ok := e.p.(*libnup)
	if !ok || s.db == nil {
		return nil, ErrUnsupported
	}
	rows, err := s.db.QueryContext(ctx, `SELECT media,reason,protocol,bytes,deleted_at FROM libnup_deletions WHERE account=? ORDER BY deleted_at DESC LIMIT 100`, libnupAccount(p))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LibnupDeletion{}
	for rows.Next() {
		var v LibnupDeletion
		if err = rows.Scan(&v.Media, &v.Reason, &v.Protocol, &v.Bytes, &v.At); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
