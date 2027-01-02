package pokechamdb

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

const (
	SnapshotBaseURL = "https://pokechamdb.com/snapshots"
	DefaultInterval = 4 * time.Second
	DefaultTimeout  = 45 * time.Second
)

// UsageListSnapshot holds ranked Pokemon entries parsed from one pokechamdb ranking snapshot
// together with local fetch and upstream update timestamps.
type UsageListSnapshot struct {
	Entries   []UsagePokemonEntry
	FetchedAt string
	UpdatedAt string
}

// Client fetches and parses ranked usage snapshots from pokechamdb.com via snapshot.Client.
type Client struct {
	*snapshot.Client
}

// NewClient constructs a pokechamdb snapshot client targeting rawDir for disk caching.
func NewClient(rawDir string, refreshRaw bool, interval time.Duration) *Client {
	if interval <= 0 {
		interval = DefaultInterval
	}
	return &Client{
		Client: &snapshot.Client{
			RawDir:          rawDir,
			RefreshRaw:      refreshRaw,
			RequestInterval: interval,
			Timeout:         DefaultTimeout,
			UserAgent:       snapshot.BrowserUserAgent,
			HTTPClient:      &http.Client{Timeout: DefaultTimeout},
			Accept:          "application/json,text/html,*/*",
			MaxRetries:      1,
			AllowedHosts:    []string{".pokechamdb.com"},
		},
	}
}

// FetchUsageList fetches and parses the ranking snapshot for a season and battle format.
func (c *Client) FetchUsageList(ctx context.Context, season, battleFormat string) (*UsageListSnapshot, error) {
	cacheKey := fmt.Sprintf("pokechamdb-ranking-%s-%s", snapshot.Slugify(season), snapshot.Slugify(battleFormat))
	targetURL := fmt.Sprintf("%s/rankings/%s/%s.json",
		SnapshotBaseURL, url.PathEscape(season), url.PathEscape(battleFormat))

	page, err := c.LoadOrFetch(ctx, cacheKey, targetURL)
	if err != nil {
		return nil, err
	}
	parsed, updatedAt := ParseUsageListWithMeta(page.HTML)
	return &UsageListSnapshot{
		Entries:   parsed,
		FetchedAt: page.FetchedAt,
		UpdatedAt: updatedAt,
	}, nil
}

// FetchPokemonDetail fetches and parses the detail snapshot for one Pokemon slug.
func (c *Client) FetchPokemonDetail(ctx context.Context, slug, season, battleFormat string, jaToSlug map[string]string) (*UsagePokemonDetail, error) {
	cacheKey := fmt.Sprintf("pokechamdb-pokemon-%s", snapshot.Slugify(slug))
	targetURL := fmt.Sprintf("%s/pokemon/%s.json", SnapshotBaseURL, url.PathEscape(slug))

	page, err := c.LoadOrFetch(ctx, cacheKey, targetURL)
	if err != nil {
		return nil, err
	}
	parsed := ParseUsageDetail(page.HTML, slug, season, battleFormat, jaToSlug)
	return &parsed, nil
}
