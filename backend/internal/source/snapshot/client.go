package snapshot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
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
)

// ErrPageNotFound is returned when the remote server responds with HTTP 404.
var ErrPageNotFound = errors.New("page not found (404)")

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

func validateHTTPURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "-") {
		return fmt.Errorf("invalid target URL %q", raw)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse URL %q: %w", raw, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported URL scheme %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return fmt.Errorf("missing URL host in %q", raw)
	}
	return nil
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
	if encoded, err := json.Marshal(page); err == nil {
		_ = writeFileAtomic(cachePath, encoded, 0o644)
	}

	c.mu.Lock()
	if c.refreshedKeys == nil {
		c.refreshedKeys = make(map[string]bool)
	}
	c.refreshedKeys[cacheKey] = true
	c.mu.Unlock()
	return page, nil
}

// Fetch executes a context-aware GET request with configured retries and optional curl fallback.
func (c *Client) Fetch(ctx context.Context, targetURL string) (string, error) {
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

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &http.Client{Timeout: timeout}
}

func (c *Client) effectiveUserAgent() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return BrowserUserAgent
}

func (c *Client) fetchOnce(ctx context.Context, targetURL string) (string, int, error) {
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
		_, _ = io.Copy(io.Discard, resp.Body)
		return "", resp.StatusCode, fmt.Errorf("fetch %s failed: status=%d", targetURL, resp.StatusCode)
	}

	body, err := DecodeResponseBody(resp.Body, resp.Header.Get("Content-Encoding"))
	if err != nil {
		return "", resp.StatusCode, fmt.Errorf("decode %s: %w", targetURL, err)
	}
	return string(body), resp.StatusCode, nil
}

func (c *Client) fetchViaCurl(ctx context.Context, targetURL string) (string, error) {
	if err := validateHTTPURL(targetURL); err != nil {
		return "", err
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	secs := int(timeout.Seconds())
	if secs <= 0 {
		secs = 30
	}
	args := []string{
		"-fsSL", "--compressed",
		"--max-time", fmt.Sprintf("%d", secs),
		"-A", c.effectiveUserAgent(),
	}
	if c.AcceptLanguage != "" {
		args = append(args, "-H", "Accept-Language: "+c.AcceptLanguage)
	}
	args = append(args, "--", targetURL)

	cmd := exec.CommandContext(ctx, "curl", args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("curl error: %w (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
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
	data, err := io.ReadAll(io.LimitReader(reader, maxDecompressedBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDecompressedBodyBytes {
		return nil, fmt.Errorf("response body exceeds %d MiB limit", maxDecompressedBodyBytes>>20)
	}
	return data, nil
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
