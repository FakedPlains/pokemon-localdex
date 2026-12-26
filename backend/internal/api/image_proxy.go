package api

import (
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
	imageCachePruneEveryWrites   = 32
	imageProxyReferer52P         = "https://wiki.52poke.com/"
	imageProxyUserAgent          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	imageProxyCacheHeader        = "public, max-age=2592000, immutable"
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
}

type inflightImageFetch struct {
	done chan struct{}
	img  *cachedImage
	err  error
	code int
}

type ipTokenBucket struct {
	tokens     float64
	lastRefill time.Time
}

// ipRateLimiter enforces a bounded per-IP token bucket for /image-proxy.
type ipRateLimiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	buckets map[string]*ipTokenBucket
}

func newIPRateLimiter(ratePerSec int) *ipRateLimiter {
	if ratePerSec <= 0 {
		return nil
	}
	burst := float64(ratePerSec * 2)
	if burst < 2 {
		burst = 2
	}
	return &ipRateLimiter{
		rate:    float64(ratePerSec),
		burst:   burst,
		buckets: make(map[string]*ipTokenBucket, 64),
	}
}

func (l *ipRateLimiter) allow(ip string) bool {
	if l == nil {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[ip]
	if !ok {
		if len(l.buckets) >= maxRateLimiterIPs {
			cutoff := now.Add(-2 * time.Minute)
			for k, v := range l.buckets {
				if v.lastRefill.Before(cutoff) {
					delete(l.buckets, k)
				}
			}
			if len(l.buckets) >= maxRateLimiterIPs {
				for k := range l.buckets {
					delete(l.buckets, k)
					break
				}
			}
		}
		l.buckets[ip] = &ipTokenBucket{tokens: l.burst - 1, lastRefill: now}
		return true
	}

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

type imageProxy struct {
	cacheDir      string
	client        *http.Client
	upstreamSem   chan struct{}
	maxCacheBytes int64
	limiter       *ipRateLimiter
	writeCount    atomic.Int64
	pruning       atomic.Bool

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
			Timeout:   15 * time.Second,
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
		cacheDir:      strings.TrimSpace(cacheDir),
		client:        client,
		upstreamSem:   make(chan struct{}, conc),
		maxCacheBytes: resolveImageCacheMaxBytes(maxCacheBytes),
		limiter:       newIPRateLimiter(resolveImageProxyRateLimit(rateLimit)),
		inflight:      make(map[string]*inflightImageFetch),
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
	if port != "" && port != "80" && port != "443" {
		return nil, errors.New("non-standard port is not allowed")
	}
	host := strings.ToLower(parsed.Hostname())
	if !allowedImageProxyHosts[host] {
		return nil, fmt.Errorf("host %q is not allowed", host)
	}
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
	}, true
}

func (p *imageProxy) readFromDisk(key, etag string) (*cachedImage, bool) {
	meta, ok := p.peekDiskCache(key, etag)
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(meta.dataPath)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	detected, ok := detectSafeImageContentType(data)
	if !ok {
		return nil, false
	}
	return &cachedImage{
		data:        data,
		contentType: detected,
		etag:        etag,
	}, true
}

func (p *imageProxy) writeToDisk(key string, img *cachedImage) {
	if p.cacheDir == "" || img == nil || len(img.data) == 0 {
		return
	}
	dataPath, metaPath := p.cachePaths(key)
	dir := filepath.Dir(dataPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	writeAtomic := func(target string, content []byte) error {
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
	if err := writeAtomic(dataPath, img.data); err != nil {
		return
	}
	if err := writeAtomic(metaPath, []byte(img.contentType)); err != nil {
		return
	}

	if p.maxCacheBytes > 0 {
		n := p.writeCount.Add(1)
		if n%imageCachePruneEveryWrites == 0 && p.pruning.CompareAndSwap(false, true) {
			go func() {
				defer p.pruning.Store(false)
				p.pruneDiskCache()
			}()
		}
	}
}

// pruneDiskCache evicts oldest cached .bin/.ct pairs when total disk usage exceeds
// maxCacheBytes, trimming back down to 80% watermark so small VPS disks cannot fill up.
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
	_ = filepath.WalkDir(p.cacheDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".bin") {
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
	for _, e := range entries {
		if totalSize <= targetBytes {
			break
		}
		_ = os.Remove(e.dataPath)
		_ = os.Remove(e.metaPath)
		totalSize -= e.size
	}
}

func (p *imageProxy) fetch(ctx context.Context, parsed *url.URL) (*cachedImage, int, error) {
	normalized := parsed.String()
	key, etag := imageCacheKey(normalized)

	if img, ok := p.readFromDisk(key, etag); ok {
		return img, http.StatusOK, nil
	}

	p.mu.Lock()
	if existing, ok := p.inflight[key]; ok {
		p.mu.Unlock()
		select {
		case <-existing.done:
			return existing.img, existing.code, existing.err
		case <-ctx.Done():
			return nil, http.StatusGatewayTimeout, ctx.Err()
		}
	}
	flight := &inflightImageFetch{done: make(chan struct{})}
	p.inflight[key] = flight
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		delete(p.inflight, key)
		p.mu.Unlock()
		close(flight.done)
	}()

	// Re-check disk cache after acquiring flight ownership
	if img, ok := p.readFromDisk(key, etag); ok {
		flight.img = img
		flight.code = http.StatusOK
		return img, http.StatusOK, nil
	}

	// Bound concurrent upstream fetches so cold-cache grid loads cannot spike Go heap.
	select {
	case p.upstreamSem <- struct{}{}:
		defer func() { <-p.upstreamSem }()
	case <-ctx.Done():
		flight.code = http.StatusGatewayTimeout
		flight.err = ctx.Err()
		return nil, flight.code, flight.err
	}

	// Use detached context with timeout so one cancelled client doesn't abort
	// a shared fetch for other waiters.
	fetchCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, normalized, nil)
	if err != nil {
		flight.code = http.StatusBadRequest
		flight.err = err
		return nil, flight.code, err
	}
	applyUpstreamImageHeaders(req)

	resp, err := p.client.Do(req)
	if err != nil {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream fetch failed: %w", err)
		return nil, flight.code, flight.err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		flight.code = http.StatusNotFound
		flight.err = errors.New("upstream image not found")
		return nil, flight.code, flight.err
	}
	if resp.StatusCode != http.StatusOK {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream returned status %d", resp.StatusCode)
		return nil, flight.code, flight.err
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageProxyBytes+1))
	if err != nil {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("read upstream image failed: %w", err)
		return nil, flight.code, flight.err
	}
	if len(data) == 0 {
		flight.code = http.StatusBadGateway
		flight.err = errors.New("upstream returned empty body")
		return nil, flight.code, flight.err
	}
	if len(data) > maxImageProxyBytes {
		flight.code = http.StatusBadGateway
		flight.err = errors.New("upstream image exceeds size limit")
		return nil, flight.code, flight.err
	}

	ct, ok := detectSafeImageContentType(data)
	if !ok {
		upstreamCT := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream returned unsupported or non-image content (header=%q)", upstreamCT)
		return nil, flight.code, flight.err
	}

	img := &cachedImage{
		data:        data,
		contentType: ct,
		etag:        etag,
	}
	p.writeToDisk(key, img)
	flight.img = img
	flight.code = http.StatusOK
	return img, http.StatusOK, nil
}

