package wiki52poke

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
)

// CatalogClient fetches and parses 52Poké Wiki catalog and species pages through a single
// shared SnapshotClient (unified rate limiter, retries, and RawDir cache), implementing the
// narrow domain source interfaces consumed by the independent atomic sync services.
type CatalogClient struct {
	*crawler.SnapshotClient

	PokemonListURL         string
	AbilityListURL         string
	ItemListURL            string
	MoveListURL            string
	MegaEvolutionPageURL   string
	PrimalReversionPageURL string
	SilvallyPageURL        string
	ArceusPageURL          string
	GenesectPageURL        string
}

var (
	_ service.AbilitySource         = (*CatalogClient)(nil)
	_ service.ItemSource            = (*CatalogClient)(nil)
	_ service.MoveSource            = (*CatalogClient)(nil)
	_ service.FieldEffectSyncSource = (*CatalogClient)(nil)
	_ service.PokemonSource     = (*CatalogClient)(nil)
	_ service.FormItemSource    = (*CatalogClient)(nil)
	_ service.EvolutionSource   = (*CatalogClient)(nil)
	_ service.LearnsetSource    = (*CatalogClient)(nil)
)

// NewCatalogClient constructs a 52Poké Wiki CatalogClient writing raw page snapshots to rawDir.
func NewCatalogClient(rawDir string, refreshRaw bool, interval time.Duration) *CatalogClient {
	if interval <= 0 {
		interval = defaultChampionsInterval
	}
	return &CatalogClient{
		SnapshotClient: &crawler.SnapshotClient{
			RawDir:          rawDir,
			RefreshRaw:      refreshRaw,
			RequestInterval: interval,
			Timeout:         crawler.DefaultTimeout,
			UserAgent:       crawler.BrowserUserAgent,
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
		PokemonListURL:         crawler.PokemonListURL,
		AbilityListURL:         crawler.AbilityListURL,
		ItemListURL:            crawler.ItemListURL,
		MoveListURL:            crawler.MoveListURL,
		MegaEvolutionPageURL:   crawler.MegaEvolutionPageURL,
		PrimalReversionPageURL: crawler.PrimalReversionPageURL,
		SilvallyPageURL:        crawler.SilvallyPageURL,
		ArceusPageURL:          crawler.ArceusPageURL,
		GenesectPageURL:        crawler.GenesectPageURL,
	}
}

func (c *CatalogClient) FetchAbilityList(ctx context.Context) ([]service.AbilitySeedInput, error) {
	u := orDefault(c.AbilityListURL, crawler.AbilityListURL)
	page, err := c.LoadOrFetch(ctx, "ability-list", u)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseAbilityListPage(page.HTML)
	out := make([]service.AbilitySeedInput, 0, len(parsed))
	for _, s := range parsed {
		out = append(out, service.AbilitySeedInput{
			Number:               s.Number,
			NameZh:               s.NameZh,
			NameJa:               s.NameJa,
			NameEn:               s.NameEn,
			Description:          s.Description,
			IntroducedGeneration: s.IntroducedGeneration,
			DetailURL:            s.DetailURL,
		})
	}
	return out, nil
}

func (c *CatalogClient) FetchAbilityDetail(ctx context.Context, seed service.AbilitySeedInput) (*service.AbilityDetailInput, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = crawler.BuildAbilityPageURL(seed.NameZh)
	}
	cacheKey := "ability-" + crawler.Slugify(seed.NameZh)
	page, err := c.LoadOrFetch(ctx, cacheKey, detailURL)
	if err != nil {
		return nil, err
	}
	payload := crawler.NormalizeAbilityDetailPage(page, crawler.AbilitySeed{
		Number:               seed.Number,
		NameZh:               seed.NameZh,
		NameJa:               seed.NameJa,
		NameEn:               seed.NameEn,
		Description:          seed.Description,
		IntroducedGeneration: seed.IntroducedGeneration,
		DetailURL:            detailURL,
	})
	return &service.AbilityDetailInput{
		Number:               payload.Number,
		NameZh:               payload.NameZh,
		NameJa:               payload.NameJa,
		NameEn:               payload.NameEn,
		Description:          payload.Description,
		EffectDetail:         payload.EffectDetail,
		IntroducedGeneration: payload.IntroducedGeneration,
		Generations:          mapGenerationRecords(payload.Generations),
		Meta:                 toSyncPageMeta(page),
	}, nil
}

