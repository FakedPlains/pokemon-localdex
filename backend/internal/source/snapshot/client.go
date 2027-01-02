package snapshot

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"golang.org/x/text/unicode/norm"
)

const (
	// BrowserUserAgent is a normal desktop Chrome identifier shared by snapshot clients.
	BrowserUserAgent       = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	DefaultTimeout         = 30 * time.Second
	DefaultRequestInterval = 1200 * time.Millisecond

	maxDecompressedBodyBytes = 50 << 20 // 50 MiB cap against gzip/brotli bombs
	maxErrorDrainBytes       = 64 << 10 // 64 KiB cap when draining non-2xx error bodies
	maxRedirects             = 5        // cap redirect hops for both HTTP and curl fetches
)

var (
	// ErrPageNotFound is returned when the remote server responds with HTTP 404.
	ErrPageNotFound     = errors.New("page not found (404)")
	errRedirectBlocked  = errors.New("redirect blocked")
	errResponseTooLarge = errors.New("response body too large")
)

var reNonSlug = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// RawPage represents a cached or freshly fetched page/snapshot.
type RawPage struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	FetchedAt string `json:"fetched_at"`
	HTML      string `json:"html"`
}

// UnmarshalJSON supports both Go ("fetched_at") and legacy ("fetchedAt") cache files.
func (r *RawPage) UnmarshalJSON(data []byte) error {
	var aux struct {
		URL         string `json:"url"`
		Title       string `json:"title"`
		FetchedAt   string `json:"fetched_at"`
		FetchedAtPy string `json:"fetchedAt"`
		HTML        string `json:"html"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	r.URL = aux.URL
	r.Title = aux.Title
	r.FetchedAt = aux.FetchedAt
	if r.FetchedAt == "" {
		r.FetchedAt = aux.FetchedAtPy
	}
	r.HTML = aux.HTML
	return nil
}

// Slugify produces a filesystem/URL-safe lowercase slug preserving Unicode letters/digits.
func Slugify(s string) string {
	s = strings.ToLower(norm.NFKC.String(strings.TrimSpace(s)))
	s = reNonSlug.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func validateCacheKey(cacheKey string) error {
	if strings.TrimSpace(cacheKey) == "" {
		return fmt.Errorf("empty cache key")
	}
	if strings.Contains(cacheKey, "..") || strings.ContainsAny(cacheKey, `/\`) || strings.ContainsRune(cacheKey, 0) {
		return fmt.Errorf("unsafe cache key %q", cacheKey)
	}
	return nil
}

func parseValidatedHTTPURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "-") {
		return nil, fmt.Errorf("invalid target URL %q", raw)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse URL %q: %w", raw, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("userinfo is not allowed in URL %q", raw)
	}
	if strings.TrimSpace(parsed.Hostname()) == "" {
		return nil, fmt.Errorf("missing URL host in %q", raw)
	}
	return parsed, nil
}

func validateHTTPURL(raw string) error {
	_, err := parseValidatedHTTPURL(raw)
	return err
}

func hostMatchesAllowlist(host string, allowlist []string) bool {
	if host == "" {
		return false
	}
	for _, entry := range allowlist {
		pattern := strings.ToLower(strings.TrimSpace(entry))
		if pattern == "" {
			continue
		}
		// Leading dot matches both the apex domain and any subdomain (e.g. ".52poke.com").
		if strings.HasPrefix(pattern, ".") {
			suffix := strings.TrimSuffix(pattern, ".")
			apex := strings.TrimPrefix(suffix, ".")
			if apex != "" && (host == apex || strings.HasSuffix(host, suffix)) {
				return true
			}
			continue
		}
		if host == strings.TrimSuffix(pattern, ".") {
			return true
		}
	}
	return false
}

// Client is a context-aware HTTP client with local RawPage JSON caching,
// per-run refresh deduplication, rate limiting, brotli/gzip decoding, optional
// retry backoff, and optional curl fallback.
// Shared by upstream data sources (wiki52poke, pokechamdb).
type Client struct {
	RawDir          string
	RefreshRaw      bool
	RequestInterval time.Duration
	Timeout         time.Duration
	UserAgent       string
	HTTPClient      *http.Client

	Accept         string
	AcceptLanguage string
	MaxRetries     int // <= 1 means single attempt (no retry)
	CurlFallback   bool

	// AllowedHosts restricts outbound HTTP/curl targets and HTTP redirect hops to matching
	// hostnames (and standard ports 80/443). Entries starting with "." match the apex domain
	// and any subdomain (e.g. ".52poke.com"); other entries match exact hostnames.
	// Empty leaves host filtering disabled (for local httptest servers).
	AllowedHosts []string

	// maxBodyBytes overrides maxDecompressedBodyBytes when > 0 (test hook for bounded reads).
	maxBodyBytes int64

	// MinRefreshAge skips re-fetching even when RefreshRaw is true if an existing on-disk
	// snapshot's FetchedAt timestamp is fresher than this duration. This eliminates duplicate
	// HTTP fetches across sequential pipeline steps (e.g. pokemon-sync -> evolution-sync)
	// without sharing mutable client state across independent jobs.
	MinRefreshAge time.Duration

	// TransformURL optionally rewrites rawURL before sending the HTTP request
	// (e.g. appending Simplified Chinese variant=zh-hans while storing rawURL in RawPage.URL).
	TransformURL func(rawURL string) string
	// ExtractTitle optionally extracts RawPage.Title from (cacheKey, body).
	// Defaults to cacheKey when nil.
	ExtractTitle func(cacheKey, body string) string
	// Logf logs non-fatal cache warnings (defaults to log.Printf when nil).
	Logf func(format string, args ...any)

	mu            sync.Mutex
	lastFetch     time.Time
	refreshedKeys map[string]bool
}

// LoadOrFetch returns a cached RawPage from RawDir/<cacheKey>.json or fetches it over HTTP.
// When RefreshRaw is true, each cacheKey is refreshed at most once per Client instance.
func (c *Client) LoadOrFetch(ctx context.Context, cacheKey, rawURL string) (*RawPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateCacheKey(cacheKey); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.RawDir, 0o755); err != nil {
		return nil, err
	}
	cachePath := filepath.Join(c.RawDir, cacheKey+".json")

	c.mu.Lock()
	alreadyRefreshed := c.refreshedKeys[cacheKey]
	c.mu.Unlock()
	if !c.RefreshRaw || alreadyRefreshed || c.MinRefreshAge > 0 {
		if page, ok := readCachedRawPage(cachePath); ok {
			if !c.RefreshRaw || alreadyRefreshed || isSnapshotFresh(page.FetchedAt, c.MinRefreshAge) {
				if c.RefreshRaw && !alreadyRefreshed {
					c.mu.Lock()
					if c.refreshedKeys == nil {
						c.refreshedKeys = make(map[string]bool)
					}
					c.refreshedKeys[cacheKey] = true
					c.mu.Unlock()
				}
				return page, nil
			}
		}
	}

	if err := c.WaitRateLimit(ctx); err != nil {
		return nil, err
	}

	targetURL := rawURL
	if c.TransformURL != nil {
		targetURL = c.TransformURL(rawURL)
	}
	body, err := c.Fetch(ctx, targetURL)
	if err != nil {
		return nil, err
	}

	title := cacheKey
	if c.ExtractTitle != nil {
		title = c.ExtractTitle(cacheKey, body)
	}

	page := &RawPage{
		URL:       rawURL,
		Title:     title,
		FetchedAt: utils.NowShanghai().Format(time.RFC3339),
		HTML:      body,
	}
	// Best-effort disk cache write: keep returning the fetched page so transient disk/permission
	// errors do not abort the sync run, but log the error and avoid marking refreshedKeys on failure.
	persisted := false
	encoded, err := json.Marshal(page)
	if err != nil {
		c.logf("[SNAPSHOT] marshal cache %q (%s) failed: %v", cacheKey, cachePath, err)
	} else if err := writeFileAtomic(cachePath, encoded, 0o644); err != nil {
		c.logf("[SNAPSHOT] write cache %q (%s) failed: %v", cacheKey, cachePath, err)
	} else {
		persisted = true
	}

	if persisted {
		c.mu.Lock()
		if c.refreshedKeys == nil {
			c.refreshedKeys = make(map[string]bool)
		}
		c.refreshedKeys[cacheKey] = true
		c.mu.Unlock()
	}
	return page, nil
}

func (c *Client) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
		return
	}
	log.Printf(format, args...)
}

// Fetch executes a context-aware GET request with configured retries and optional curl fallback.
func (c *Client) Fetch(ctx context.Context, targetURL string) (string, error) {
	if err := c.validateTargetURL(targetURL); err != nil {
		return "", err
	}
	attempts := max(c.MaxRetries, 1)

	var lastErr error
	for attempt := range attempts {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		body, status, err := c.fetchOnce(ctx, targetURL)
		if err == nil {
			return body, nil
		}
		if status == http.StatusNotFound {
			return "", fmt.Errorf("%w: %s", ErrPageNotFound, targetURL)
		}
		// Never retry or fall back to curl when an SSRF redirect guard or body size cap fired.
		if errors.Is(err, errRedirectBlocked) || errors.Is(err, errResponseTooLarge) {
			return "", err
		}
		lastErr = err
		if attempt < attempts-1 {
			backoff := time.Duration(attempt+1) * time.Second
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ctx.Err()
			case <-timer.C:
			}
		}
	}

	if c.CurlFallback && ctx.Err() == nil {
		if curlBody, curlErr := c.fetchViaCurl(ctx, targetURL); curlErr == nil {
			return curlBody, nil
		} else {
			return "", fmt.Errorf("fetch %s failed: %w (curl: %v)", targetURL, lastErr, curlErr)
		}
	}

	return "", lastErr
}

func (c *Client) effectiveMaxBodyBytes() int64 {
	if c.maxBodyBytes > 0 {
		return c.maxBodyBytes
	}
	return maxDecompressedBodyBytes
}

func (c *Client) validateTargetURL(raw string) error {
	parsed, err := parseValidatedHTTPURL(raw)
	if err != nil {
		return err
	}
	if len(c.AllowedHosts) == 0 {
		return nil
	}
	scheme := strings.ToLower(parsed.Scheme)
	port := parsed.Port()
	if port != "" && !((scheme == "http" && port == "80") || (scheme == "https" && port == "443")) {
		return fmt.Errorf("non-standard port %q is not allowed in %q", port, raw)
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if !hostMatchesAllowlist(host, c.AllowedHosts) {
		return fmt.Errorf("host %q is not allowed", host)
	}
	return nil
}

func (c *Client) httpClient() *http.Client {
	var base http.Client
	if c.HTTPClient != nil {
		base = *c.HTTPClient
	} else {
		timeout := c.Timeout
		if timeout <= 0 {
			timeout = DefaultTimeout
		}
		base = http.Client{Timeout: timeout}
	}
	// Shallow-copy client to reuse Transport pool while enforcing redirect hop cap & SSRF allowlist.
	origCheck := base.CheckRedirect
	base.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("%w: stopped after %d redirects", errRedirectBlocked, maxRedirects)
		}
		if err := c.validateTargetURL(req.URL.String()); err != nil {
			return fmt.Errorf("%w: %w", errRedirectBlocked, err)
		}
		if origCheck != nil {
			return origCheck(req, via)
		}
		return nil
	}
	return &base
}

func (c *Client) effectiveUserAgent() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return BrowserUserAgent
}

func (c *Client) fetchOnce(ctx context.Context, targetURL string) (string, int, error) {
	if err := c.validateTargetURL(targetURL); err != nil {
		return "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", 0, fmt.Errorf("build request %s: %w", targetURL, err)
	}
	req.Header.Set("User-Agent", c.effectiveUserAgent())
	if c.Accept != "" {
		req.Header.Set("Accept", c.Accept)
	} else {
		req.Header.Set("Accept", "*/*")
	}
	if c.AcceptLanguage != "" {
		req.Header.Set("Accept-Language", c.AcceptLanguage)
	}
	req.Header.Set("Accept-Encoding", "br, gzip")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("fetch %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorDrainBytes))
		return "", resp.StatusCode, fmt.Errorf("fetch %s failed: status=%d", targetURL, resp.StatusCode)
	}

	body, err := decodeResponseBodyWithLimit(resp.Body, resp.Header.Get("Content-Encoding"), c.effectiveMaxBodyBytes())
	if err != nil {
		return "", resp.StatusCode, fmt.Errorf("decode %s: %w", targetURL, err)
	}
	return string(body), resp.StatusCode, nil
}

// WaitRateLimit reserves the next allowed slot under lock so concurrent callers
// are serialized at RequestInterval spacing instead of waking simultaneously.
func (c *Client) WaitRateLimit(ctx context.Context) error {
	if c.RequestInterval <= 0 {
		return ctx.Err()
	}
	c.mu.Lock()
	now := time.Now()
	slot := now
	if !c.lastFetch.IsZero() {
		nextAllowed := c.lastFetch.Add(c.RequestInterval)
		if nextAllowed.After(now) {
			slot = nextAllowed
		}
	}
	c.lastFetch = slot
	c.mu.Unlock()

	wait := time.Until(slot)
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

// DecodeResponseBody decompresses br, gzip, or plain response streams with a hard size cap.
func DecodeResponseBody(r io.Reader, contentEncoding string) ([]byte, error) {
	return decodeResponseBodyWithLimit(r, contentEncoding, maxDecompressedBodyBytes)
}

func decodeResponseBodyWithLimit(r io.Reader, contentEncoding string, limit int64) ([]byte, error) {
	var reader io.Reader
	switch strings.ToLower(strings.TrimSpace(contentEncoding)) {
	case "", "identity":
		reader = r
	case "br":
		reader = brotli.NewReader(r)
	case "gzip":
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		reader = gz
	default:
		return nil, fmt.Errorf("unsupported content-encoding %q", contentEncoding)
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, formatBodyLimitError(limit)
	}
	return data, nil
}

func formatBodyLimitError(limit int64) error {
	if limit >= 1<<20 && limit%(1<<20) == 0 {
		return fmt.Errorf("%w: response body exceeds %d MiB limit", errResponseTooLarge, limit>>20)
	}
	return fmt.Errorf("%w: response body exceeds %d bytes limit", errResponseTooLarge, limit)
}

func readCachedRawPage(cachePath string) (*RawPage, bool) {
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return nil, false
	}
	var page RawPage
	if err := json.Unmarshal(data, &page); err != nil || page.HTML == "" {
		return nil, false
	}
	return &page, true
}

func isSnapshotFresh(fetchedAt string, maxAge time.Duration) bool {
	if maxAge <= 0 || strings.TrimSpace(fetchedAt) == "" {
		return false
	}
	ts, err := utils.ParseTimestampShanghai(fetchedAt)
	if err != nil {
		return false
	}
	age := utils.NowShanghai().Sub(ts)
	return age >= 0 && age < maxAge
}

// writeFileAtomic writes data to a temp file in the same directory and renames it into place
// so interrupted runs or concurrent readers never observe half-written JSON snapshots.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-snapshot-*")
	if err != nil {
		return os.WriteFile(path, data, perm)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows rename fails if target exists; fall back to direct write after closing temp file.
		return os.WriteFile(path, data, perm)
	}
	cleanup = false
	return nil
}
