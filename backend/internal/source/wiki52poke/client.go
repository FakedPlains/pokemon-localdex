package wiki52poke

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

const (
	defaultRequestInterval = 1500 * time.Millisecond
	defaultMinRefreshAge   = 3 * time.Minute
	maxFetchAttempts       = 3
)

// Client fetches and parses 52Poké Wiki encyclopedia and species pages through a single
// shared snapshot.Client (unified rate limiter, retries, and RawDir cache). It exposes pure
// wiki52poke domain payloads with zero database or service-layer dependencies.
type Client struct {
	*snapshot.Client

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

// newWikiSnapshotClient builds the shared snapshot.Client config used by both Client
// and ChampionsClient when fetching 52Poké Wiki pages.
func newWikiSnapshotClient(rawDir string, refreshRaw bool, interval time.Duration) *snapshot.Client {
	if interval <= 0 {
		interval = defaultRequestInterval
	}
	return &snapshot.Client{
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
		AllowedHosts:    []string{".52poke.com"},
		TransformURL:    WithZhHansVariant,
		ExtractTitle: func(_, body string) string {
			return ExtractHTMLTitle(body)
		},
	}
}

// NewClient constructs a 52Poké Wiki Client writing raw page snapshots to rawDir.
func NewClient(rawDir string, refreshRaw bool, interval time.Duration) *Client {
	return &Client{
		Client:                 newWikiSnapshotClient(rawDir, refreshRaw, interval),
		PokemonListURL:         PokemonListURL,
		AbilityListURL:         AbilityListURL,
		ItemListURL:            ItemListURL,
		MoveListURL:            MoveListURL,
		MegaEvolutionPageURL:   MegaEvolutionPageURL,
		PrimalReversionPageURL: PrimalReversionPageURL,
		SilvallyPageURL:        SilvallyPageURL,
		ArceusPageURL:          ArceusPageURL,
		GenesectPageURL:        GenesectPageURL,
	}
}

func (c *Client) FetchAbilityList(ctx context.Context) ([]AbilitySeed, error) {
	u := orDefault(c.AbilityListURL, AbilityListURL)
	page, err := c.LoadOrFetch(ctx, "ability-list", u)
	if err != nil {
		return nil, err
	}
	return ParseAbilityListPage(page.HTML), nil
}

func (c *Client) FetchAbilityDetail(ctx context.Context, seed AbilitySeed) (*AbilityPayload, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = BuildAbilityPageURL(seed.NameZh)
	}
	seed.DetailURL = detailURL
	cacheKey := "ability-" + snapshot.Slugify(seed.NameZh)
	page, err := c.LoadOrFetch(ctx, cacheKey, detailURL)
	if err != nil {
		return nil, err
	}
	payload := NormalizeAbilityDetailPage(page, seed)
	return &payload, nil
}

func (c *Client) FetchItemList(ctx context.Context) ([]ItemSeed, error) {
	u := orDefault(c.ItemListURL, ItemListURL)
	page, err := c.LoadOrFetch(ctx, "item-list", u)
	if err != nil {
		return nil, err
	}
	return ParseItemListPage(page.HTML), nil
}

func (c *Client) FetchItemDetail(ctx context.Context, seed ItemSeed) (*ItemPayload, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = BuildItemPageURL(seed.NameZh)
	}
	seed.DetailURL = detailURL
	cacheKey := "item-" + snapshot.Slugify(seed.NameZh)
	page, err := c.LoadOrFetch(ctx, cacheKey, detailURL)
	if err != nil {
		return nil, err
	}
	payload := NormalizeItemDetailPage(page, seed)
	return &payload, nil
}

func (c *Client) FetchMoveList(ctx context.Context) ([]MoveSeed, error) {
	u := orDefault(c.MoveListURL, MoveListURL)
	page, err := c.LoadOrFetch(ctx, "move-list", u)
	if err != nil {
		return nil, err
	}
	return ParseMoveListPage(page.HTML), nil
}

func (c *Client) FetchMoveDetail(ctx context.Context, seed MoveSeed) (*MovePayload, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = BuildMovePageURL(seed.NameZh)
	}
	seed.DetailURL = detailURL
	cacheKey := "move-" + snapshot.Slugify(seed.NameZh)
	page, err := c.LoadOrFetch(ctx, cacheKey, detailURL)
	if err != nil {
		return nil, err
	}
	payload := NormalizeMoveDetailPage(page, seed)
	payload.Type = NormalizeTypeName(payload.Type)
	return &payload, nil
}

func (c *Client) ListFieldEffectSeeds() []FieldEffectSeed {
	out := make([]FieldEffectSeed, len(AllFieldEffectSeeds))
	copy(out, AllFieldEffectSeeds)
	return out
}

func (c *Client) FetchFieldEffectDetail(ctx context.Context, seed FieldEffectSeed) (*FieldEffectPayload, error) {
	page, err := c.LoadOrFetch(ctx, "field-effect-"+seed.Key, BuildFieldEffectPageURL(seed))
	if err != nil {
		return nil, err
	}
	payload := NormalizeFieldEffectDetailPage(page, seed)
	return &payload, nil
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