func (c *CatalogClient) FetchItemList(ctx context.Context) ([]service.ItemSeedInput, error) {
	u := orDefault(c.ItemListURL, crawler.ItemListURL)
	page, err := c.LoadOrFetch(ctx, "item-list", u)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseItemListPage(page.HTML)
	out := make([]service.ItemSeedInput, 0, len(parsed))
	for _, s := range parsed {
		out = append(out, service.ItemSeedInput{
			NameZh:        s.NameZh,
			NameJa:        s.NameJa,
			NameEn:        s.NameEn,
			Category:      s.Category,
			EffectSummary: s.EffectSummary,
			ImageURL:      s.ImageURL,
			DetailURL:     s.DetailURL,
		})
	}
	return out, nil
}

func (c *CatalogClient) FetchItemDetail(ctx context.Context, seed service.ItemSeedInput) (*service.ItemDetailInput, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = crawler.BuildItemPageURL(seed.NameZh)
	}
	cacheKey := "item-" + crawler.Slugify(seed.NameZh)
	page, err := c.LoadOrFetch(ctx, cacheKey, detailURL)
	if err != nil {
		return nil, err
	}
	payload := crawler.NormalizeItemDetailPage(page, crawler.ItemSeed{
		NameZh:        seed.NameZh,
		NameJa:        seed.NameJa,
		NameEn:        seed.NameEn,
		Category:      seed.Category,
		EffectSummary: seed.EffectSummary,
		ImageURL:      seed.ImageURL,
		DetailURL:     detailURL,
	})
	return &service.ItemDetailInput{
		NameZh:               payload.NameZh,
		NameJa:               payload.NameJa,
		NameEn:               payload.NameEn,
		Category:             payload.Category,
		EffectSummary:        payload.EffectSummary,
		EffectDetail:         payload.EffectDetail,
		IntroducedGeneration: payload.IntroducedGeneration,
		ImageURL:             payload.ImageURL,
		Generations:          mapGenerationRecords(payload.Generations),
		Meta:                 toSyncPageMeta(page),
	}, nil
}

func (c *CatalogClient) FetchMoveList(ctx context.Context) ([]service.MoveSeedInput, error) {
	u := orDefault(c.MoveListURL, crawler.MoveListURL)
	page, err := c.LoadOrFetch(ctx, "move-list", u)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParseMoveListPage(page.HTML)
	out := make([]service.MoveSeedInput, 0, len(parsed))
	for _, s := range parsed {
		out = append(out, service.MoveSeedInput{
			Number:               s.Number,
			NameZh:               s.NameZh,
			NameJa:               s.NameJa,
			NameEn:               s.NameEn,
			Type:                 s.Type,
			Category:             s.Category,
			Power:                s.Power,
			Accuracy:             s.Accuracy,
			PP:                   s.PP,
			Description:          s.Description,
			IntroducedGeneration: s.IntroducedGeneration,
			DetailURL:            s.DetailURL,
		})
	}
	return out, nil
}

