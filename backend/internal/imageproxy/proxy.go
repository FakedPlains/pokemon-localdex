package imageproxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	MaxImageBytes          = 10 << 20 // 10 MiB
	maxURLLen              = 2048
	defaultMaxConcurrency  = 16
	defaultMaxCacheMB      = 256
	maxNegCacheEntries     = 2048
	defaultNegCacheTTL     = 5 * time.Minute
	pruneEveryWrites       = 32
	defaultTouchInterval   = 1 * time.Hour
	touchQueueSize         = 256
	defaultRecentProtect   = 1 * time.Minute
	staleTmpAge            = 5 * time.Minute
	defaultSemWaitTimeout  = 15 * time.Second
	defaultUpstreamTimeout = 15 * time.Second
	referer52Poke          = "https://wiki.52poke.com/"
	upstreamUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	// ErrInvalidURL indicates a rejected or malformed client-supplied image URL (HTTP 400).
	ErrInvalidURL = errors.New("invalid image url")
	// ErrNotFound indicates a deterministic upstream 404/410 or negative-cache hit (HTTP 404).
	ErrNotFound = errors.New("upstream image not found")
	// ErrTimeout indicates caller cancellation or semaphore queue timeout (HTTP 504).
	ErrTimeout = errors.New("image proxy timeout")
	// ErrUpstream indicates an upstream transport error, oversized response, or non-image payload (HTTP 502).
	ErrUpstream = errors.New("upstream image error")
	// ErrCacheStale indicates a cached disk file disappeared or failed verification between Resolve and Open.
	ErrCacheStale = errors.New("cached image unavailable")

	errExceedsLimit = errors.New("upstream image exceeds size limit")
)

type proxyError struct {
	kind  error
	msg   string
	cause error
}

func (e *proxyError) Error() string { return e.msg }

func (e *proxyError) Unwrap() []error {
	if e.cause != nil {
		return []error{e.kind, e.cause}
	}
	return []error{e.kind}
}

func newProxyError(kind error, msg string, cause error) error {
	return &proxyError{kind: kind, msg: msg, cause: cause}
}

var allowedHosts = map[string]bool{
	"s1.52poke.com":    true,
	"s2.52poke.com":    true,
	"media.52poke.com": true,
	"wiki.52poke.com":  true,
}

var allowedContentTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
	"image/avif": true,
}

// Config controls disk caching, upstream concurrency, and HTTP transport for Proxy.
type Config struct {
	CacheDir       string
	Client         *http.Client
	MaxConcurrency int   // 0 uses IMAGE_PROXY_MAX_CONCURRENCY or default (16)
	MaxCacheBytes  int64 // 0 uses IMAGE_CACHE_MAX_MB or default (256 MiB); <0 disables pruning
}

// Result represents a resolved image ready for HTTP 304/HEAD short-circuiting or streaming.
type Result struct {
	ContentType string
	ETag        string
	Size        int64

	dataPath string
	metaPath string
	data     []byte
}

func (r *Result) removeCorruptFiles() {
	// Remove .ct metadata before .bin data so concurrent peekDiskCache calls stop
	// observing the entry before the payload file disappears.
	if r.metaPath != "" {
		_ = os.Remove(r.metaPath)
	}
	if r.dataPath != "" {
		_ = os.Remove(r.dataPath)
	}
}

// Open returns a streaming reader, magic-verified Content-Type, and exact byte size
// for the resolved image. For disk-backed results it validates f.Stat() and sniffs
// only the leading 512 bytes before seeking back to 0, guaranteeing Content-Length
// matches the opened file descriptor without whole-file heap allocations.
func (r *Result) Open() (io.ReadCloser, string, int64, error) {
	if r == nil {
		return nil, "", 0, newProxyError(ErrUpstream, "empty image result", nil)
	}
	if r.dataPath != "" {
		f, err := os.Open(r.dataPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, "", 0, newProxyError(ErrCacheStale, "cached image evicted", err)
			}
			return nil, "", 0, newProxyError(ErrUpstream, "failed to read cached image", err)
		}
		info, statErr := f.Stat()
		if statErr != nil || info.IsDir() || info.Size() <= 0 || info.Size() > MaxImageBytes {
			_ = f.Close()
			r.removeCorruptFiles()
			return nil, "", 0, newProxyError(ErrCacheStale, "cached image size invalid", statErr)
		}
		var header [512]byte
		n, readErr := f.Read(header[:])
		if n == 0 || (readErr != nil && !errors.Is(readErr, io.EOF)) {
			_ = f.Close()
			if n == 0 && (readErr == nil || errors.Is(readErr, io.EOF)) {
				r.removeCorruptFiles()
				return nil, "", 0, newProxyError(ErrCacheStale, "cached image is empty", nil)
			}
			return nil, "", 0, newProxyError(ErrUpstream, "failed to read cached image", readErr)
		}
		detected, ok := detectSafeContentType(header[:n])
		if !ok {
			_ = f.Close()
			r.removeCorruptFiles()
			return nil, "", 0, newProxyError(ErrCacheStale, "cached image failed content verification", nil)
		}
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			_ = f.Close()
			return nil, "", 0, newProxyError(ErrUpstream, "failed to seek cached image", seekErr)
		}
		return f, detected, info.Size(), nil
	}
	return io.NopCloser(bytes.NewReader(r.data)), r.ContentType, int64(len(r.data)), nil
}

