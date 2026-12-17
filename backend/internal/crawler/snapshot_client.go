package crawler

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// SnapshotClient is a context-aware HTTP client with local RawPage JSON caching,
// per-run refresh deduplication, rate limiting, brotli/gzip decoding, optional
// retry backoff, and optional curl fallback.
// Shared by external crawler sources (e.g. wiki52poke, pokechamdb).
type SnapshotClient struct {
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
// When RefreshRaw is true, each cacheKey is refreshed at most once per SnapshotClient instance.
func (c *SnapshotClient) LoadOrFetch(ctx context.Context, cacheKey, rawURL string) (*RawPage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.RawDir, 0o755); err != nil {
		return nil, err
	}
	cachePath := filepath.Join(c.RawDir, cacheKey+".json")

	c.mu.Lock()
	alreadyRefreshed := c.refreshedKeys[cacheKey]
	c.mu.Unlock()
	if !c.RefreshRaw || alreadyRefreshed {
		if data, err := os.ReadFile(cachePath); err == nil {
			var page RawPage
			if jsonErr := json.Unmarshal(data, &page); jsonErr == nil && page.HTML != "" {
				return &page, nil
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
		_ = os.WriteFile(cachePath, encoded, 0o644)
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
func (c *SnapshotClient) Fetch(ctx context.Context, targetURL string) (string, error) {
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

func (c *SnapshotClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &http.Client{Timeout: timeout}
}

func (c *SnapshotClient) effectiveUserAgent() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return DefaultUserAgent
}

func (c *SnapshotClient) fetchOnce(ctx context.Context, targetURL string) (string, int, error) {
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

func (c *SnapshotClient) fetchViaCurl(ctx context.Context, targetURL string) (string, error) {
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
	args = append(args, targetURL)

	cmd := exec.CommandContext(ctx, "curl", args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("curl error: %w (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

// WaitRateLimit blocks until RequestInterval has elapsed since the previous fetch,
// aborting immediately if ctx is cancelled.
func (c *SnapshotClient) WaitRateLimit(ctx context.Context) error {
	c.mu.Lock()
	var wait time.Duration
	if c.RequestInterval > 0 && !c.lastFetch.IsZero() {
		if elapsed := time.Since(c.lastFetch); elapsed < c.RequestInterval {
			wait = c.RequestInterval - elapsed
		}
	}
	c.mu.Unlock()

	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}

	c.mu.Lock()
	c.lastFetch = time.Now()
	c.mu.Unlock()
	return nil
}

// DecodeResponseBody decompresses br, gzip, or plain response streams.
func DecodeResponseBody(r io.Reader, contentEncoding string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(contentEncoding)) {
	case "", "identity":
		return io.ReadAll(r)
	case "br":
		return io.ReadAll(brotli.NewReader(r))
	case "gzip":
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		return io.ReadAll(gz)
	default:
		return nil, fmt.Errorf("unsupported content-encoding %q", contentEncoding)
	}
}

// ExtractHTMLTitle extracts and simplifies the <title> text from raw HTML.
func ExtractHTMLTitle(html string) string {
	m := reHTMLTitle.FindStringSubmatch(html)
	if len(m) < 2 {
		return ""
	}
	return ToSimplified(CleanInlineText(m[1]))
}
