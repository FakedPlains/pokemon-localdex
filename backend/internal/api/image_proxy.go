package api

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	maxImageProxyBytes           = 10 << 20 // 10 MiB
	maxImageProxyURLLen          = 2048
	defaultImageProxyConcurrency = 6
	defaultImageCacheMaxMB       = 256
	defaultImageProxyRateLimit   = 30 // req/s per client IP (burst = 2x)
	maxRateLimiterIPs            = 4096
	maxNegCacheEntries           = 2048
	imageNegCacheTTL             = 5 * time.Minute
	imageCachePruneEveryWrites   = 32
	imageCacheTouchInterval      = 1 * time.Hour
	imageCacheTouchQueueSize     = 256
	imageCacheRecentProtectAge   = 1 * time.Minute
	imageCacheStaleTmpAge        = 5 * time.Minute
	imageProxySemWaitTimeout     = 15 * time.Second
	imageProxyUpstreamTimeout    = 15 * time.Second
	imageProxyReferer52P         = "https://wiki.52poke.com/"
	imageProxyUserAgent          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	imageProxyCacheHeader        = "public, max-age=2592000, immutable"
	imageProxyNotFoundCacheHdr   = "public, max-age=60, s-maxage=300"
	imageProxyNoStoreCacheHdr    = "no-store"
)

var allowedImageProxyHosts = map[string]bool{
	"s1.52poke.com":    true,
	"s2.52poke.com":    true,
	"media.52poke.com": true,
	"wiki.52poke.com":  true,
}

var allowedImageProxyContentTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
	"image/avif": true,
}

const imageProxyCSPHeader = "default-src 'none'; sandbox"

var errImageExceedsLimit = errors.New("upstream image exceeds size limit")

func detectSafeImageContentType(data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	detected := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	if allowedImageProxyContentTypes[detected] {
		return detected, true
	}
	if isAVIFImage(data) {
		return "image/avif", true
	}
	return "", false
}

func isAVIFImage(data []byte) bool {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return false
	}
	major := string(data[8:12])
	if major == "avif" || major == "avis" {
		return true
	}
	// ISO BMFF ftyp box: size (4) + "ftyp" (4) + major_brand (4) + minor_version (4) + compatible_brands (4*N)
	boxSize := int(data[0])<<24 | int(data[1])<<16 | int(data[2])<<8 | int(data[3])
	if boxSize < 16 || boxSize > len(data) {
		boxSize = len(data)
	}
	if boxSize > 128 {
		boxSize = 128
	}
	for i := 16; i+4 <= boxSize; i += 4 {
		brand := string(data[i : i+4])
		if brand == "avif" || brand == "avis" {
			return true
		}
	}
	return false
}

type cachedImage struct {
	data        []byte
	contentType string
	etag        string
}

type diskImageMeta struct {
	dataPath    string
	contentType string
	etag        string
	size        int64
	modTime     time.Time
}

type inflightImageFetch struct {
	done chan struct{}
	disk *diskImageMeta
	mem  *cachedImage
	err  error
	code int

	// Protected by imageProxy.mu so cancellation while queued on upstreamSem
	// only aborts when every active waiter has disconnected.
	waiters      int
	startedFetch bool
	cancelQueue  context.CancelFunc
}

type ipTokenBucket struct {
	ip         string
	tokens     float64
	lastRefill time.Time
}

// ipRateLimiter enforces a bounded per-IP token bucket for /image-proxy with O(1)
// LRU eviction, avoiding O(N) full-map scans under lock when cardinality spikes.
type ipRateLimiter struct {
	mu         sync.Mutex
	rate       float64
	burst      float64
	maxEntries int
	buckets    map[string]*list.Element
	lru        *list.List // front = most recently seen, back = least recently seen
}

func newIPRateLimiter(ratePerSec int) *ipRateLimiter {
	return newIPRateLimiterWithCap(ratePerSec, maxRateLimiterIPs)
}

