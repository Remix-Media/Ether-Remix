package plexwatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/state"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.RegisterViewerTable("state_pse_history_repair", "pse_history_backup", "user_id", store.ViewerMergeDrop)
	store.Register("state_pse_history_repair", 1, `
 CREATE TABLE pse_history_backup (
 server_id INTEGER NOT NULL, account_id INTEGER NOT NULL, user_id INTEGER NOT NULL,
 rating_key INTEGER NOT NULL, pms_key INTEGER NOT NULL, history_id INTEGER PRIMARY KEY,
 viewed_at INTEGER NOT NULL, watch_version INTEGER NOT NULL, saved_at INTEGER NOT NULL
 );
 CREATE INDEX pse_history_viewer ON pse_history_backup(server_id,account_id,user_id);
 CREATE INDEX pse_history_item ON state_history(user_id,rating_key,viewed_at);`)
}

var ErrRepairChanged = errors.New("plexwatch: review required")
var ErrRepairBusy = errors.New("plexwatch: pause viewer sync first")

type RepairRequest struct {
	User     int64    `json:"userId"`
	Action   string   `json:"action"`
	Confirm  string   `json:"confirm"`
	Selected []string `json:"selected"`
}
type RepairItem struct {
	ID                        string `json:"id"`
	Title                     string `json:"title"`
	At                        int64  `json:"at"`
	Saved                     int64  `json:"saved,omitempty"`
	key                       core.RatingKey
	history, version, pms, ns int64
}

type repairDB interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Only the canonical single dated import can be reversed losslessly.
// An identical owner event is evidence for review, never proof of a mistake.
const repairCandidates = `SELECT w.rating_key,h.id,w.version,s.pms_key,h.viewed_at,0
 FROM plexwatch_pms_sent s JOIN state_watch w ON w.user_id=s.user_id AND w.rating_key=s.rating_key
 JOIN state_history h ON h.user_id=w.user_id AND h.rating_key=w.rating_key
 JOIN plexwatch_pms_viewer o ON o.server_id=s.server_id AND o.owner=1 AND o.user_id<>w.user_id
 WHERE s.server_id=? AND s.user_id=? AND s.remote_watched=1 AND s.local_watched=1 AND s.sent_at=0 AND s.offset_ms IN (-1,0) AND s.pms_key>0
 AND NOT EXISTS(SELECT 1 FROM plexwatch_pms_sent other WHERE other.user_id=s.user_id AND other.rating_key=s.rating_key AND other.server_id<>s.server_id)
 AND w.view_count=1 AND w.counted=1 AND w.view_offset_ns=0 AND w.last_viewed_at=h.viewed_at AND w.watch_at=h.viewed_at AND s.local_at=h.viewed_at
 AND h.imported=1 AND h.completed=1 AND h.viewed_at>0 AND h.view_type=1 AND h.device_id=0 AND h.snapshot=''
 AND NOT EXISTS(SELECT 1 FROM state_history x WHERE x.user_id=h.user_id AND x.rating_key=h.rating_key AND x.id<>h.id)
 AND EXISTS(SELECT 1 FROM state_history x WHERE x.user_id=o.user_id AND x.rating_key=h.rating_key AND x.viewed_at=h.viewed_at AND x.completed=1)
 ORDER BY h.viewed_at DESC,h.id`

const repairBackups = `SELECT b.rating_key,b.history_id,w.version,b.pms_key,b.viewed_at,b.saved_at
 FROM pse_history_backup b JOIN state_watch w ON w.user_id=b.user_id AND w.rating_key=b.rating_key
 JOIN plexwatch_pms_sent s ON s.user_id=b.user_id AND s.rating_key=b.rating_key AND s.server_id=b.server_id
 WHERE b.server_id=? AND b.user_id=? AND b.account_id=? AND w.version=b.watch_version+1
 AND w.view_count=0 AND w.view_offset_ns=0 AND w.last_viewed_at=0 AND s.pms_key=b.pms_key AND s.local_watched=0
 AND NOT EXISTS(SELECT 1 FROM state_history x WHERE x.user_id=b.user_id AND x.rating_key=b.rating_key)
 ORDER BY b.saved_at DESC,b.history_id`