// Proxy fetches, validates, deduplicates, and caches whitelisted 52Poke static images.
type Proxy struct {
	cacheDir         string
	client           *http.Client
	upstreamSem      chan struct{}
	maxCacheBytes    int64
	negCache         *negCache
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
	inflight map[string]*inflightFetch
}

func resolveMaxConcurrency(override int) int {
	if override > 0 {
		return override
	}
	if raw := strings.TrimSpace(os.Getenv("IMAGE_PROXY_MAX_CONCURRENCY")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return defaultMaxConcurrency
}

func resolveMaxCacheBytes(override int64) int64 {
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
	return int64(defaultMaxCacheMB) << 20
}

func validateRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 3 {
		return errors.New("too many redirects")
	}
	if _, err := ValidateURL(req.URL.String()); err != nil {
		// Format as plain string so client-level ErrInvalidURL does not leak into
		// upstream transport errors and misclassify blocked redirects as HTTP 400.
		return fmt.Errorf("redirect blocked: %s", err.Error())
	}
	applyUpstreamHeaders(req)
	return nil
}

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// isBlockedIP rejects loopback, private, link-local, multicast, unspecified,
// and RFC 6598 CGNAT addresses (including IPv4-mapped IPv6 forms) to prevent DNS Rebinding SSRF.
func isBlockedIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	return !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		cgnatPrefix.Contains(addr)
}

func safeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid dial address: %w", err)
		}
		if literalIP := net.ParseIP(host); literalIP != nil {
			if isBlockedIP(literalIP) {
				return nil, fmt.Errorf("blocked non-public ip: %s", host)
			}
			return dialer.DialContext(ctx, network, addr)
		}

		ipAddrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ipAddrs) == 0 {
			return nil, fmt.Errorf("no ip resolved for host %s", host)
		}
		for _, ipAddr := range ipAddrs {
			if isBlockedIP(ipAddr.IP) {
				return nil, fmt.Errorf("blocked non-public resolved ip for host %s", host)
			}
		}

		var lastErr error
		for _, ipAddr := range ipAddrs {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func newDefaultHTTPClient(transport http.RoundTripper) *http.Client {
	if transport == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.DialContext = safeDialContext(&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		})
		t.MaxIdleConns = 64
		t.MaxIdleConnsPerHost = 32
		t.IdleConnTimeout = 90 * time.Second
		transport = t
	}
	return &http.Client{
		Timeout:       defaultUpstreamTimeout,
		Transport:     transport,
		CheckRedirect: validateRedirect,
	}
}

func wrapHTTPClient(custom *http.Client) *http.Client {
	if custom == nil {
		return newDefaultHTTPClient(nil)
	}
	// Shallow-copy caller's http.Client to avoid mutating shared caller state while
	// unconditionally enforcing redirect SSRF host/port whitelist & hop cap.
	cloned := *custom
	if cloned.Timeout <= 0 {
		cloned.Timeout = defaultUpstreamTimeout
	}
	origCheck := cloned.CheckRedirect
	cloned.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := validateRedirect(req, via); err != nil {
			return err
		}
		if origCheck != nil {
			return origCheck(req, via)
		}
		return nil
	}
	return &cloned
}