func newIPRateLimiterWithCap(ratePerSec, maxEntries int) *ipRateLimiter {
	if ratePerSec <= 0 {
		return nil
	}
	if maxEntries <= 0 {
		maxEntries = maxRateLimiterIPs
	}
	burst := float64(ratePerSec * 2)
	if burst < 2 {
		burst = 2
	}
	return &ipRateLimiter{
		rate:       float64(ratePerSec),
		burst:      burst,
		maxEntries: maxEntries,
		buckets:    make(map[string]*list.Element, 64),
		lru:        list.New(),
	}
}

func (l *ipRateLimiter) allow(ip string) bool {
	if l == nil {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if elem, ok := l.buckets[ip]; ok {
		b := elem.Value.(*ipTokenBucket)
		l.lru.MoveToFront(elem)
		elapsed := now.Sub(b.lastRefill).Seconds()
		if elapsed > 0 {
			b.tokens += elapsed * l.rate
			if b.tokens > l.burst {
				b.tokens = l.burst
			}
			b.lastRefill = now
		}
		if b.tokens < 1 {
			return false
		}
		b.tokens -= 1
		return true
	}

	if len(l.buckets) >= l.maxEntries {
		if oldest := l.lru.Back(); oldest != nil {
			l.lru.Remove(oldest)
			delete(l.buckets, oldest.Value.(*ipTokenBucket).ip)
		}
	}
	b := &ipTokenBucket{ip: ip, tokens: l.burst - 1, lastRefill: now}
	l.buckets[ip] = l.lru.PushFront(b)
	return true
}

type negCacheEntry struct {
	key       string
	code      int
	msg       string
	expiresAt time.Time
}

// negImageCache is a bounded in-memory LRU cache for deterministic upstream
// 404/410 misses. Keeping it strictly in memory with a hard cap prevents random
// 404 enumeration attacks from exhausting disk inodes or Go heap.
type negImageCache struct {
	mu         sync.Mutex
	maxEntries int
	entries    map[string]*list.Element
	lru        *list.List
}

func newNegImageCache(maxEntries int) *negImageCache {
	if maxEntries <= 0 {
		return nil
	}
	return &negImageCache{
		maxEntries: maxEntries,
		entries:    make(map[string]*list.Element, 64),
		lru:        list.New(),
	}
}

func (c *negImageCache) get(key string) (int, string, bool) {
	if c == nil {
		return 0, "", false
	}
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[key]
	if !ok {
		return 0, "", false
	}
	entry := elem.Value.(*negCacheEntry)
	if !now.Before(entry.expiresAt) {
		c.lru.Remove(elem)
		delete(c.entries, key)
		return 0, "", false
	}
	c.lru.MoveToFront(elem)
	return entry.code, entry.msg, true
}

func (c *negImageCache) set(key string, code int, msg string, ttl time.Duration) {
	if c == nil || c.maxEntries <= 0 || ttl <= 0 {
		return
	}
	expiresAt := time.Now().Add(ttl)
	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, ok := c.entries[key]; ok {
		entry := elem.Value.(*negCacheEntry)
		entry.code = code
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
		code:      code,
		msg:       msg,
		expiresAt: expiresAt,
	}
	c.entries[key] = c.lru.PushFront(entry)
}

func (c *negImageCache) delete(key string) {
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

type imageProxy struct {
	cacheDir         string
	client           *http.Client
	upstreamSem      chan struct{}
	maxCacheBytes    int64
	limiter          *ipRateLimiter
	negCache         *negImageCache
	negCacheTTL      time.Duration
	touchInterval    time.Duration
	recentProtectAge time.Duration
	semWaitTimeout   time.Duration
	upstreamTimeout  time.Duration

	writeCount    atomic.Int64
	pruning       atomic.Bool
	touchCh       chan string
	touchDraining atomic.Bool

	mu       sync.Mutex
	inflight map[string]*inflightImageFetch
}

func resolveImageProxyRateLimit(override int) int {
	if override > 0 {
		return override
	}
	if override < 0 {
		return 0
	}
	if raw := strings.TrimSpace(os.Getenv("IMAGE_PROXY_RATE_LIMIT")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			if n <= 0 {
				return 0
			}
			return n
		}
	}
	return defaultImageProxyRateLimit
}

func resolveImageProxyConcurrency(override int) int {
	if override > 0 {
		return override
	}
	if raw := strings.TrimSpace(os.Getenv("IMAGE_PROXY_MAX_CONCURRENCY")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return defaultImageProxyConcurrency
}

func resolveImageCacheMaxBytes(override int64) int64 {
	if override > 0 {
		return override
	}
	if override < 0 {
		return 0
	}
	if raw := strings.TrimSpace(os.Getenv("IMAGE_CACHE_MAX_MB")); raw != "" {
		if mb, err := strconv.ParseInt(raw, 10, 64); err == nil {
			if mb <= 0 {
				return 0
			}
			return mb << 20
		}
	}
	return int64(defaultImageCacheMaxMB) << 20
}

func newImageProxy(cacheDir string, customClient *http.Client, maxConcurrency int, maxCacheBytes int64, rateLimit int) *imageProxy {
	client := customClient
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConns = 64
		transport.MaxIdleConnsPerHost = 32
		transport.IdleConnTimeout = 90 * time.Second
		client = &http.Client{
			Timeout:   imageProxyUpstreamTimeout,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				if _, err := validateImageProxyURL(req.URL.String()); err != nil {
					return fmt.Errorf("redirect blocked: %w", err)
				}
				applyUpstreamImageHeaders(req)
				return nil
			},
		}
	}
	conc := resolveImageProxyConcurrency(maxConcurrency)
	return &imageProxy{
		cacheDir:         strings.TrimSpace(cacheDir),
		client:           client,
		upstreamSem:      make(chan struct{}, conc),
		maxCacheBytes:    resolveImageCacheMaxBytes(maxCacheBytes),
		limiter:          newIPRateLimiter(resolveImageProxyRateLimit(rateLimit)),
		negCache:         newNegImageCache(maxNegCacheEntries),
		negCacheTTL:      imageNegCacheTTL,
		touchInterval:    imageCacheTouchInterval,
		recentProtectAge: imageCacheRecentProtectAge,
		semWaitTimeout:   imageProxySemWaitTimeout,
		upstreamTimeout:  imageProxyUpstreamTimeout,
		touchCh:          make(chan string, imageCacheTouchQueueSize),
		inflight:         make(map[string]*inflightImageFetch),
	}
}

func validateImageProxyURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("missing url parameter")
	}
	if len(raw) > maxImageProxyURLLen {
		return nil, errors.New("url is too long")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("invalid url")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("unsupported url scheme")
	}
	if parsed.User != nil {
		return nil, errors.New("userinfo is not allowed in url")
	}
	port := parsed.Port()
	if port != "" {
		if (scheme == "http" && port != "80") || (scheme == "https" && port != "443") {
			return nil, errors.New("non-standard port is not allowed")
		}
	}
	host := strings.ToLower(parsed.Hostname())
	if !allowedImageProxyHosts[host] {
		return nil, fmt.Errorf("host %q is not allowed", host)
	}
	// Canonicalize scheme, host case, and default ports so http/https, uppercase
	// hosts, and explicit :80/:443 share one disk cache entry and avoid http->https redirects.
	parsed.Scheme = "https"
	parsed.Host = host
	// Strip query strings and fragments from static 52Poke image URLs so attackers
	// cannot bypass disk caching with random ?v=1, ?v=2... variants (cache-busting DoS).
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	return parsed, nil
}

// etagMatches implements RFC 9110 weak comparison for If-None-Match headers,
// supporting "*", comma-separated ETag lists, and weak prefixes (W/"...").
func etagMatches(headerVal, etag string) bool {
	headerVal = strings.TrimSpace(headerVal)
	if headerVal == "" || etag == "" {
		return false
	}
	target := strings.TrimPrefix(etag, "W/")
	for _, part := range strings.Split(headerVal, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" {
			return true
		}
		if strings.TrimPrefix(cand, "W/") == target {
			return true
		}
	}
	return false
}