// A restored watched flag is shared by all mappings of this viewer. No
// other server may be polling it while the repair changes updated_at.
func (s *Servers) repairMapping(ctx context.Context, db repairDB, server, account, user int64) (int64, error) {
	var uid, lease int64
	var owner int
	err := db.QueryRowContext(ctx, "SELECT user_id,owner,lease FROM plexwatch_pms_viewer WHERE server_id=? AND account_id=?", server, account).Scan(&uid, &owner, &lease)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrRepairChanged
	}
	if err != nil {
		return 0, err
	}
	if uid != user || user <= 0 || owner != 0 {
		return 0, ErrRepairChanged
	}
	var active int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM plexwatch_pms_viewer WHERE user_id=? AND (direction<>0 OR lease>?)", user, s.now().UnixNano()).Scan(&active); err != nil {
		return 0, err
	}
	if active != 0 {
		return 0, ErrRepairBusy
	}
	return lease, nil
}

func (s *Servers) repairRows(ctx context.Context, db repairDB, server, account, user int64, restore bool, seen map[int64]bool) ([]RepairItem, error) {
	if _, err := s.repairMapping(ctx, db, server, account, user); err != nil {
		return nil, err
	}
	query, args := repairCandidates, []any{server, user}
	if restore {
		query = repairBackups
		args = append(args, account)
	}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RepairItem{}
	for rows.Next() {
		var i RepairItem
		if err := rows.Scan(&i.key, &i.history, &i.version, &i.pms, &i.ns, &i.Saved); err != nil {
			return nil, err
		}
		if seen[i.pms] || !i.key.Valid() || (i.key.Kind() != core.KindMovie && i.key.Kind() != core.KindEpisode) {
			continue
		}
		i.At = time.Unix(0, i.ns).Unix()
		i.ID = fmt.Sprintf("%d-%d-%d-%d-%d-%d-%d-%d", server, account, user, i.key, i.history, i.version, i.pms, i.ns)
		items = append(items, i)
	}
	return items, rows.Err()
}

// The normal incremental reader tolerates missing pagination metadata.
// Here a missing page must never look like an empty playback history.
func (p *pmsPair) repairHistoryPage(ctx context.Context, start int) ([]pmsMetadata, int, error) {
	q := url.Values{
		"accountID":              {strconv.FormatInt(p.accountID, 10)},
		"sort":                   {"viewedAt:asc"},
		"X-Plex-Container-Start": {strconv.Itoa(start)},
		"X-Plex-Container-Size":  {strconv.Itoa(pmsHistoryPage)},
	}
	var out struct {
		Container struct {
			Size    *flexInt      `json:"size"`
			Total   *flexInt      `json:"totalSize"`
			Offset  *flexInt      `json:"offset"`
			Entries []pmsMetadata `json:"Metadata"`
		} `json:"MediaContainer"`
	}
	if err := p.client.get(ctx, "/status/sessions/history/all", q, p.serverToken, &out); err != nil {
		return nil, 0, err
	}
	c := out.Container
	if c.Total == nil || c.Size == nil || int(*c.Size) != len(c.Entries) || len(c.Entries) > pmsHistoryPage ||
		(c.Offset == nil && start != 0) || (c.Offset != nil && int(*c.Offset) != start) || *c.Total > 100000 || *c.Total < 0 {
		return nil, 0, ErrRepairChanged
	}
	return c.Entries, int(*c.Total), nil
}

// Read every page again on confirmation, outside the write transaction.
func (s *Servers) repairSeen(ctx context.Context, server, account, user int64) (map[int64]bool, error) {
	lease, err := s.repairMapping(ctx, s.db, server, account, user)
	if err != nil {
		return nil, err
	}
	p, err := s.loadPair(ctx, server, account, lease)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRepairChanged
	}
	if err != nil {
		return nil, err
	}
	if p.userID != user || p.owner || p.direction != 0 {
		return nil, ErrRepairChanged
	}
	machine, _, err := p.client.identity(ctx, p.serverToken)
	if err != nil {
		return nil, err
	}
	if machine != p.machineID {
		return nil, ErrRepairChanged
	}
	accounts, err := p.client.accounts(ctx, p.serverToken)
	if err != nil {
		return nil, err
	}
	found := false
	for _, a := range accounts {
		if a.ID == account {
			found = true
		}
	}
	if !found {
		return nil, ErrRepairChanged
	}
	seen := map[int64]bool{}
	total := -1
	for start := 0; start < 100000; {
		page, n, err := p.repairHistoryPage(ctx, start)
		if err != nil {
			return nil, err
		}
		if total >= 0 && n != total {
			return nil, ErrRepairChanged
		}
		total = n
		for _, entry := range page {
			if int64(entry.AccountID) != account || entry.RatingKey <= 0 {
				return nil, ErrRepairChanged
			}
			seen[int64(entry.RatingKey)] = true
		}
		start += len(page)
		if start == total {
			return seen, nil
		}
		if len(page) == 0 || start > total {
			return nil, ErrRepairChanged
		}
	}
	return nil, ErrRepairChanged
}

