package remuxdb

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/braedonsaunders/ether/internal/atomicfile"
)

const diskLimit = 128 << 20
const maxAge = 30 * 24 * time.Hour

var cacheFile = regexp.MustCompile(`^[a-f0-9]{64}\.json$`)
var cacheTemp = regexp.MustCompile(`^\.[a-f0-9]{64}\.json\.[0-9]+\.tmp$`)

type diskEntry struct {
	Generation uint64
	Saved      time.Time
	Versions   []Version
}

// Keep instance URLs and title identifiers out of file names.
func (s *Service) diskPath(base, id string) string {
	return filepath.Join(s.opts.CacheDir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(base+"\x00"+id))))
}

func (s *Service) diskEnabled(base string, generation uint64) bool {
	if s.opts.Config == nil {
		return true
	}
	cfg := s.opts.Config()
	return cfg.Enabled && cfg.PersistentCache && normBaseURL(cfg.BaseURL) == base && cfg.CacheGeneration == generation
}

func (s *Service) readDisk(base, id string, generation uint64) (diskEntry, bool) {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	if !s.diskEnabled(base, generation) {
		return diskEntry{}, false
	}
	if !s.diskChecked {
		err := s.pruneDisk(s.opts.Now(), 0)
		s.diskChecked = err == nil || os.IsNotExist(err)
	}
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
	return e, e.Generation == generation && s.diskEnabled(base, generation) && age >= 0 && age < maxAge
}

// Only background workers touch disk. Serialize writers so pruning observes
// a consistent budget even when two lookups finish together.
func (s *Service) writeDisk(base, id string, versions []Version, now time.Time, generation uint64) error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	if !s.diskEnabled(base, generation) {
		return nil
	}
	path := s.diskPath(base, id)
	if len(versions) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			// Invalidate the content even if the directory forbids unlinking.
			return atomicfile.Write(path, []byte("{}"), 0600)
		}
		return nil
	}
	data, err := json.Marshal(diskEntry{Generation: generation, Saved: now, Versions: versions})
	if err != nil {
		return err
	}
	if len(data) > maxBody {
		return fmt.Errorf("cache entry exceeds size limit")
	}
	if err = os.MkdirAll(s.opts.CacheDir, 0700); err != nil {
		return err
	}
	if err = s.pruneDisk(now, int64(len(data))); err != nil {
		return err
	}
	if !s.diskEnabled(base, generation) {
		return nil
	}
	return atomicfile.Write(path, data, 0600)
}

// Reserve space before the atomic rename, counting the previous copy until replaced.
func (s *Service) pruneDisk(now time.Time, reserve int64) error {
	entries, err := os.ReadDir(s.opts.CacheDir)
	if err != nil {
		return err
	}
	var files []os.FileInfo
	total := reserve
	for _, d := range entries {
		if !d.Type().IsRegular() {
			continue
		}
		if cacheTemp.MatchString(d.Name()) {
			if err := os.Remove(filepath.Join(s.opts.CacheDir, d.Name())); err != nil {
				return err
			}
			continue
		}
		if !cacheFile.MatchString(d.Name()) {
			continue
		}
		info, err := d.Info()
		if err != nil {
			return err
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
