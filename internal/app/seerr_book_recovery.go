package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/braedonsaunders/ether/internal/atomicfile"
	"github.com/braedonsaunders/ether/internal/debrid"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

// Only used if the provider returned an ID and SQLite could not record it.
// Both the disk name and the sealed value are bound to account and source.
func (a *App) bookAckPath(b debrid.BookJob) string {
	name := fmt.Sprintf("%x", sha256.Sum256([]byte(b.Account+"\x00"+b.SourceKey)))
	return filepath.Join(a.opts.DataDir, "seerr-transfers", name)
}

func (a *App) saveBookAck(b debrid.BookJob) error {
	path := a.bookAckPath(b)
	sealed, err := a.cfg.Seal("seerr.transfer/"+filepath.Base(path), []byte(b.ID))
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return atomicfile.Write(path, []byte(sealed), 0600)
}

func (a *App) restoreBookAck(ctx context.Context, b debrid.BookJob) (debrid.BookJob, error) {
	path := a.bookAckPath(b)
	sealed, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return a.debrid.RecoverBook(ctx, b)
	}
	if err != nil {
		return b, err
	}
	id, err := a.cfg.Unseal("seerr.transfer/"+filepath.Base(path), string(sealed))
	if err != nil {
		return b, err
	}
	b.ID = string(id)
	if err = a.debrid.RecordBookID(ctx, b); err != nil {
		return b, err
	}
	_ = os.Remove(path)
	return b, nil
}

// Reconcile only the intent saved before submission. A missing or ambiguous
// result remains visible for review and never authorizes another POST.
func (a *App) recoverBookTransfer(ctx context.Context, c requests.Config, s *requests.Service, b requests.Audio, r bookReceipt) {
	if _, active := a.seerrSubmitting.Load(b.ID); active {
		return
	}
	if r.Hash != "" {
		target, q, err := hydraBooks()
		if err != nil || r.Hydranos != bookTarget(target) || q.VerifyTarget(ctx, "Remix Ebooks", "VPN1") != nil {
			return
		}
		t, err := q.Get(ctx, r.Hash)
		if err != nil || t == nil || t.Category != "Remix Ebooks" {
			return
		}
	} else {
		if a.debrid == nil || r.Job.SourceKey == "" || r.Job.Account == "" {
			return
		}
		job, err := a.restoreBookAck(ctx, r.Job)
		if err != nil || job.ID == "" {
			return
		}
		r.Job = job
	}
	r.Pending = false
	if raw, err := json.Marshal(r); err == nil {
		_ = s.MoveAudio(ctx, c, b, "acquiring", string(raw), "")
	}
}

// Check every scope, even when dispatch was disabled or ownership changed.
// MoveAudio releases the direct source claim only after import or cancellation.
func (a *App) libnupBookInUse(ctx context.Context, account, id string) (bool, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT a.receipt FROM pse_request_audio a
		JOIN libnup_submissions s ON a.epub=('direct/' || s.source_key)
		WHERE s.account=? AND s.remote_id=? AND a.state IN ('uncertain','acquiring','importing')`, account, id)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		var r bookReceipt
		if json.Unmarshal([]byte(raw), &r) != nil {
			return true, nil
		}
		if r.Hydranos != "" && r.Hash != "" {
			continue
		}
		// Different accounts may contain copies of the same source.
		// If we cannot identify the account, retain the file.
		if r.Job.Account == "" || r.Job.Account == account {
			return true, nil
		}
	}
	return false, rows.Err()
}
