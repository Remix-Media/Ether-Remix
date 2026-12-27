package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/atomicfile"
	"github.com/braedonsaunders/ether/internal/pse/requests"
)

type seerrConversion struct {
	Job, Revision, Receipt string
}

// Scope acknowledgements to the same Seerr endpoint as the request table.
func conversionPrefix(c requests.Config) string {
	return fmt.Sprintf("%x-", sha256.Sum256([]byte(c.Base)))
}

// Piper has accepted the conversion. If the database is temporarily
// unavailable, keep only the sealed acknowledgement, never the EPUB.
func (a *App) saveSeerrConversion(ctx context.Context, s *requests.Service, c requests.Config, b requests.Audio, job, revision string) {
	b.State = "uncertain"
	save, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	if s.MoveAudio(save, c, b, "conversion", job, revision) == nil {
		return
	}
	dir := filepath.Join(a.opts.DataDir, "seerr-conversions")
	name := conversionPrefix(c) + strconv.FormatInt(b.ID, 10)
	raw, _ := json.Marshal(seerrConversion{job, revision, b.Receipt})
	sealed, err := a.cfg.Seal("seerr.conversion/"+name, raw)
	if err != nil || os.MkdirAll(dir, 0700) != nil || atomicfile.Write(filepath.Join(dir, name), []byte(sealed), 0600) != nil {
		a.log.Error("SeerrNG : suivi Piper non enregistré, vérifier la conversion locale", "request", b.ID)
		return
	}
	a.log.Warn("SeerrNG : enregistrement du suivi Piper reporté", "request", b.ID)
}

// Replay only the acknowledgement. Never submit another job or attach it
// to a different transfer, even after a restart or an endpoint change.
func (a *App) restoreSeerrConversions(ctx context.Context, c requests.Config, s *requests.Service) {
	dir := filepath.Join(a.opts.DataDir, "seerr-conversions")
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	prefix := conversionPrefix(c)
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		suffix, ok := strings.CutPrefix(f.Name(), prefix)
		if !ok || !f.Type().IsRegular() {
			continue
		}
		id, err := strconv.ParseInt(suffix, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		path := filepath.Join(dir, f.Name())
		sealed, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		raw, err := a.cfg.Unseal("seerr.conversion/"+f.Name(), string(sealed))
		var ack seerrConversion
		if err != nil || json.Unmarshal(raw, &ack) != nil || !ttsRoute.MatchString("/jobs/"+ack.Job) || len(ack.Job) != 32 {
			continue
		}
		b, err := s.AudioItem(ctx, c, id)
		if err != nil || b.Kind != "ebook" {
			continue
		}
		if b.State == "conversion" && b.Receipt == ack.Job ||
			b.State == "uncertain" && b.Receipt == ack.Receipt && s.MoveAudio(ctx, c, b, "conversion", ack.Job, ack.Revision) == nil {
			_ = os.Remove(path)
		}
	}
}
