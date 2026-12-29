package debrid

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// A manual pin is 1. Only a successful book guard may clear this automatic pin.
const libnupBookProtection = 2

// SetLibnupBookGuard is installed before maintenance starts. A video and
// an active book request may share a single remote transfer.
func (s *Service) SetLibnupBookGuard(inUse func(context.Context, string, string) (bool, error)) {
	s.libnupBookInUse = inUse
}

// SetLibnupSessions is called before the worker starts. Timeline evidence comes
// from actual sessions, never a file read, byte counter, seek or imported history.
func (s *Service) SetLibnupSessions(list func() []*core.PlaySession) { s.libnupSessions = list }
func completeLibnupViewing(p *core.PlaySession) bool {
	return p != nil && p.Resolution != nil && p.LiveChannel == nil && !p.Info.Estimated && p.Info.Duration > 0 && p.Failovers == 0 && p.Watched >= p.Info.Duration*98/100 && p.PlayedTo >= p.Info.Duration*98/100
}
func (s *Service) observeLibnupViewing(ctx context.Context) {
	if s == nil || s.db == nil || s.libnupSessions == nil {
		return
	}
	for _, session := range s.libnupSessions() {
		if !completeLibnupViewing(session) {
			continue
		}
		payload, err := DecodePayload(session.Resolution.NZB)
		if err != nil || payload.Kind != "libnup" && payload.LibnupNative == nil {
			continue
		}
		e := s.entryByID(payload.Provider)
		if e == nil {
			continue
		}
		p, ok := e.p.(*libnup)
		if !ok {
			continue
		}
		_, _ = s.db.ExecContext(ctx, `INSERT INTO libnup_watched(account,remote_id,file_id) VALUES(?,?,?) ON CONFLICT(account,remote_id,file_id) DO NOTHING`, libnupAccount(p), payload.TorrentID, payload.FileID)
	}
}

type libnupCandidate struct {
	id, media, protocol string
	created, size       int64
	protected           bool
}

func (s *Service) libnupCandidates(ctx context.Context, p *libnup) ([]libnupCandidate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT remote_id,metadata,snapshot,protected,created_at FROM libnup_jobs WHERE account=? AND remote_id<>'' ORDER BY created_at ASC`, libnupAccount(p))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	out := []libnupCandidate{}
	for rows.Next() {
		var id, meta, snap string
		var protected int
		var at int64
		if err = rows.Scan(&id, &meta, &snap, &protected, &at); err != nil {
			return nil, err
		}
		var r core.Release
		var j LibnupJob
		if json.Unmarshal([]byte(meta), &r) != nil || json.Unmarshal([]byte(snap), &j) != nil {
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if j.Status != "completed" {
			continue
		}
		// Allow libnupDelete to recheck temporary pins under the maintenance lock.
		pinned := protected != 0 && (protected != libnupBookProtection || s.libnupBookInUse == nil)
		out = append(out, libnupCandidate{id: id, media: r.Name, protocol: libnupProtocol(r), created: at, size: j.Size, protected: pinned})
	}
	return out, rows.Err()
}

func (s *Service) libnupRetentionAllowed(ctx context.Context, account, id string) error {
	var protected int
	readPolicy := func() error {
		var owned int
		err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(protected),0),COALESCE(MIN(owned),0)
			FROM libnup_jobs WHERE account=? AND remote_id=?`, account, id).Scan(&protected, &owned)
		if err != nil {
			return err
		}
		if owned != 1 {
			return ErrUnsupported
		}
		return nil
	}
	if err := readPolicy(); err != nil {
		return err
	}
	if s.libnupBookInUse != nil && (protected == 0 || protected == libnupBookProtection) {
		busy, err := s.libnupBookInUse(ctx, account, id)
		if err != nil {
			return err
		}
		if busy {
			return ErrUnsupported
		}
		if protected == libnupBookProtection {
			if _, err := s.db.ExecContext(ctx, `UPDATE libnup_jobs SET protected=0
				WHERE account=? AND remote_id=? AND protected=?`, account, id, libnupBookProtection); err != nil {
				return err
			}
			// A second release may still hold a manual pin on this remote item.
			if err := readPolicy(); err != nil {
				return err
			}
		}
	}
	if protected != 0 {
		return ErrUnsupported
	}
	return nil
}

