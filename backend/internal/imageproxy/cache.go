package imageproxy

import (
	"container/list"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type diskImageMeta struct {
	dataPath    string
	metaPath    string
	contentType string
	etag        string
	size        int64
	modTime     time.Time
}

func (m *diskImageMeta) toResult() *Result {
	return &Result{
		ContentType: m.contentType,
		ETag:        m.etag,
		Size:        m.size,
		dataPath:    m.dataPath,
		metaPath:    m.metaPath,
	}
}

func (p *Proxy) cachePaths(key string) (dataPath, metaPath string) {
	sub := filepath.Join(p.cacheDir, key[:2])
	return filepath.Join(sub, key+".bin"), filepath.Join(sub, key+".ct")
}

// peekDiskCache checks metadata (.ct) and file existence (.bin) without reading
// image bytes into memory, allowing 304/HEAD fast-paths and streaming 200 responses.
func (p *Proxy) peekDiskCache(key, etag string) (*diskImageMeta, bool) {
	if p.cacheDir == "" {
		return nil, false
	}
	dataPath, metaPath := p.cachePaths(key)
	ctBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, false
	}
	ct := strings.ToLower(strings.TrimSpace(string(ctBytes)))
	if !allowedContentTypes[ct] {
		return nil, false
	}
	info, err := os.Stat(dataPath)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return nil, false
	}
	return &diskImageMeta{
		dataPath:    dataPath,
		metaPath:    metaPath,
		contentType: ct,
		etag:        etag,
		size:        info.Size(),
		modTime:     info.ModTime(),
	}, true
}

// maybeTouchDiskCache refreshes .bin mtime asynchronously at most once per
// touchInterval so PruneDiskCache approximates LRU without per-hit write amplification.
func (p *Proxy) maybeTouchDiskCache(meta *diskImageMeta) {
	if p.cacheDir == "" || meta == nil || meta.dataPath == "" || p.touchInterval <= 0 {
		return
	}
	if time.Since(meta.modTime) < p.touchInterval {
		return
	}
	select {
	case p.touchCh <- meta.dataPath:
	default:
		return
	}
	if p.touchDraining.CompareAndSwap(false, true) {
		go p.drainTouchQueue()
	}
}

func (p *Proxy) drainTouchQueue() {
	for {
		seen := make(map[string]struct{}, 16)
		for {
			select {
			case path := <-p.touchCh:
				if _, dup := seen[path]; dup {
					continue
				}
				seen[path] = struct{}{}
				now := time.Now()
				_ = os.Chtimes(path, now, now)
			default:
				goto done
			}
		}
	done:
		p.touchDraining.Store(false)
		// Re-check after releasing the draining flag so items enqueued concurrently
		// right before Store(false) are never stranded in touchCh.
		if len(p.touchCh) == 0 || !p.touchDraining.CompareAndSwap(false, true) {
			return
		}
	}
}

