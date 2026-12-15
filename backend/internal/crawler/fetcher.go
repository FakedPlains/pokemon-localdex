package crawler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"github.com/gocolly/colly/v2"
)

// ErrPageNotFound is returned when the remote wiki/server responds with HTTP 404.
var ErrPageNotFound = errors.New("page not found (404)")

// RawPage represents a cached or freshly fetched page/snapshot.
type RawPage struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	FetchedAt string `json:"fetched_at"`
	HTML      string `json:"html"`
}

// UnmarshalJSON supports both Go ("fetched_at") and legacy Python ("fetchedAt") cache files.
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

// PageFetcher fetches 52Poké Wiki pages using Colly with local JSON caching,
// Colly rate-limiting, Simplified Chinese variant, and curl fallback.
type PageFetcher struct {
	RawDir          string
	RefreshRaw      bool
	RequestInterval time.Duration
	Timeout         time.Duration
	UserAgent       string

	mu        sync.Mutex
	collector *colly.Collector
	curBody   string
	curTitle  string
	curStatus int
	curErr    error
}

// NewPageFetcher creates a cache-first Colly-backed 52Poké Wiki fetcher.
func NewPageFetcher(rawDir string, refreshRaw bool) *PageFetcher {
	f := &PageFetcher{
		RawDir:          rawDir,
		RefreshRaw:      refreshRaw,
		RequestInterval: DefaultRequestInterval,
		Timeout:         DefaultTimeout,
		UserAgent:       DefaultUserAgent,
	}
	f.collector = f.newCollector()
	return f
}

func (f *PageFetcher) newCollector() *colly.Collector {
	c := colly.NewCollector(
		colly.UserAgent(f.UserAgent),
		colly.AllowURLRevisit(),
		colly.IgnoreRobotsTxt(),
	)
	c.SetRequestTimeout(f.Timeout)
	_ = c.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Delay:       f.RequestInterval,
		Parallelism: 1,
	})

	c.OnRequest(func(r *colly.Request) {
		r.Headers.Set("User-Agent", f.UserAgent)
		r.Headers.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		r.Headers.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.5")
	})
	c.OnResponse(func(r *colly.Response) {
		f.curStatus = r.StatusCode
		f.curBody = string(r.Body)
	})
	c.OnHTML("title", func(e *colly.HTMLElement) {
		if f.curTitle == "" {
			f.curTitle = ToSimplified(CleanInlineText(e.Text))
		}
	})
	c.OnError(func(r *colly.Response, err error) {
		if r != nil {
			f.curStatus = r.StatusCode
			if len(r.Body) > 0 {
				f.curBody = string(r.Body)
			}
		}
		f.curErr = err
	})
	return c
}

// Collector exposes the underlying Colly collector for inspection or custom hooks.
func (f *PageFetcher) Collector() *colly.Collector {
	return f.collector
}

var reHTMLTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// LoadOrFetch returns a cached page from RawDir/<cacheKey>.json or fetches it via Colly.
func (f *PageFetcher) LoadOrFetch(cacheKey, rawURL string) (*RawPage, error) {
	if err := os.MkdirAll(f.RawDir, 0o755); err != nil {
		return nil, err
	}
	cachePath := filepath.Join(f.RawDir, cacheKey+".json")
	if !f.RefreshRaw {
		if data, err := os.ReadFile(cachePath); err == nil {
			var page RawPage
			if jsonErr := json.Unmarshal(data, &page); jsonErr == nil && page.HTML != "" {
				return &page, nil
			}
		}
	}

	targetURL := WithZhHansVariant(rawURL)

	body, title, status, err := f.collyGet(targetURL)
	if err != nil && status != http.StatusNotFound {
		// Fallback to curl if Colly HTTP transport encounters TLS/proxy issues
		curlBody, curlErr := fetchViaCurl(targetURL, f.UserAgent, f.Timeout)
		if curlErr != nil {
			return nil, fmt.Errorf("fetch %s failed: %w (curl: %v)", targetURL, err, curlErr)
		}
		body = curlBody
		title = extractHTMLTitle(body)
		status = http.StatusOK
	}

	if status == http.StatusNotFound {
		return nil, fmt.Errorf("%w: %s", ErrPageNotFound, targetURL)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("HTTP %d fetching %s", status, targetURL)
	}
	if title == "" {
		title = extractHTMLTitle(body)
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
	return page, nil
}

func (f *PageFetcher) collyGet(targetURL string) (string, string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.collector == nil {
		f.collector = f.newCollector()
	}

	var lastErr error
	var lastStatus int
	for attempt := 0; attempt < 3; attempt++ {
		f.curBody = ""
		f.curTitle = ""
		f.curStatus = 0
		f.curErr = nil

		visitErr := f.collector.Visit(targetURL)
		status := f.curStatus
		body := f.curBody
		title := f.curTitle
		err := f.curErr
		if err == nil {
			err = visitErr
		}

		if status == http.StatusNotFound {
			return body, title, status, fmt.Errorf("%w: %s", ErrPageNotFound, targetURL)
		}
		if err == nil && status >= 200 && status < 300 {
			return body, title, status, nil
		}
		if status == http.StatusTooManyRequests || status >= 500 || err != nil {
			lastErr = err
			lastStatus = status
			if lastErr == nil {
				lastErr = fmt.Errorf("HTTP %d", status)
			}
			time.Sleep(time.Duration(attempt+1) * time.Second)
			continue
		}
		return body, title, status, nil
	}
	return "", "", lastStatus, lastErr
}

func extractHTMLTitle(html string) string {
	m := reHTMLTitle.FindStringSubmatch(html)
	if len(m) < 2 {
		return ""
	}
	return ToSimplified(CleanInlineText(m[1]))
}

func fetchViaCurl(targetURL, userAgent string, timeout time.Duration) (string, error) {
	secs := int(timeout.Seconds())
	if secs <= 0 {
		secs = 30
	}
	cmd := exec.Command(
		"curl", "-fsSL", "--compressed",
		"--max-time", fmt.Sprintf("%d", secs),
		"-A", userAgent,
		"-H", "Accept-Language: zh-CN,zh;q=0.9",
		targetURL,
	)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("curl error: %w (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

// PokechamdbFetcher fetches usage snapshots from pokechamdb.com using curl primary
// (for Cloudflare bot/brotli compatibility) with a Colly collector fallback and local caching.
type PokechamdbFetcher struct {
	RawDir          string
	RefreshRaw      bool
	RequestInterval time.Duration
	Timeout         time.Duration
	UserAgent       string

	mu            sync.Mutex
	collector     *colly.Collector
	curBody       string
	curStatus     int
	curErr        error
	lastFetch     time.Time
	refreshedKeys map[string]bool
}

// NewPokechamdbFetcher creates a fetcher targeting pokechamdb.com snapshots.
func NewPokechamdbFetcher(rawDir string, refreshRaw bool, interval time.Duration) *PokechamdbFetcher {
	if interval <= 0 {
		interval = PokechamdbInterval
	}
	f := &PokechamdbFetcher{
		RawDir:          rawDir,
		RefreshRaw:      refreshRaw,
		RequestInterval: interval,
		Timeout:         PokechamdbTimeout,
		UserAgent:       "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36",
		refreshedKeys:   make(map[string]bool),
	}
	c := colly.NewCollector(
		colly.UserAgent(f.UserAgent),
		colly.AllowURLRevisit(),
		colly.IgnoreRobotsTxt(),
	)
	c.SetRequestTimeout(f.Timeout)
	_ = c.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Delay:       f.RequestInterval,
		Parallelism: 1,
	})
	c.OnRequest(func(r *colly.Request) {
		r.Headers.Set("User-Agent", f.UserAgent)
		r.Headers.Set("Accept", "application/json,text/html,*/*")
	})
	c.OnResponse(func(r *colly.Response) {
		f.curStatus = r.StatusCode
		f.curBody = string(r.Body)
	})
	c.OnError(func(r *colly.Response, err error) {
		if r != nil {
			f.curStatus = r.StatusCode
		}
		f.curErr = err
	})
	f.collector = c
	return f
}

// FetchUsageList fetches the ranking snapshot JSON for a season and battle format.
func (f *PokechamdbFetcher) FetchUsageList(season, battleFormat, eventID string) (*RawPage, error) {
	if battleFormat == "tournament" && eventID != "" {
		cacheKey := fmt.Sprintf("pokechamdb-list-%s-%s-%s", Slugify(season), Slugify(battleFormat), Slugify(eventID))
		targetURL := fmt.Sprintf("%s/zh-Hans?format=%s&season=%s&view=pokemon&event=%s",
			PokechamdbBaseURL, url.QueryEscape(battleFormat), url.QueryEscape(season), url.QueryEscape(eventID))
		return f.loadOrFetch(cacheKey, targetURL)
	}
	cacheKey := fmt.Sprintf("pokechamdb-ranking-%s-%s", Slugify(season), Slugify(battleFormat))
	targetURL := fmt.Sprintf("%s/rankings/%s/%s.json",
		PokechamdbSnapshotBaseURL, url.PathEscape(season), url.PathEscape(battleFormat))
	return f.loadOrFetch(cacheKey, targetURL)
}

// FetchPokemonDetail fetches the detail snapshot JSON for a single Pokemon slug.
func (f *PokechamdbFetcher) FetchPokemonDetail(slug, season, battleFormat, eventID string) (*RawPage, error) {
	if battleFormat == "tournament" && eventID != "" {
		cacheKey := fmt.Sprintf("pokechamdb-detail-%s-%s-%s-%s", Slugify(slug), Slugify(season), Slugify(battleFormat), Slugify(eventID))
		targetURL := fmt.Sprintf("%s/zh-Hans/pokemon/%s?format=%s&season=%s&event=%s",
			PokechamdbBaseURL, url.PathEscape(slug), url.QueryEscape(battleFormat), url.QueryEscape(season), url.QueryEscape(eventID))
		return f.loadOrFetch(cacheKey, targetURL)
	}
	cacheKey := fmt.Sprintf("pokechamdb-pokemon-%s", Slugify(slug))
	targetURL := fmt.Sprintf("%s/pokemon/%s.json", PokechamdbSnapshotBaseURL, url.PathEscape(slug))
	return f.loadOrFetch(cacheKey, targetURL)
}

func (f *PokechamdbFetcher) loadOrFetch(cacheKey, targetURL string) (*RawPage, error) {
	if err := os.MkdirAll(f.RawDir, 0o755); err != nil {
		return nil, err
	}
	cachePath := filepath.Join(f.RawDir, cacheKey+".json")
	f.mu.Lock()
	alreadyRefreshed := f.refreshedKeys[cacheKey]
	f.mu.Unlock()
	if !f.RefreshRaw || alreadyRefreshed {
		if data, err := os.ReadFile(cachePath); err == nil {
			var page RawPage
			if jsonErr := json.Unmarshal(data, &page); jsonErr == nil && page.HTML != "" {
				return &page, nil
			}
		}
	}

	f.mu.Lock()
	if f.RequestInterval > 0 && !f.lastFetch.IsZero() {
		if elapsed := time.Since(f.lastFetch); elapsed < f.RequestInterval {
			time.Sleep(f.RequestInterval - elapsed)
		}
	}
	f.lastFetch = time.Now()
	f.mu.Unlock()

	// Prefer curl for Cloudflare-fronted pokechamdb (supports brotli/TLS fingerprint)
	body, err := fetchViaCurl(targetURL, f.UserAgent, f.Timeout)
	if err != nil {
		// Fallback to Colly collector
		f.mu.Lock()
		f.curBody = ""
		f.curStatus = 0
		f.curErr = nil
		visitErr := f.collector.Visit(targetURL)
		status := f.curStatus
		collyBody := f.curBody
		collyErr := f.curErr
		f.mu.Unlock()

		if collyErr == nil {
			collyErr = visitErr
		}
		if status == http.StatusNotFound {
			return nil, fmt.Errorf("%w: %s", ErrPageNotFound, targetURL)
		}
		if collyErr != nil || status < 200 || status >= 300 {
			return nil, fmt.Errorf("fetch %s failed: curl=%v colly=%v (status=%d)", targetURL, err, collyErr, status)
		}
		body = collyBody
	}

	page := &RawPage{
		URL:       targetURL,
		Title:     cacheKey,
		FetchedAt: utils.NowShanghai().Format(time.RFC3339),
		HTML:      body,
	}
	if encoded, err := json.Marshal(page); err == nil {
		_ = os.WriteFile(cachePath, encoded, 0o644)
	}
	f.mu.Lock()
	if f.refreshedKeys == nil {
		f.refreshedKeys = make(map[string]bool)
	}
	f.refreshedKeys[cacheKey] = true
	f.mu.Unlock()
	return page, nil
}
