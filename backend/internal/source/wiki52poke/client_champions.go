package wiki52poke

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// ChampionsPageMeta describes the fetched 52Poké Champions wiki page snapshot.
type ChampionsPageMeta struct {
	URL       string
	Title     string
	FetchedAt *time.Time
}

// ChampionsSeasonsSnapshot holds parsed Champions ranked seasons and source page metadata.
type ChampionsSeasonsSnapshot struct {
	Seasons []ChampionsSeason
	Meta    ChampionsPageMeta
}

// ChampionsRegulationsSnapshot holds parsed Champions regulations and source page metadata.
type ChampionsRegulationsSnapshot struct {
	Regulations []ChampionsRegulation
	Meta        ChampionsPageMeta
}

// ChampionsItemsSnapshot holds parsed Champions items and source page metadata.
type ChampionsItemsSnapshot struct {
	Items []ChampionsItemEntry
	Meta  ChampionsPageMeta
}

// ChampionsClient fetches and parses Champions seasons, regulations, and items pages
// from 52Poké Wiki via snapshot.Client.
type ChampionsClient struct {
	*snapshot.Client

	SeasonsURL     string
	RegulationsURL string
	ItemsURL       string
}

// NewChampionsClient constructs a 52Poké Wiki ChampionsClient writing snapshots to rawDir.
func NewChampionsClient(rawDir string, refreshRaw bool, interval time.Duration) *ChampionsClient {
	if interval <= 0 {
		interval = defaultRequestInterval
	}
	return &ChampionsClient{
		Client: &snapshot.Client{
			RawDir:          rawDir,
			RefreshRaw:      refreshRaw,
			MinRefreshAge:   defaultMinRefreshAge,
			RequestInterval: interval,
			Timeout:         snapshot.DefaultTimeout,
			UserAgent:       snapshot.BrowserUserAgent,
			HTTPClient:      &http.Client{Timeout: snapshot.DefaultTimeout},
			Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
			AcceptLanguage:  "zh-CN,zh;q=0.9,en;q=0.5",
			MaxRetries:      maxFetchAttempts,
			CurlFallback:    true,
			TransformURL:    WithZhHansVariant,
			ExtractTitle: func(_, body string) string {
				return ExtractHTMLTitle(body)
			},
		},
		SeasonsURL:     ChampionsSeasonsURL,
		RegulationsURL: ChampionsRegulationsURL,
		ItemsURL:       ChampionsItemsURL,
	}
}

func (c *ChampionsClient) FetchSeasons(ctx context.Context) (*ChampionsSeasonsSnapshot, error) {
	u := orDefault(c.SeasonsURL, ChampionsSeasonsURL)
	page, err := c.LoadOrFetch(ctx, "champions-seasons", u)
	if err != nil {
		return nil, err
	}
	return &ChampionsSeasonsSnapshot{
		Seasons: ParseChampionsSeasonsPage(page.HTML),
		Meta:    buildChampionsPageMeta(page),
	}, nil
}

func (c *ChampionsClient) FetchRegulations(ctx context.Context) (*ChampionsRegulationsSnapshot, error) {
	u := orDefault(c.RegulationsURL, ChampionsRegulationsURL)
	page, err := c.LoadOrFetch(ctx, "champions-regulations", u)
	if err != nil {
		return nil, err
	}
	regs := ParseChampionsRegulationsPage(page.HTML)
	for i := range regs {
		for j := range regs[i].Pokemon {
			p := &regs[i].Pokemon[j]
			p.InferredFormType = ChampionsFormCodeToFormType(p.FormCode, p.NameZh)
		}
	}
	return &ChampionsRegulationsSnapshot{
		Regulations: regs,
		Meta:        buildChampionsPageMeta(page),
	}, nil
}

func (c *ChampionsClient) FetchItems(ctx context.Context) (*ChampionsItemsSnapshot, error) {
	u := orDefault(c.ItemsURL, ChampionsItemsURL)
	page, err := c.LoadOrFetch(ctx, "champions-items", u)
	if err != nil {
		return nil, err
	}
	return &ChampionsItemsSnapshot{
		Items: ParseChampionsItemsPage(page.HTML),
		Meta:  buildChampionsPageMeta(page),
	}, nil
}

func buildChampionsPageMeta(page *snapshot.RawPage) ChampionsPageMeta {
	if page == nil {
		return ChampionsPageMeta{}
	}
	var fetchedAt *time.Time
	if strings.TrimSpace(page.FetchedAt) != "" {
		if parsed, err := utils.ParseTimestampShanghai(page.FetchedAt); err == nil {
			fetchedAt = &parsed
		}
	}
	return ChampionsPageMeta{
		URL:       page.URL,
		Title:     page.Title,
		FetchedAt: fetchedAt,
	}
}
