package wiki52poke

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

const (
	defaultChampionsInterval = 1500 * time.Millisecond
	maxFetchAttempts         = 3
)

// ChampionsClient fetches and parses Champions seasons, regulations, and items pages
// from 52Poké Wiki, implementing service.ChampionsSource via crawler.SnapshotClient.
type ChampionsClient struct {
	*crawler.SnapshotClient

	SeasonsURL     string
	RegulationsURL string
	ItemsURL       string
}

var _ service.ChampionsSource = (*ChampionsClient)(nil)

// NewChampionsClient constructs a 52Poké Wiki ChampionsSource writing snapshots to rawDir.
func NewChampionsClient(rawDir string, refreshRaw bool, interval time.Duration) *ChampionsClient {
	if interval <= 0 {
		interval = defaultChampionsInterval
	}
	return &ChampionsClient{
		SnapshotClient: &crawler.SnapshotClient{
			RawDir:          rawDir,
			RefreshRaw:      refreshRaw,
			RequestInterval: interval,
			Timeout:         crawler.DefaultTimeout,
			UserAgent:       crawler.DefaultUserAgent,
			HTTPClient:      &http.Client{Timeout: crawler.DefaultTimeout},
			Accept:          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
			AcceptLanguage:  "zh-CN,zh;q=0.9,en;q=0.5",
			MaxRetries:      maxFetchAttempts,
			CurlFallback:    true,
			TransformURL:    crawler.WithZhHansVariant,
			ExtractTitle: func(_, body string) string {
				return crawler.ExtractHTMLTitle(body)
			},
		},
		SeasonsURL:     crawler.ChampionsSeasonsURL,
		RegulationsURL: crawler.ChampionsRegulationsURL,
		ItemsURL:       crawler.ChampionsItemsURL,
	}
}

func (c *ChampionsClient) FetchSeasons(ctx context.Context) (*service.ChampionsSeasonsSnapshot, error) {
	u := c.SeasonsURL
	if u == "" {
		u = crawler.ChampionsSeasonsURL
	}
	page, err := c.LoadOrFetch(ctx, "champions-seasons", u)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseChampionsSeasonsPage(page.HTML)
	out := make([]service.ChampionsSeasonInput, 0, len(parsed))
	for _, s := range parsed {
		out = append(out, service.ChampionsSeasonInput{
			SeasonCode:     s.SeasonCode,
			RegulationCode: s.RegulationCode,
			StartAt:        s.StartAt,
			EndAt:          s.EndAt,
		})
	}
	return &service.ChampionsSeasonsSnapshot{
		Seasons: out,
		Meta:    buildPageMeta(page),
	}, nil
}

func (c *ChampionsClient) FetchRegulations(ctx context.Context) (*service.ChampionsRegulationsSnapshot, error) {
	u := c.RegulationsURL
	if u == "" {
		u = crawler.ChampionsRegulationsURL
	}
	page, err := c.LoadOrFetch(ctx, "champions-regulations", u)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseChampionsRegulationsPage(page.HTML)
	out := make([]service.ChampionsRegulationInput, 0, len(parsed))
	for _, reg := range parsed {
		pokes := make([]service.ChampionsPokemonInput, 0, len(reg.Pokemon))
		for _, p := range reg.Pokemon {
			pokes = append(pokes, service.ChampionsPokemonInput{
				DexNumber:        p.DexNumber,
				MSPCode:          p.MSPCode,
				FormCode:         p.FormCode,
				InferredFormType: crawler.ChampionsFormCodeToFormType(p.FormCode, p.NameZh),
				NameZh:           p.NameZh,
				SortOrder:        p.SortOrder,
			})
		}
		out = append(out, service.ChampionsRegulationInput{
			RegulationCode: reg.RegulationCode,
			Name:           reg.Name,
			StartAt:        reg.StartAt,
			EndAt:          reg.EndAt,
			SpecialFeature: reg.SpecialFeature,
			HeldItemRule:   reg.HeldItemRule,
			BattleTime:     reg.BattleTime,
			Pokemon:        pokes,
		})
	}
	return &service.ChampionsRegulationsSnapshot{
		Regulations: out,
		Meta:        buildPageMeta(page),
	}, nil
}

func (c *ChampionsClient) FetchItems(ctx context.Context) (*service.ChampionsItemsSnapshot, error) {
	u := c.ItemsURL
	if u == "" {
		u = crawler.ChampionsItemsURL
	}
	page, err := c.LoadOrFetch(ctx, "champions-items", u)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseChampionsItemsPage(page.HTML)
	out := make([]service.ChampionsItemInput, 0, len(parsed))
	for _, it := range parsed {
		out = append(out, service.ChampionsItemInput{
			NameZh:       it.NameZh,
			IsBattleItem: it.IsBattleItem,
			SortOrder:    it.SortOrder,
		})
	}
	return &service.ChampionsItemsSnapshot{
		Items: out,
		Meta:  buildPageMeta(page),
	}, nil
}

func buildPageMeta(page *crawler.RawPage) service.ChampionsPageMeta {
	if page == nil {
		return service.ChampionsPageMeta{}
	}
	var fetchedAt *time.Time
	if strings.TrimSpace(page.FetchedAt) != "" {
		if parsed, err := utils.ParseTimestampShanghai(page.FetchedAt); err == nil {
			fetchedAt = &parsed
		}
	}
	return service.ChampionsPageMeta{
		URL:       page.URL,
		Title:     page.Title,
		FetchedAt: fetchedAt,
	}
}
