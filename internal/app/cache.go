package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui/netimage"
)

// cacheOpMu serializes pruning, measuring and clearing the local image cache.
var cacheOpMu sync.Mutex

// defaultNetimageDir is where mygo's netimage package stores downloaded
// pictures on disk.
func defaultNetimageDir() string {
	root, err := os.UserCacheDir()
	if err != nil || root == "" {
		return ""
	}
	return filepath.Join(root, "mygo-netimage")
}

func resolveAppCacheDir(storeDir string) string {
	if custom := strings.TrimSpace(os.Getenv("MOVIEGO_CACHE_DIR")); custom != "" {
		return custom
	}
	if dir := defaultNetimageDir(); dir != "" {
		return dir
	}
	return filepath.Join(storeDir, "cache")
}

func cacheDirSize(dir string) int64 {
	if dir == "" {
		return 0
	}
	var total int64
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		total += info.Size()
	}
	return total
}

// pruneCacheDir removes the oldest cached pictures until the directory is
// no larger than limit bytes. A picture body and its metadata file are
// removed together.
func pruneCacheDir(dir string, limit int64) {
	if dir == "" || limit <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path string
		size int64
		at   time.Time
	}
	var items []item
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		full := filepath.Join(dir, name)
		info, err := e.Info()
		if err != nil {
			continue
		}
		if strings.HasPrefix(name, "tmp-") {
			_ = os.Remove(full)
			continue
		}
		if strings.HasSuffix(name, ".json") {
			// Metadata is counted and removed with its picture body.
			if _, err := os.Stat(strings.TrimSuffix(full, ".json")); err != nil {
				_ = os.Remove(full)
			}
			continue
		}
		size := info.Size()
		if meta, err := os.Stat(full + ".json"); err == nil {
			size += meta.Size()
		}
		total += size
		items = append(items, item{path: full, size: size, at: info.ModTime()})
	}
	if total <= limit {
		return
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.Before(items[j].at) })
	for _, it := range items {
		if total <= limit {
			return
		}
		_ = os.Remove(it.path)
		_ = os.Remove(it.path + ".json")
		total -= it.size
	}
}

// removeCacheDirContents empties dir while keeping the directory itself.
func removeCacheDirContents(dir string) {
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

func formatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	val := float64(n) / unit
	units := []string{"KB", "MB", "GB", "TB"}
	i := 0
	for val >= unit && i < len(units)-1 {
		val /= unit
		i++
	}
	if val >= 100 {
		return fmt.Sprintf("%.0f %s", val, units[i])
	}
	if val >= 10 {
		return fmt.Sprintf("%.1f %s", val, units[i])
	}
	return fmt.Sprintf("%.1f %s", val, units[i])
}

func mbString(mb int) string {
	if mb <= 0 {
		mb = 512
	}
	return strconv.Itoa(mb)
}

func parseMB(v string) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 512
	}
	return n
}

func cacheLimitLabel(v string) string {
	return formatBytes(int64(parseMB(v)) << 20)
}

func cacheLimitOptions() []string {
	return []string{"128", "256", "512", "1024", "2048", "5120"}
}

func (a *App) cacheLimitBytes() int64 {
	mb := a.store.Settings().CacheLimitMB
	if mb <= 0 {
		mb = 512
	}
	return int64(mb) << 20
}

// enforceCacheLimit applies the configured cap to the image cache directory.
func (a *App) enforceCacheLimit() {
	limit := a.cacheLimitBytes()
	cacheOpMu.Lock()
	pruneCacheDir(a.cacheDir, limit)
	cacheOpMu.Unlock()
}

// refreshCacheSize updates the displayed size of the local cache.
func (a *App) refreshCacheSize() {
	cacheOpMu.Lock()
	size := cacheDirSize(a.cacheDir)
	cacheOpMu.Unlock()
	a.cacheBytes.Set(size)
}

// clearAppCaches removes downloaded pictures, decoded in-memory poster
// data and cached Douban metadata.
func (a *App) clearAppCaches() {
	cacheOpMu.Lock()
	if a.cacheDir != "" && a.cacheDir == defaultNetimageDir() {
		netimage.Clear()
	} else if a.cacheDir != "" {
		removeCacheDirContents(a.cacheDir)
	}
	cacheOpMu.Unlock()
	dataPosters.clear()
	if a.meta != nil {
		a.meta.ClearCache()
	}
	a.refreshCacheSize()
	a.toast(T("缓存已清除"))
}

func (a *App) runCacheJanitor() {
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-a.uiCtx.Done():
				return
			case <-ticker.C:
				a.enforceCacheLimit()
				if c := a.ctx; c != nil {
					c.Post(a.refreshCacheSize)
				}
			}
		}
	}()
}