func writeAtomicFile(dir, target string, content []byte) error {
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// streamToDisk streams upstream image bytes directly into a same-filesystem temp file
// inside cacheDir (avoiding 10-24 MiB io.ReadAll heap spikes and cross-device EXDEV renames),
// then atomically commits .bin and .ct.
func (p *Proxy) streamToDisk(key, etag, ct string, head []byte, body io.Reader, hasMore bool) (*diskImageMeta, error) {
	dataPath, metaPath := p.cachePaths(key)
	dir := filepath.Dir(dataPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("cache dir failed: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return nil, fmt.Errorf("cache temp file failed: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(head); err != nil {
		cleanupTmp()
		return nil, fmt.Errorf("cache write failed: %w", err)
	}
	totalSize := int64(len(head))
	if hasMore {
		remainLimit := int64(MaxImageBytes) - totalSize + 1
		copied, copyErr := io.Copy(tmp, io.LimitReader(body, remainLimit))
		if copyErr != nil {
			cleanupTmp()
			return nil, fmt.Errorf("read upstream image failed: %w", copyErr)
		}
		totalSize += copied
		if totalSize > MaxImageBytes {
			cleanupTmp()
			return nil, errExceedsLimit
		}
	}

	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("cache close failed: %w", err)
	}
	if err := os.Rename(tmpPath, dataPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("cache commit failed: %w", err)
	}
	if err := writeAtomicFile(dir, metaPath, []byte(ct)); err != nil {
		_ = os.Remove(dataPath)
		return nil, fmt.Errorf("cache meta commit failed: %w", err)
	}

	p.maybeSchedulePrune()

	return &diskImageMeta{
		dataPath:    dataPath,
		metaPath:    metaPath,
		contentType: ct,
		etag:        etag,
		size:        totalSize,
		modTime:     time.Now(),
	}, nil
}

func (p *Proxy) maybeSchedulePrune() {
	if p.maxCacheBytes <= 0 {
		return
	}
	n := p.writeCount.Add(1)
	if n%pruneEveryWrites == 0 && p.pruning.CompareAndSwap(false, true) {
		go func() {
			defer p.pruning.Store(false)
			p.PruneDiskCache()
		}()
	}
}

// PruneDiskCache evicts least-recently-used (.bin mtime refreshed by maybeTouchDiskCache)
// .bin/.ct pairs when total disk usage exceeds maxCacheBytes, trimming back down to 80%
// watermark while cleaning up orphaned .tmp-* files left by interrupted writes.
func (p *Proxy) PruneDiskCache() {
	if p.cacheDir == "" || p.maxCacheBytes <= 0 {
		return
	}
	type diskEntry struct {
		dataPath string
		metaPath string
		size     int64
		modTime  time.Time
	}
	var (
		entries   []diskEntry
		totalSize int64
	)
	now := time.Now()
	staleTmpCutoff := now.Add(-staleTmpAge)
	_ = filepath.WalkDir(p.cacheDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".tmp-") {
			if info, statErr := d.Info(); statErr == nil && info.ModTime().Before(staleTmpCutoff) {
				_ = os.Remove(path)
			}
			return nil
		}
		if strings.HasSuffix(name, ".ct") {
			binPath := strings.TrimSuffix(path, ".ct") + ".bin"
			if _, statErr := os.Stat(binPath); os.IsNotExist(statErr) {
				if info, infoErr := d.Info(); infoErr == nil && info.ModTime().Before(staleTmpCutoff) {
					_ = os.Remove(path)
				}
			}
			return nil
		}
		if !strings.HasSuffix(name, ".bin") {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		sz := info.Size()
		totalSize += sz
		entries = append(entries, diskEntry{
			dataPath: path,
			metaPath: strings.TrimSuffix(path, ".bin") + ".ct",
			size:     sz,
			modTime:  info.ModTime(),
		})
		return nil
	})

	if totalSize <= p.maxCacheBytes {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].modTime.Before(entries[j].modTime)
	})
	targetBytes := p.maxCacheBytes * 80 / 100
	recentCutoff := now.Add(-p.recentProtectAge)

	// Pass 1: prefer evicting entries older than recentProtectAge so files that just
	// finished streaming to disk are never deleted before in-flight waiters open them.
	// Always remove .ct metadata before .bin payload (reverse of commit order) so
	// concurrent readers stop seeing the entry before the payload vanishes.
	var recent []diskEntry
	for _, e := range entries {
		if totalSize <= targetBytes {
			return
		}
		if p.recentProtectAge > 0 && e.modTime.After(recentCutoff) {
			recent = append(recent, e)
			continue
		}
		_ = os.Remove(e.metaPath)
		_ = os.Remove(e.dataPath)
		totalSize -= e.size
	}
	// Pass 2: if disk usage still exceeds hard maxCacheBytes (e.g. tiny cap or burst
	// of fresh files), evict the oldest remaining entries so the cap is always honored.
	if totalSize > p.maxCacheBytes {
		for _, e := range recent {
			if totalSize <= targetBytes {
				break
			}
			_ = os.Remove(e.metaPath)
			_ = os.Remove(e.dataPath)
			totalSize -= e.size
		}
	}
}

type negCacheEntry struct {
	key       string
	msg       string
	expiresAt time.Time
}

// negCache is a bounded in-memory LRU cache for deterministic upstream 404/410
// responses. Keeping it strictly in memory with a hard cap prevents random 404
// enumeration attacks from exhausting disk inodes or Go heap.
type negCache struct {
	mu         sync.Mutex
	maxEntries int
	entries    map[string]*list.Element
	lru        *list.List
}

func newNegCache(maxEntries int) *negCache {
	if maxEntries <= 0 {
		return nil
	}
	return &negCache{
		maxEntries: maxEntries,
		entries:    make(map[string]*list.Element, 64),
		lru:        list.New(),
	}
}

func (c *negCache) get(key string) (string, bool) {
	if c == nil {
		return "", false
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[key]
	if !ok {
		return "", false
	}
	entry := elem.Value.(*negCacheEntry)
	if !now.Before(entry.expiresAt) {
		c.lru.Remove(elem)
		delete(c.entries, key)
		return "", false
	}
	c.lru.MoveToFront(elem)
	return entry.msg, true
}

func (c *negCache) set(key, msg string, ttl time.Duration) {
	if c == nil || c.maxEntries <= 0 || ttl <= 0 {
		return
	}
	expiresAt := time.Now().Add(ttl)
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.entries[key]; ok {
		entry := elem.Value.(*negCacheEntry)
		entry.msg = msg
		entry.expiresAt = expiresAt
		c.lru.MoveToFront(elem)
		return
	}
	if len(c.entries) >= c.maxEntries {
		if oldest := c.lru.Back(); oldest != nil {
			c.lru.Remove(oldest)
			delete(c.entries, oldest.Value.(*negCacheEntry).key)
		}
	}
	entry := &negCacheEntry{
		key:       key,
		msg:       msg,
		expiresAt: expiresAt,
	}
	c.entries[key] = c.lru.PushFront(entry)
}

func (c *negCache) delete(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.entries[key]; ok {
		c.lru.Remove(elem)
		delete(c.entries, key)
	}
}