// libnupDelete revalidates the remote item and every local protection just
// before deleting. Multi-file items are deliberately retained: no inference
// about the unseen episodes of a pack is safe from one watched target.
func (s *Service) libnupDelete(ctx context.Context, p *libnup, c libnupCandidate, reason string) error {
	current := s.entryByID(p.cfg.ID)
	if current == nil || current.p != p || !current.config().Enabled {
		return ErrUnsupported
	}
	if s.libnupIdle == nil || s.clusterNode() != nil {
		return ErrUnsupported
	}
	return s.libnupIdle(p.cfg.ID, c.id, func() error {
		if err := s.libnupRetentionAllowed(ctx, libnupAccount(p), c.id); err != nil {
			return err
		}
		j, err := p.job(ctx, c.id)
		if err != nil {
			return err
		}
		if j.ID != c.id || j.Status != "completed" || len(j.Files) != 1 || j.Files[0].Size <= 0 {
			return ErrUnsupported
		}
		if reason == "watched" {
			var count int
			if err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM libnup_watched WHERE account=? AND remote_id=? AND file_id=?`, libnupAccount(p), c.id, j.Files[0].ID).Scan(&count); err != nil {
				return err
			}
			if count == 0 {
				return ErrUnsupported
			}
		}
		var deleted struct {
			Deleted bool `json:"deleted"`
		}
		if err = p.request(ctx, "DELETE", "/files/"+url.PathEscape(c.id), "", nil, &deleted); err != nil {
			return err
		}
		if !deleted.Deleted {
			return errors.New("libnup: deletion not confirmed")
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO libnup_deletions(account,remote_id,reason,protocol,media,bytes,deleted_at) VALUES(?,?,?,?,?,?,?)`, libnupAccount(p), c.id, reason, c.protocol, c.media, j.Files[0].Size, s.now().Unix())
		if err != nil {
			return err
		}
		// Invalidate all targets of this item, including persistent playback reuse.
		rows, err := s.db.QueryContext(ctx, `SELECT release_key FROM libnup_jobs WHERE account=? AND remote_id=?`, libnupAccount(p), c.id)
		if err != nil {
			return err
		}
		var keys []string
		for rows.Next() {
			var key string
			if rows.Scan(&key) == nil {
				keys = append(keys, key)
			}
		}
		_ = rows.Close()
		for _, key := range keys {
			_, _ = s.db.ExecContext(ctx, `DELETE FROM debrid_payloads WHERE release_key=?`, key)
		}
		_, _ = s.db.ExecContext(ctx, `DELETE FROM libnup_jobs WHERE account=? AND remote_id=?`, libnupAccount(p), c.id)
		_, _ = s.db.ExecContext(ctx, `DELETE FROM libnup_submissions WHERE account=? AND remote_id=?`, libnupAccount(p), c.id)
		s.log.Info("Libnup deletion", "date", s.now().Format(time.RFC3339), "reason", reason, "protocol", c.protocol, "media", c.media, "bytes", j.Files[0].Size)
		return nil
	})
}
func (s *Service) maintainLibnup(ctx context.Context) {
	if s == nil || s.db == nil {
		return
	}
	s.libnupMaintenance.Lock()
	defer s.libnupMaintenance.Unlock()
	for _, e := range s.active() {
		p, ok := e.p.(*libnup)
		if !ok {
			continue
		}
		if p.cfg.Libnup.UsenetRetention != "watched" && p.cfg.Libnup.TorrentRetention != "watched" {
			continue
		}
		candidates, err := s.libnupCandidates(ctx, p)
		if err != nil {
			continue
		}
		for _, c := range candidates {
			if c.protected {
				continue
			}
			if c.protocol == "nzb" && p.cfg.Libnup.UsenetRetention == "watched" || c.protocol == "torrent" && p.cfg.Libnup.TorrentRetention == "watched" {
				_ = s.libnupDelete(ctx, p, c, "watched")
			}
		}
	}
}
func (s *Service) libnupSpace(ctx context.Context, p *libnup, required int64) error {
	if pseenv.StreamFirst() {
		if required <= 0 {
			return nil
		}
		u, err := p.user(ctx)
		if err != nil {
			return err
		}
		return checkStorage(u.Storage.Total, u.Storage.Used, required, int64(p.cfg.Libnup.FreeSpaceGB)*1_000_000_000)
	}
	if p.cfg.Libnup.TorrentRetention != "fifo" {
		return nil
	}
	s.libnupMaintenance.Lock()
	defer s.libnupMaintenance.Unlock()
	// Unknown source size cannot justify deleting anything.
	if required <= 0 {
		return nil
	}
	margin := int64(p.cfg.Libnup.FreeSpaceGB) * 1_000_000_000
	if required > 1<<62-margin {
		return ErrTooLarge
	}
	u, err := p.user(ctx)
	if err != nil {
		return err
	}
	if u.Storage.Total-u.Storage.Used >= required+margin {
		return nil
	}
	candidates, err := s.libnupCandidates(ctx, p)
	if err != nil {
		return err
	}
	for _, c := range candidates {
		if c.protocol != "torrent" || c.protected {
			continue
		}
		if err = s.libnupDelete(ctx, p, c, "storage_fifo"); err != nil {
			continue
		}
		u, err = p.user(ctx)
		if err != nil {
			return err
		}
		if u.Storage.Total-u.Storage.Used >= required+margin {
			return nil
		}
	}
	return ErrQuotaExceeded
}

// ErrStorageFull is returned only after a positive capacity check.
// A timeout or invalid reply must never submit a second job elsewhere.
type storageFallback struct{}

// StorageFallback is set only after a definite Libnup storage refusal.
func StorageFallback(ctx context.Context) bool {
	_, ok := ctx.Value(storageFallback{}).(fallbackAttempt)
	return ok
}

var ErrStorageFull = errors.New("libnup: insufficient storage")

func checkStorage(total, used, size, margin int64) error {
	if total <= 0 || used < 0 || size <= 0 || margin < 0 {
		return core.ErrDownloadRefused
	}
	if used >= total || total-used <= margin || total-used-margin < size {
		return ErrStorageFull
	}
	return nil
}
