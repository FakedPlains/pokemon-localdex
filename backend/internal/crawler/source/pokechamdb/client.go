package pokechamdb

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/fakedplains/pokemon-localdex/internal/crawler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

const defaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"

// Client fetches and parses ranked usage snapshots from pokechamdb.com,
// implementing service.UsageSource with context-aware rate limiting and local caching.
type Client struct {
	RawDir          string
	RefreshRaw      bool
	RequestInterval time.Duration
	Timeout         time.Duration
	UserAgent       string
	HTTPClient      *http.Client

	mu            sync.Mutex
	lastFetch     time.Time
	refreshedKeys map[string]bool
}

var _ service.UsageSource = (*Client)(nil)

// NewClient constructs a pokechamdb UsageSource targeting rawDir for snapshot caching.
func NewClient(rawDir string, refreshRaw bool, interval time.Duration) *Client {
	if interval <= 0 {
		interval = crawler.PokechamdbInterval
	}
	return &Client{
		RawDir:          rawDir,
		RefreshRaw:      refreshRaw,
		RequestInterval: interval,
		Timeout:         crawler.PokechamdbTimeout,
		UserAgent:       defaultUserAgent,
		HTTPClient:      &http.Client{Timeout: crawler.PokechamdbTimeout},
		refreshedKeys:   make(map[string]bool),
	}
}

// FetchUsageList fetches and parses the ranking snapshot for a season and battle format.
func (c *Client) FetchUsageList(ctx context.Context, season, battleFormat, eventID string) (*service.UsageListSnapshot, error) {
	var cacheKey, targetURL string
	if battleFormat == "tournament" && eventID != "" {
		cacheKey = fmt.Sprintf("pokechamdb-list-%s-%s-%s", crawler.Slugify(season), crawler.Slugify(battleFormat), crawler.Slugify(eventID))
		targetURL = fmt.Sprintf("%s/zh-Hans?format=%s&season=%s&view=pokemon&event=%s",
			crawler.PokechamdbBaseURL, url.QueryEscape(battleFormat), url.QueryEscape(season), url.QueryEscape(eventID))
	} else {
		cacheKey = fmt.Sprintf("pokechamdb-ranking-%s-%s", crawler.Slugify(season), crawler.Slugify(battleFormat))
		targetURL = fmt.Sprintf("%s/rankings/%s/%s.json",
			crawler.PokechamdbSnapshotBaseURL, url.PathEscape(season), url.PathEscape(battleFormat))
	}

	page, err := c.loadOrFetch(ctx, cacheKey, targetURL)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseUsageList(page.HTML)
	entries := make([]service.UsagePokemonEntry, 0, len(parsed))
	for _, e := range parsed {
		entries = append(entries, service.UsagePokemonEntry{
			Slug:   e.Slug,
			Rank:   e.Rank,
			NameZh: e.NameZh,
			NameEn: e.NameEn,
			NameJa: e.NameJa,
		})
	}
	return &service.UsageListSnapshot{
		Entries:   entries,
		FetchedAt: page.FetchedAt,
	}, nil
}

// FetchPokemonDetail fetches and parses the detail snapshot for one Pokemon slug.
func (c *Client) FetchPokemonDetail(ctx context.Context, slug, season, battleFormat, eventID string, jaToSlug map[string]string) (*service.UsagePokemonDetail, error) {
	var cacheKey, targetURL string
	if battleFormat == "tournament" && eventID != "" {
		cacheKey = fmt.Sprintf("pokechamdb-detail-%s-%s-%s-%s", crawler.Slugify(slug), crawler.Slugify(season), crawler.Slugify(battleFormat), crawler.Slugify(eventID))
		targetURL = fmt.Sprintf("%s/zh-Hans/pokemon/%s?format=%s&season=%s&event=%s",
			crawler.PokechamdbBaseURL, url.PathEscape(slug), url.QueryEscape(battleFormat), url.QueryEscape(season), url.QueryEscape(eventID))
	} else {
		cacheKey = fmt.Sprintf("pokechamdb-pokemon-%s", crawler.Slugify(slug))
		targetURL = fmt.Sprintf("%s/pokemon/%s.json", crawler.PokechamdbSnapshotBaseURL, url.PathEscape(slug))
	}

	page, err := c.loadOrFetch(ctx, cacheKey, targetURL)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseUsageDetail(page.HTML, slug, season, battleFormat, jaToSlug)
	return convertDetail(parsed), nil
}

func convertDetail(d crawler.UsagePokemonDetail) *service.UsagePokemonDetail {
	convertNamed := func(src []crawler.UsageNamedEntry) []service.UsageNamedEntry {
		out := make([]service.UsageNamedEntry, 0, len(src))
		for _, e := range src {
			out = append(out, service.UsageNamedEntry{
				NameZh:     e.NameZh,
				Rank:       e.Rank,
				Percentage: e.Percentage,
			})
		}
		return out
	}
	partners := make([]service.UsagePartnerEntry, 0, len(d.Partners))
	for _, p := range d.Partners {
		partners = append(partners, service.UsagePartnerEntry{
			Slug:   p.Slug,
			NameZh: p.NameZh,
			Rank:   p.Rank,
		})
	}
	evs := make([]service.UsageEvSpreadEntry, 0, len(d.EvSpreads))
	for _, ev := range d.EvSpreads {
		evs = append(evs, service.UsageEvSpreadEntry{
			Rank:       ev.Rank,
			Percentage: ev.Percentage,
			HP:         ev.HP,
			Atk:        ev.Atk,
			Def:        ev.Def,
			SpAtk:      ev.SpAtk,
			SpDef:      ev.SpDef,
			Speed:      ev.Speed,
		})
	}
	return &service.UsagePokemonDetail{
		Slug:      d.Slug,
		NameZh:    d.NameZh,
		Moves:     convertNamed(d.Moves),
		Items:     convertNamed(d.Items),
		Abilities: convertNamed(d.Abilities),
		Natures:   convertNamed(d.Natures),
		Partners:  partners,
		EvSpreads: evs,
	}
}

func (c *Client) loadOrFetch(ctx context.Context, cacheKey, targetURL string) (*crawler.RawPage, error) {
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
			var page crawler.RawPage
			if jsonErr := json.Unmarshal(data, &page); jsonErr == nil && page.HTML != "" {
				return &page, nil
			}
		}
	}

	if err := c.waitRateLimit(ctx); err != nil {
		return nil, err
	}

	body, err := c.fetch(ctx, targetURL)
	if err != nil {
		return nil, err
	}

	page := &crawler.RawPage{
		URL:       targetURL,
		Title:     cacheKey,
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

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = crawler.PokechamdbTimeout
	}
	return &http.Client{Timeout: timeout}
}

func (c *Client) fetch(ctx context.Context, targetURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", fmt.Errorf("build request %s: %w", targetURL, err)
	}
	ua := c.UserAgent
	if ua == "" {
		ua = defaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "application/json,text/html,*/*")
	req.Header.Set("Accept-Encoding", "br, gzip")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, resp.Body)
		return "", fmt.Errorf("%w: %s", crawler.ErrPageNotFound, targetURL)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return "", fmt.Errorf("fetch %s failed: status=%d", targetURL, resp.StatusCode)
	}

	body, err := decodeResponseBody(resp.Body, resp.Header.Get("Content-Encoding"))
	if err != nil {
		return "", fmt.Errorf("decode %s: %w", targetURL, err)
	}
	return string(body), nil
}

func decodeResponseBody(r io.Reader, contentEncoding string) ([]byte, error) {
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

func (c *Client) waitRateLimit(ctx context.Context) error {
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