func applyUpstreamImageHeaders(req *http.Request) {
	req.Header.Set("User-Agent", imageProxyUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/png,image/jpeg,image/gif,*/*;q=0.8")
	host := strings.ToLower(req.URL.Hostname())
	if host == "52poke.com" || strings.HasSuffix(host, ".52poke.com") {
		req.Header.Set("Referer", imageProxyReferer52P)
	}
}

func imageCacheKey(normalizedURL string) (key string, etag string) {
	sum := sha256.Sum256([]byte(normalizedURL))
	key = hex.EncodeToString(sum[:])
	etag = `"` + key[:16] + `"`
	return key, etag
}

func (p *imageProxy) cachePaths(key string) (dataPath, metaPath string) {
	sub := filepath.Join(p.cacheDir, key[:2])
	return filepath.Join(sub, key+".bin"), filepath.Join(sub, key+".ct")
}

// peekDiskCache checks metadata (.ct) and file existence (.bin) without reading
// image bytes into memory, allowing 304/HEAD fast-paths and streaming 200 responses.
func (p *imageProxy) peekDiskCache(key, etag string) (*diskImageMeta, bool) {
	if p.cacheDir == "" {
		return nil, false
	}
	dataPath, metaPath := p.cachePaths(key)
	ctBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, false
	}
	ct := strings.ToLower(strings.TrimSpace(string(ctBytes)))
	if !allowedImageProxyContentTypes[ct] {
		return nil, false
	}
	info, err := os.Stat(dataPath)
	if err != nil || info.IsDir() || info.Size() <= 0 {
		return nil, false
	}
	return &diskImageMeta{
		dataPath:    dataPath,
		contentType: ct,
		etag:        etag,
		size:        info.Size(),
		modTime:     info.ModTime(),
	}, true
}

// maybeTouchDiskCache refreshes .bin mtime asynchronously at most once per
// touchInterval so pruneDiskCache approximates LRU without per-hit write amplification.
func (p *imageProxy) maybeTouchDiskCache(meta *diskImageMeta) {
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

func (p *imageProxy) drainTouchQueue() {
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
func (p *imageProxy) streamToDisk(key, etag, ct string, head []byte, body io.Reader, hasMore bool) (*diskImageMeta, error) {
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
		remainLimit := int64(maxImageProxyBytes) - totalSize + 1
		copied, copyErr := io.Copy(tmp, io.LimitReader(body, remainLimit))
		if copyErr != nil {
			cleanupTmp()
			return nil, fmt.Errorf("read upstream image failed: %w", copyErr)
		}
		totalSize += copied
		if totalSize > maxImageProxyBytes {
			cleanupTmp()
			return nil, errImageExceedsLimit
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
		return nil, fmt.Errorf("cache meta commit failed: %w", err)
	}

	p.maybeSchedulePrune()

	return &diskImageMeta{
		dataPath:    dataPath,
		contentType: ct,
		etag:        etag,
		size:        totalSize,
		modTime:     time.Now(),
	}, nil
}

func (p *imageProxy) maybeSchedulePrune() {
	if p.maxCacheBytes <= 0 {
		return
	}
	n := p.writeCount.Add(1)
	if n%imageCachePruneEveryWrites == 0 && p.pruning.CompareAndSwap(false, true) {
		go func() {
			defer p.pruning.Store(false)
			p.pruneDiskCache()
		}()
	}
}

// pruneDiskCache evicts least-recently-used (.bin mtime refreshed by maybeTouchDiskCache)
// .bin/.ct pairs when total disk usage exceeds maxCacheBytes, trimming back down to 80%
// watermark while cleaning up orphaned .tmp-* files left by interrupted writes.
func (p *imageProxy) pruneDiskCache() {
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
	staleTmpCutoff := now.Add(-imageCacheStaleTmpAge)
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
	var recent []diskEntry
	for _, e := range entries {
		if totalSize <= targetBytes {
			return
		}
		if p.recentProtectAge > 0 && e.modTime.After(recentCutoff) {
			recent = append(recent, e)
			continue
		}
		_ = os.Remove(e.dataPath)
		_ = os.Remove(e.metaPath)
		totalSize -= e.size
	}
	// Pass 2: if disk usage still exceeds hard maxCacheBytes (e.g. tiny cap or burst
	// of fresh files), evict the oldest remaining entries so the cap is always honored.
	if totalSize > p.maxCacheBytes {
		for _, e := range recent {
			if totalSize <= targetBytes {
				break
			}
			_ = os.Remove(e.dataPath)
			_ = os.Remove(e.metaPath)
			totalSize -= e.size
		}
	}
}

func (p *imageProxy) fetch(ctx context.Context, parsed *url.URL) (*diskImageMeta, *cachedImage, int, error) {
	normalized := parsed.String()
	key, etag := imageCacheKey(normalized)

	if meta, ok := p.peekDiskCache(key, etag); ok {
		return meta, nil, http.StatusOK, nil
	}
	if code, msg, ok := p.negCache.get(key); ok {
		return nil, nil, code, errors.New(msg)
	}

	p.mu.Lock()
	if existing, ok := p.inflight[key]; ok {
		existing.waiters++
		p.mu.Unlock()
		return p.waitForFlight(ctx, key, existing)
	}
	queueCtx, cancelQueue := context.WithTimeout(context.Background(), p.semWaitTimeout)
	flight := &inflightImageFetch{
		done:        make(chan struct{}),
		waiters:     1,
		cancelQueue: cancelQueue,
	}
	p.inflight[key] = flight
	p.mu.Unlock()

	// Run the shared flight in its own goroutine detached from any single caller's ctx
	// so the first caller cancelling while queued on upstreamSem never fails other waiters.
	go p.runFlight(flight, queueCtx, key, etag, normalized)

	return p.waitForFlight(ctx, key, flight)
}

func (p *imageProxy) waitForFlight(ctx context.Context, key string, flight *inflightImageFetch) (*diskImageMeta, *cachedImage, int, error) {
	select {
	case <-flight.done:
		return flight.disk, flight.mem, flight.code, flight.err
	case <-ctx.Done():
		var cancelFn context.CancelFunc
		p.mu.Lock()
		flight.waiters--
		if flight.waiters <= 0 && !flight.startedFetch {
			// Every waiter abandoned before upstream fetch started: remove from inflight
			// atomically under lock so no new caller attaches to a doomed queue wait.
			if p.inflight[key] == flight {
				delete(p.inflight, key)
			}
			cancelFn = flight.cancelQueue
		}
		p.mu.Unlock()
		if cancelFn != nil {
			cancelFn()
		}
		return nil, nil, http.StatusGatewayTimeout, ctx.Err()
	}
}

func (p *imageProxy) runFlight(flight *inflightImageFetch, queueCtx context.Context, key, etag, normalized string) {
	defer func() {
		p.mu.Lock()
		if p.inflight[key] == flight {
			delete(p.inflight, key)
		}
		cancelFn := flight.cancelQueue
		p.mu.Unlock()
		if cancelFn != nil {
			cancelFn()
		}
		close(flight.done)
	}()

	// Re-check disk and negative caches after acquiring flight ownership.
	if meta, ok := p.peekDiskCache(key, etag); ok {
		flight.disk = meta
		flight.code = http.StatusOK
		return
	}
	if code, msg, ok := p.negCache.get(key); ok {
		flight.code = code
		flight.err = errors.New(msg)
		return
	}

	// Bound concurrent upstream fetches so cold-cache grid loads cannot spike Go heap.
	select {
	case p.upstreamSem <- struct{}{}:
		defer func() { <-p.upstreamSem }()
	case <-queueCtx.Done():
		flight.code = http.StatusGatewayTimeout
		flight.err = queueCtx.Err()
		return
	}

	p.mu.Lock()
	flight.startedFetch = true
	p.mu.Unlock()

	// Once semaphore is acquired, run with a detached timeout so completed fetches
	// populate disk cache even if one caller disconnects mid-download.
	fetchCtx, cancel := context.WithTimeout(context.Background(), p.upstreamTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, normalized, nil)
	if err != nil {
		flight.code = http.StatusBadRequest
		flight.err = err
		return
	}
	applyUpstreamImageHeaders(req)

	resp, err := p.client.Do(req)
	if err != nil {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream fetch failed: %w", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		errMsg := "upstream image not found"
		p.negCache.set(key, http.StatusNotFound, errMsg, p.negCacheTTL)
		flight.code = http.StatusNotFound
		flight.err = errors.New(errMsg)
		return
	}
	if resp.StatusCode != http.StatusOK {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream returned status %d", resp.StatusCode)
		return
	}

	// Fast-reject oversized responses before reading any body bytes.
	if resp.ContentLength > maxImageProxyBytes {
		flight.code = http.StatusBadGateway
		flight.err = errImageExceedsLimit
		return
	}

	// Sniff leading 512 bytes first so HTML/SVG/non-image responses are rejected immediately
	// without downloading up to 10 MiB into memory or disk.
	var headerBuf [512]byte
	headN, headErr := io.ReadFull(resp.Body, headerBuf[:])
	if headErr != nil && !errors.Is(headErr, io.EOF) && !errors.Is(headErr, io.ErrUnexpectedEOF) {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("read upstream image failed: %w", headErr)
		return
	}
	if headN == 0 {
		flight.code = http.StatusBadGateway
		flight.err = errors.New("upstream returned empty body")
		return
	}

	ct, ok := detectSafeImageContentType(headerBuf[:headN])
	if !ok {
		upstreamCT := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream returned unsupported or non-image content (header=%q)", upstreamCT)
		return
	}

	hasMore := headErr == nil
	if p.cacheDir != "" {
		meta, streamErr := p.streamToDisk(key, etag, ct, headerBuf[:headN], resp.Body, hasMore)
		if streamErr != nil {
			flight.code = http.StatusBadGateway
			flight.err = streamErr
			return
		}
		p.negCache.delete(key)
		flight.disk = meta
		flight.code = http.StatusOK
		return
	}

	// In-memory fallback only when disk caching is explicitly disabled (cacheDir == "").
	data := make([]byte, headN)
	copy(data, headerBuf[:headN])
	if hasMore {
		remainLimit := int64(maxImageProxyBytes) - int64(headN) + 1
		rest, readErr := io.ReadAll(io.LimitReader(resp.Body, remainLimit))
		if readErr != nil {
			flight.code = http.StatusBadGateway
			flight.err = fmt.Errorf("read upstream image failed: %w", readErr)
			return
		}
		data = append(data, rest...)
		if len(data) > maxImageProxyBytes {
			flight.code = http.StatusBadGateway
			flight.err = errImageExceedsLimit
			return
		}
	}

	p.negCache.delete(key)
	flight.mem = &cachedImage{
		data:        data,
		contentType: ct,
		etag:        etag,
	}
	flight.code = http.StatusOK
}

func setImageProxyResponseHeaders(c *gin.Context, etag string) {
	c.Header("Cache-Control", imageProxyCacheHeader)
	c.Header("ETag", etag)
	c.Header("Content-Security-Policy", imageProxyCSPHeader)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "cross-origin")
	c.Writer.Header().Add("Vary", "Origin")
}

func respondImageProxyError(c *gin.Context, statusCode int, msg string) {
	if statusCode == http.StatusNotFound {
		c.Header("Cache-Control", imageProxyNotFoundCacheHdr)
	} else {
		c.Header("Cache-Control", imageProxyNoStoreCacheHdr)
	}
	if c.Request.Method == http.MethodHead {
		c.Status(statusCode)
		return
	}
	c.JSON(statusCode, gin.H{"error": msg})
}

// serveDiskFile streams a cached .bin file directly to the HTTP writer after validating
// the leading 512 bytes, avoiding whole-file heap allocations on cache hits and misses.
func serveDiskFile(c *gin.Context, meta *diskImageMeta) bool {
	f, err := os.Open(meta.dataPath)
	if err != nil {
		return false
	}
	defer f.Close()

	var header [512]byte
	n, readErr := f.Read(header[:])
	if n == 0 || (readErr != nil && !errors.Is(readErr, io.EOF)) {
		return false
	}
	detected, ok := detectSafeImageContentType(header[:n])
	if !ok {
		return false
	}
	if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
		return false
	}

	setImageProxyResponseHeaders(c, meta.etag)
	c.Header("Content-Type", detected)
	c.Header("Content-Length", strconv.FormatInt(meta.size, 10))
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, f)
	return true
}

func (p *imageProxy) serveDiskResponse(c *gin.Context, meta *diskImageMeta) bool {
	p.maybeTouchDiskCache(meta)
	if etagMatches(c.GetHeader("If-None-Match"), meta.etag) {
		setImageProxyResponseHeaders(c, meta.etag)
		c.Status(http.StatusNotModified)
		return true
	}
	if c.Request.Method == http.MethodHead {
		setImageProxyResponseHeaders(c, meta.etag)
		c.Header("Content-Type", meta.contentType)
		c.Header("Content-Length", strconv.FormatInt(meta.size, 10))
		c.Status(http.StatusOK)
		return true
	}
	return serveDiskFile(c, meta)
}

func (s *Server) handleImageProxy(c *gin.Context) {
	if !s.imgProxy.limiter.allow(c.ClientIP()) {
		respondImageProxyError(c, http.StatusTooManyRequests, "too many image proxy requests")
		return
	}

	parsed, err := validateImageProxyURL(c.Query("url"))
	if err != nil {
		respondImageProxyError(c, http.StatusBadRequest, err.Error())
		return
	}

	key, etag := imageCacheKey(parsed.String())
	if meta, ok := s.imgProxy.peekDiskCache(key, etag); ok {
		if s.imgProxy.serveDiskResponse(c, meta) {
			return
		}
	}
	if code, msg, ok := s.imgProxy.negCache.get(key); ok {
		respondImageProxyError(c, code, msg)
		return
	}

	diskMeta, memImg, statusCode, err := s.imgProxy.fetch(c.Request.Context(), parsed)
	if err != nil {
		respondImageProxyError(c, statusCode, err.Error())
		return
	}

	if diskMeta != nil {
		if s.imgProxy.serveDiskResponse(c, diskMeta) {
			return
		}
		respondImageProxyError(c, http.StatusBadGateway, "failed to read cached image")
		return
	}

	setImageProxyResponseHeaders(c, memImg.etag)
	if etagMatches(c.GetHeader("If-None-Match"), memImg.etag) {
		c.Status(http.StatusNotModified)
		return
	}
	if c.Request.Method == http.MethodHead {
		c.Header("Content-Type", memImg.contentType)
		c.Header("Content-Length", strconv.Itoa(len(memImg.data)))
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, memImg.contentType, memImg.data)
}
