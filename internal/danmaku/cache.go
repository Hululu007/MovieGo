package danmaku

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultDiskCacheMaxAge   = 7 * 24 * time.Hour
	defaultDiskCacheMaxBytes = 200 << 20
)

// diskCache stores raw comment JSON responses on disk so rewatching an
// episode or switching back to a candidate does not download it again.
type diskCache struct {
	dir      string
	maxAge   time.Duration
	maxBytes int64
	mu       sync.Mutex
}

func newDefaultDiskCache() *diskCache {
	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		return nil
	}
	dir := filepath.Join(base, "MovieGo", "danmaku")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	return &diskCache{dir: dir, maxAge: defaultDiskCacheMaxAge, maxBytes: defaultDiskCacheMaxBytes}
}

func diskCacheKey(cand Candidate) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(cand.Name) + "\n" + strings.TrimSpace(cand.URL)))
	return hex.EncodeToString(sum[:])
}

func (c *diskCache) file(key string) string {
	return filepath.Join(c.dir, key+".json")
}

func (c *diskCache) read(key string) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	path := c.file(key)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, false
	}
	if c.maxAge > 0 && time.Since(info.ModTime()) > c.maxAge {
		_ = os.Remove(path)
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return data, true
}

func (c *diskCache) write(key string, data []byte) {
	if c == nil || len(data) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	path := c.file(key)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return
	}
	c.evictLocked()
}

type cacheEntry struct {
	path    string
	modTime time.Time
	size    int64
}

func (c *diskCache) evictLocked() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	var files []cacheEntry
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		path := filepath.Join(c.dir, entry.Name())
		if strings.HasSuffix(entry.Name(), ".tmp") ||
			(c.maxAge > 0 && time.Since(info.ModTime()) > c.maxAge) {
			_ = os.Remove(path)
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		files = append(files, cacheEntry{path: path, modTime: info.ModTime(), size: info.Size()})
		total += info.Size()
	}
	if c.maxBytes <= 0 || total <= c.maxBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modTime.Before(files[j].modTime) })
	for _, f := range files {
		if total <= c.maxBytes {
			break
		}
		if err := os.Remove(f.path); err == nil {
			total -= f.size
		}
	}
}