func (s *Servers) RepairHistory(ctx context.Context, server, account int64, r RepairRequest) ([]RepairItem, error) {
	restore := r.Action == "backups" || r.Action == "restore"
	apply := r.Action == "apply" || r.Action == "restore"
	if !apply && r.Action != "preview" && r.Action != "backups" {
		return nil, ErrRepairChanged
	}
	if apply && (len(r.Selected) == 0 || len(r.Selected) > 100 || r.Confirm != fmt.Sprint(r.User)) {
		return nil, ErrRepairChanged
	}
	var seen map[int64]bool
	var err error
	if !restore {
		seen, err = s.repairSeen(ctx, server, account, r.User)
		if err != nil {
			return nil, err
		}
	}
	if !apply {
		items, err := s.repairRows(ctx, s.db, server, account, r.User, restore, seen)
		if err != nil {
			return nil, err
		}
		for j := range items {
			items[j].Title = s.localTitle(ctx, items[j].key)
		}
		return items, nil
	}
	err = s.state.RepairImportedHistory(ctx, r.User, restore, func(tx *sql.Tx) ([]core.RatingKey, error) {
		// Lock all paused mappings. The worker also considers a lease expired
		// when its timestamp is no later than the current clock.
		if _, err := tx.ExecContext(ctx, "UPDATE plexwatch_pms_viewer SET lease=0 WHERE user_id=? AND lease<=? AND direction=0", r.User, s.now().UnixNano()); err != nil {
			return nil, err
		}
		items, err := s.repairRows(ctx, tx, server, account, r.User, restore, seen)
		if err != nil {
			return nil, err
		}
		byID := map[string]RepairItem{}
		for _, item := range items {
			byID[item.ID] = item
		}
		keys := []core.RatingKey{}
		now := s.now().UnixNano()
		for _, id := range r.Selected {
			item, ok := byID[id]
			if !ok {
				return nil, ErrRepairChanged
			}
			delete(byID, id)
			if err := item.edit(ctx, tx, server, account, r.User, now, restore); err != nil {
				return nil, err
			}
			keys = append(keys, item.key)
		}
		return keys, nil
	})
	return []RepairItem{}, err
}

func repairOne(ctx context.Context, tx *sql.Tx, q string, args ...any) error {
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrRepairChanged
	}
	return nil
}

func (i RepairItem) edit(ctx context.Context, tx *sql.Tx, server, account, user, now int64, restore bool) error {
	watched, last, clock := 0, int64(0), now
	if restore {
		watched, last, clock = 1, i.ns, i.ns
		if err := repairOne(ctx, tx, `INSERT INTO state_history(id,user_id,rating_key,viewed_at,completed,imported) VALUES(?,?,?,?,1,1)`, i.history, user, i.key, i.ns); err != nil {
			return err
		}
		if err := repairOne(ctx, tx, "DELETE FROM pse_history_backup WHERE history_id=? AND user_id=?", i.history, user); err != nil {
			return err
		}
	} else {
		if err := repairOne(ctx, tx, `INSERT INTO pse_history_backup(server_id,account_id,user_id,rating_key,pms_key,history_id,viewed_at,watch_version,saved_at) VALUES(?,?,?,?,?,?,?,?,?)`, server, account, user, i.key, i.pms, i.history, i.ns, i.version, time.Unix(0, now).Unix()); err != nil {
			return err
		}
		if err := state.RemoveFalseImport(ctx, tx, user, i.history); err != nil {
			return err
		}
	}
	if err := repairOne(ctx, tx, `UPDATE state_watch SET view_count=?,counted=?,last_viewed_at=?,watch_at=?,updated_at=?,version=version+1 WHERE user_id=? AND rating_key=? AND version=?`, watched, watched, last, clock, now, user, i.key, i.version); err != nil {
		return err
	}
	// Do not turn the local repair into a remote unscrobble.
	return repairOne(ctx, tx, `UPDATE plexwatch_pms_sent SET local_watched=? WHERE server_id=? AND user_id=? AND rating_key=? AND pms_key=?`, watched, server, user, i.key, i.pms)
}
