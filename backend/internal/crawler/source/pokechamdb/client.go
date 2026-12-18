package pokechamdb

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
)

// Client fetches and parses ranked usage snapshots from pokechamdb.com,
// implementing service.UsageSource via crawler.SnapshotClient.
type Client struct {
	*crawler.SnapshotClient
}

var _ service.UsageSource = (*Client)(nil)

// NewClient constructs a pokechamdb UsageSource targeting rawDir for snapshot caching.
func NewClient(rawDir string, refreshRaw bool, interval time.Duration) *Client {
	if interval <= 0 {
		interval = crawler.PokechamdbInterval
	}
	return &Client{
		SnapshotClient: &crawler.SnapshotClient{
			RawDir:          rawDir,
			RefreshRaw:      refreshRaw,
			RequestInterval: interval,
			Timeout:         crawler.PokechamdbTimeout,
			UserAgent:       crawler.BrowserUserAgent,
			HTTPClient:      &http.Client{Timeout: crawler.PokechamdbTimeout},
			Accept:          "application/json,text/html,*/*",
			MaxRetries:      1,
		},
	}
}

// FetchUsageList fetches and parses the ranking snapshot for a season and battle format.
func (c *Client) FetchUsageList(ctx context.Context, season, battleFormat string) (*service.UsageListSnapshot, error) {
	cacheKey := fmt.Sprintf("pokechamdb-ranking-%s-%s", crawler.Slugify(season), crawler.Slugify(battleFormat))
	targetURL := fmt.Sprintf("%s/rankings/%s/%s.json",
		crawler.PokechamdbSnapshotBaseURL, url.PathEscape(season), url.PathEscape(battleFormat))

	page, err := c.LoadOrFetch(ctx, cacheKey, targetURL)
	if err != nil {
		return nil, err
	}
	parsed, updatedAt := crawler.ParseUsageListWithMeta(page.HTML)
	entries := make([]service.UsagePokemonEntry, 0, len(parsed))
	for _, e := range parsed {
		entries = append(entries, service.UsagePokemonEntry{
			Slug:   e.Slug,
			Rank:   e.Rank,
			NameJa: e.NameJa,
		})
	}
	return &service.UsageListSnapshot{
		Entries:   entries,
		FetchedAt: page.FetchedAt,
		UpdatedAt: updatedAt,
	}, nil
}

// FetchPokemonDetail fetches and parses the detail snapshot for one Pokemon slug.
func (c *Client) FetchPokemonDetail(ctx context.Context, slug, season, battleFormat string, jaToSlug map[string]string) (*service.UsagePokemonDetail, error) {
	cacheKey := fmt.Sprintf("pokechamdb-pokemon-%s", crawler.Slugify(slug))
	targetURL := fmt.Sprintf("%s/pokemon/%s.json", crawler.PokechamdbSnapshotBaseURL, url.PathEscape(slug))

	page, err := c.LoadOrFetch(ctx, cacheKey, targetURL)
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
				Name:       e.Name,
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
			NameJa: p.NameJa,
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
		Moves:     convertNamed(d.Moves),
		Items:     convertNamed(d.Items),
		Abilities: convertNamed(d.Abilities),
		Natures:   convertNamed(d.Natures),
		Partners:  partners,
		EvSpreads: evs,
	}
}
