package remuxdb

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/atomicfile"
)

const diskLimit = 128 << 20
const maxAge = 30 * 24 * time.Hour

type diskEntry struct {
	Saved    time.Time
	Versions []Version
}

// Keep instance URLs and title identifiers out of file names.
func (s *Service) diskPath(base, id string) string {
	return filepath.Join(s.opts.CacheDir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(base+"\x00"+id))))
}

func (s *Service) readDisk(base, id string) (diskEntry, bool) {
	f, err := os.Open(s.diskPath(base, id))
	if err != nil {
		return diskEntry{}, false
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBody+1))
	var e diskEntry
	if err != nil || len(raw) > maxBody || json.Unmarshal(raw, &e) != nil || len(e.Versions) == 0 {
		return diskEntry{}, false
	}
	age := s.opts.Now().Sub(e.Saved)
	return e, age >= 0 && age < maxAge
}

// Only background workers touch disk. Serialize writers so pruning observes
// a consistent budget even when two lookups finish together.
func (s *Service) writeDisk(base, id string, versions []Version, now time.Time) error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	path := s.diskPath(base, id)
	if len(versions) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.Marshal(diskEntry{now, versions})
	if err != nil {
		return err
	}
	if len(data) > maxBody {
		return fmt.Errorf("cache entry exceeds size limit")
	}
	if err = os.MkdirAll(s.opts.CacheDir, 0700); err != nil {
		return err
	}
	if err = atomicfile.Write(path, data, 0600); err != nil {
		return err
	}
	entries, err := os.ReadDir(s.opts.CacheDir)
	if err != nil {
		return err
	}
	var files []os.FileInfo
	var total int64
	for _, d := range entries {
		if !d.Type().IsRegular() || len(d.Name()) != 69 || !strings.HasSuffix(d.Name(), ".json") {
			continue
		}
		info, err := d.Info()
		if err != nil {
			continue
		}
		total += info.Size()
		files = append(files, info)
	}
	slices.SortFunc(files, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, f := range files {
		if total <= diskLimit && now.Sub(f.ModTime()) < maxAge {
			break
		}
		if err := os.Remove(filepath.Join(s.opts.CacheDir, f.Name())); err != nil {
			return err
		}
		total -= f.Size()
	}
	return nil
}