// New constructs a Proxy with bounded upstream concurrency, disk LRU pruning, and
// an in-memory negative cache for upstream 404/410 responses.
func New(cfg Config) *Proxy {
	client := wrapHTTPClient(cfg.Client)
	conc := resolveMaxConcurrency(cfg.MaxConcurrency)
	return &Proxy{
		cacheDir:         strings.TrimSpace(cfg.CacheDir),
		client:           client,
		upstreamSem:      make(chan struct{}, conc),
		maxCacheBytes:    resolveMaxCacheBytes(cfg.MaxCacheBytes),
		negCache:         newNegCache(maxNegCacheEntries),
		negCacheTTL:      defaultNegCacheTTL,
		touchInterval:    defaultTouchInterval,
		recentProtectAge: defaultRecentProtect,
		semWaitTimeout:   defaultSemWaitTimeout,
		upstreamTimeout:  defaultUpstreamTimeout,
		touchCh:          make(chan string, touchQueueSize),
		inflight:         make(map[string]*inflightFetch),
	}
}

// Resolve validates rawURL, checks disk and negative caches, and performs a
// deduplicated upstream fetch on miss.
func (p *Proxy) Resolve(ctx context.Context, rawURL string) (*Result, error) {
	return p.ResolveWithMissGate(ctx, rawURL, nil)
}

// ResolveWithMissGate behaves like Resolve, but invokes beforeFetch only when
// both disk cache and negative cache miss and an upstream fetch is required.
// Callers use this hook to apply stricter per-IP rate limits to cold upstream
// misses without throttling already-cached disk hits (e.g. cold CDN PoP fills).
func (p *Proxy) ResolveWithMissGate(ctx context.Context, rawURL string, beforeFetch func() error) (*Result, error) {
	parsed, err := ValidateURL(rawURL)
	if err != nil {
		return nil, err
	}
	normalized := parsed.String()
	key, etag := cacheKey(normalized)

	if meta, ok := p.peekDiskCache(key, etag); ok {
		p.maybeTouchDiskCache(meta)
		return meta.toResult(), nil
	}
	if msg, ok := p.negCache.get(key); ok {
		return nil, newProxyError(ErrNotFound, msg, nil)
	}
	if beforeFetch != nil {
		if err := beforeFetch(); err != nil {
			return nil, err
		}
	}

	res, err := p.fetch(ctx, key, etag, normalized)
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ValidateURL validates an image URL against SSRF/host/port rules and canonicalizes
// scheme, host case, default port, and query/fragment for single-entry caching.
func ValidateURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, newProxyError(ErrInvalidURL, "missing url parameter", nil)
	}
	if len(raw) > maxURLLen {
		return nil, newProxyError(ErrInvalidURL, "url is too long", nil)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, newProxyError(ErrInvalidURL, "invalid url", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, newProxyError(ErrInvalidURL, "unsupported url scheme", nil)
	}
	if parsed.User != nil {
		return nil, newProxyError(ErrInvalidURL, "userinfo is not allowed in url", nil)
	}
	if port := parsed.Port(); port != "" {
		if (scheme == "http" && port != "80") || (scheme == "https" && port != "443") {
			return nil, newProxyError(ErrInvalidURL, "non-standard port is not allowed", nil)
		}
	}
	host := strings.ToLower(parsed.Hostname())
	if !allowedHosts[host] {
		return nil, newProxyError(ErrInvalidURL, fmt.Sprintf("host %q is not allowed", host), nil)
	}
	// Canonicalize scheme, host case, and default ports so http/https, uppercase
	// hosts, and explicit :80/:443 share one disk cache entry and avoid http->https redirects.
	parsed.Scheme = "https"
	parsed.Host = host
	// Strip query strings and fragments so random ?v=1, ?v=2... variants cannot bypass disk cache.
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	return parsed, nil
}

func applyUpstreamHeaders(req *http.Request) {
	req.Header.Set("User-Agent", upstreamUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/png,image/jpeg,image/gif,*/*;q=0.8")
	host := strings.ToLower(req.URL.Hostname())
	if host == "52poke.com" || strings.HasSuffix(host, ".52poke.com") {
		req.Header.Set("Referer", referer52Poke)
	}
}

func cacheKey(normalizedURL string) (key string, etag string) {
	sum := sha256.Sum256([]byte(normalizedURL))
	key = hex.EncodeToString(sum[:])
	etag = `"` + key[:16] + `"`
	return key, etag
}

func detectSafeContentType(data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	detected := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	if allowedContentTypes[detected] {
		return detected, true
	}
	if isAVIF(data) {
		return "image/avif", true
	}
	return "", false
}

func isAVIF(data []byte) bool {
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