func setImageProxyResponseHeaders(c *gin.Context, etag string) {
	c.Header("Cache-Control", imageProxyCacheHeader)
	c.Header("ETag", etag)
	c.Header("Content-Security-Policy", imageProxyCSPHeader)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "cross-origin")
	c.Writer.Header().Add("Vary", "Origin")
}

// serveDiskFile streams a cached .bin file directly to the HTTP writer after validating
// the leading 512 bytes, avoiding whole-file heap allocations on cache hits.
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

func (s *Server) handleImageProxy(c *gin.Context) {
	if !s.imgProxy.limiter.allow(c.ClientIP()) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many image proxy requests"})
		return
	}

	parsed, err := validateImageProxyURL(c.Query("url"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	key, etag := imageCacheKey(parsed.String())
	if meta, ok := s.imgProxy.peekDiskCache(key, etag); ok {
		if etagMatches(c.GetHeader("If-None-Match"), meta.etag) {
			setImageProxyResponseHeaders(c, meta.etag)
			c.Status(http.StatusNotModified)
			return
		}
		if c.Request.Method == http.MethodHead {
			setImageProxyResponseHeaders(c, meta.etag)
			c.Header("Content-Type", meta.contentType)
			c.Header("Content-Length", strconv.FormatInt(meta.size, 10))
			c.Status(http.StatusOK)
			return
		}
		if serveDiskFile(c, meta) {
			return
		}
	}

	img, statusCode, err := s.imgProxy.fetch(c.Request.Context(), parsed)
	if err != nil {
		c.JSON(statusCode, gin.H{"error": err.Error()})
		return
	}

	setImageProxyResponseHeaders(c, img.etag)

	if etagMatches(c.GetHeader("If-None-Match"), img.etag) {
		c.Status(http.StatusNotModified)
		return
	}

	if c.Request.Method == http.MethodHead {
		c.Header("Content-Type", img.contentType)
		c.Header("Content-Length", strconv.Itoa(len(img.data)))
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, img.contentType, img.data)
}