func (c *CatalogClient) FetchMoveDetail(ctx context.Context, seed service.MoveSeedInput) (*service.MoveDetailInput, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = crawler.BuildMovePageURL(seed.NameZh)
	}
	cacheKey := "move-" + crawler.Slugify(seed.NameZh)
	page, err := c.LoadOrFetch(ctx, cacheKey, detailURL)
	if err != nil {
		return nil, err
	}
	payload := crawler.NormalizeMoveDetailPage(page, crawler.MoveSeed{
		Number:               seed.Number,
		NameZh:               seed.NameZh,
		NameJa:               seed.NameJa,
		NameEn:               seed.NameEn,
		Type:                 seed.Type,
		Category:             seed.Category,
		Power:                seed.Power,
		Accuracy:             seed.Accuracy,
		PP:                   seed.PP,
		Description:          seed.Description,
		IntroducedGeneration: seed.IntroducedGeneration,
		DetailURL:            detailURL,
	})
	return &service.MoveDetailInput{
		Number:               payload.Number,
		NameZh:               payload.NameZh,
		NameJa:               payload.NameJa,
		NameEn:               payload.NameEn,
		Type:                 crawler.NormalizeTypeName(payload.Type),
		Category:             payload.Category,
		Power:                payload.Power,
		Accuracy:             payload.Accuracy,
		PP:                   payload.PP,
		Description:          payload.Description,
		EffectDetail:         payload.EffectDetail,
		IntroducedGeneration: payload.IntroducedGeneration,
		Generations:          mapGenerationRecords(payload.Generations),
		Meta:                 toSyncPageMeta(page),
	}, nil
}

func (c *CatalogClient) ListFieldEffectSeeds() []service.FieldEffectSeedInput {
	out := make([]service.FieldEffectSeedInput, 0, len(crawler.AllFieldEffectSeeds))
	for _, s := range crawler.AllFieldEffectSeeds {
		out = append(out, service.FieldEffectSeedInput{
			Kind:                 s.Kind,
			Key:                  s.Key,
			NameZh:               s.NameZh,
			NameEn:               s.NameEn,
			NameJa:               s.NameJa,
			WikiTitle:            s.WikiTitle,
			IntroducedGeneration: s.IntroducedGeneration,
			MaxTurns:             s.MaxTurns,
			MaxLayers:            s.MaxLayers,
		})
	}
	return out
}

func (c *CatalogClient) FetchFieldEffectDetail(ctx context.Context, seed service.FieldEffectSeedInput) (*service.FieldEffectDetailInput, error) {
	cSeed := crawler.FieldEffectSeed{
		Kind:                 seed.Kind,
		Key:                  seed.Key,
		NameZh:               seed.NameZh,
		NameEn:               seed.NameEn,
		NameJa:               seed.NameJa,
		WikiTitle:            seed.WikiTitle,
		IntroducedGeneration: seed.IntroducedGeneration,
		MaxTurns:             seed.MaxTurns,
		MaxLayers:            seed.MaxLayers,
	}
	page, err := c.LoadOrFetch(ctx, "field-effect-"+seed.Key, crawler.BuildFieldEffectPageURL(cSeed))
	if err != nil {
		return nil, err
	}
	payload := crawler.NormalizeFieldEffectDetailPage(page, cSeed)
	return &service.FieldEffectDetailInput{
		Kind:                 payload.Kind,
		Key:                  payload.Key,
		NameZh:               payload.NameZh,
		NameEn:               payload.NameEn,
		NameJa:               payload.NameJa,
		Description:          payload.Description,
		IntroducedGeneration: payload.IntroducedGeneration,
		MaxTurns:             payload.MaxTurns,
		MaxLayers:            payload.MaxLayers,
		Generations:          mapGenerationRecords(payload.Generations),
		Meta:                 toSyncPageMeta(page),
	}, nil
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

func toSyncPageMeta(page *crawler.RawPage) service.SyncPageMeta {
	if page == nil {
		return service.SyncPageMeta{}
	}
	return service.SyncPageMeta{
		URL:       page.URL,
		Title:     page.Title,
		FetchedAt: page.FetchedAt,
	}
}

func mapGenerationRecords(in []crawler.GenerationRecord) []service.GenerationRecordInput {
	if len(in) == 0 {
		return nil
	}
	out := make([]service.GenerationRecordInput, 0, len(in))
	for _, r := range in {
		out = append(out, service.GenerationRecordInput{
			Generation:       r.Generation,
			GameVersionCode:  r.GameVersionCode,
			Description:      r.Description,
			Notes:            r.Notes,
			VersionExclusive: r.VersionExclusive,
		})
	}
	return out
}
