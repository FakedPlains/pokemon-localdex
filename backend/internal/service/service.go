package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"golang.org/x/sync/singleflight"
)

// Service encapsulates all business logic, cross-table assembly, DTO mapping,
// and battle engine orchestration above the single-table store layer.
type Service struct {
	store                 *store.Store
	nameCache             *ttlCache[battleEntityNames]
	formMetaCache         *ttlCache[battleFormMeta]
	moveMetaCache         *ttlCache[metaMoveMeta]
	modifierCache         *ttlCache[*damageModifierInfo]
	usageCache            *ttlCache[*PokemonUsageData]
	usageHistoryCache     *ttlCache[*PokemonUsageRankHistoryData]
	metaOpponentsCache    *ttlCache[[]metaOpponentPreset]
	speedMetaCache        *ttlCache[[]ChampionsSpeedMetaEntry]
	selfQuickDefaultCache *ttlCache[selfQuickDefaultSnapshot]
	seasonsCache          *ttlCache[[]ChampionsSeasonSummary]
	usageListCache        *ttlCache[[]pokemonListRow]
	resolveIndexCache     *ttlCache[any]
	metaOpponentsGroup    singleflight.Group
	speedMetaGroup        singleflight.Group
	seasonsGroup          singleflight.Group
	usageListGroup        singleflight.Group
}

func New(st *store.Store) *Service {
	return &Service{
		store:                 st,
		nameCache:             newTTLCache[battleEntityNames](10*time.Minute, 4096),
		formMetaCache:         newTTLCache[battleFormMeta](10*time.Minute, 2048),
		moveMetaCache:         newTTLCache[metaMoveMeta](10*time.Minute, 1024),
		modifierCache:         newTTLCache[*damageModifierInfo](10*time.Minute, 1024),
		usageCache:            newTTLCache[*PokemonUsageData](5*time.Minute, 256),
		usageHistoryCache:     newTTLCache[*PokemonUsageRankHistoryData](5*time.Minute, 256),
		metaOpponentsCache:    newTTLCache[[]metaOpponentPreset](5*time.Minute, 64),
		speedMetaCache:        newTTLCache[[]ChampionsSpeedMetaEntry](5*time.Minute, 32),
		selfQuickDefaultCache: newTTLCache[selfQuickDefaultSnapshot](5*time.Minute, 256),
		seasonsCache:          newTTLCache[[]ChampionsSeasonSummary](5*time.Minute, 2),
		usageListCache:        newTTLCache[[]pokemonListRow](5*time.Minute, 16),
		resolveIndexCache:     newTTLCache[any](10*time.Minute, 8),
	}
}

func (s *Service) Ping(ctx context.Context) error {
	return s.store.Ping(ctx)
}

func (s *Service) Driver() string {
	return s.store.Driver()
}

func (s *Service) HasData(ctx context.Context) bool {
	return s.store.HasData(ctx)
}

// ── Shared Domain & Pagination DTOs ──

type StatBlock struct {
	HP  int `json:"hp"`
	Atk int `json:"atk"`
	Def int `json:"def"`
	SpA int `json:"spa"`
	SpD int `json:"spd"`
	Spe int `json:"spe"`
}

type SourceMeta struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	FetchedAt string `json:"fetchedAt"`
}

type ImageAsset struct {
	URL string `json:"url"`
	Alt string `json:"alt,omitempty"`
}

type GenerationRecord struct {
	Generation       int             `json:"generation"`
	GameVersionCode  string          `json:"gameVersionCode,omitempty"`
	GameVersionName  string          `json:"gameVersionName,omitempty"`
	Description      string          `json:"description,omitempty"`
	Notes            string          `json:"notes,omitempty"`
	VersionExclusive bool            `json:"versionExclusive,omitempty"`
	Structured       json.RawMessage `json:"structured,omitempty"`
}

type Paginated[T any] struct {
	Items   []T
	HasMore bool
	Total   *int
}

type PaginationParams struct {
	Limit  *int
	Offset int
}

// ── Shared Constants & Helpers ──

func gameVersionDisplayName(code *string) string {
	return utils.GameVersionDisplayName(derefStr(code))
}

// canonicalCatalogNumber returns the public catalog number for entities whose
// primary key is their canonical game index (e.g. moves 1..920, abilities 1..315).
// High synthetic IDs (>= 10000, such as G-Max moves 10001..10033) have no official number.
func canonicalCatalogNumber(id int) *int {
	if id > 0 && id < 10000 {
		n := id
		return &n
	}
	return nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func buildSourceMetaPtr(url, title, fetchedAt *string) *SourceMeta {
	u := derefStr(url)
	t := derefStr(title)
	f := derefStr(fetchedAt)
	if u == "" && t == "" && f == "" {
		return nil
	}
	return &SourceMeta{URL: u, Title: t, FetchedAt: f}
}

func mapGenerationRecords(rows []store.GenerationRecordRow) []GenerationRecord {
	out := make([]GenerationRecord, 0, len(rows))
	for _, gr := range rows {
		var structured json.RawMessage
		if raw := strings.TrimSpace(derefStr(gr.StructuredData)); raw != "" && json.Valid([]byte(raw)) {
			structured = json.RawMessage(raw)
		}
		out = append(out, GenerationRecord{
			Generation:       gr.Generation,
			GameVersionCode:  derefStr(gr.GameVersionCode),
			GameVersionName:  gameVersionDisplayName(gr.GameVersionCode),
			Description:      derefStr(gr.Description),
			Notes:            derefStr(gr.Notes),
			VersionExclusive: gr.VersionExclusive != 0,
			Structured:       structured,
		})
	}
	return out
}

func containsCaseFold(s, substr string) bool {
	if substr == "" {
		return true
	}
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// normalizePagination clamps negative offsets to 0 and non-positive limits to 1
// so service callers can never trigger negative slice bounds panics or limit=0 loops.
func normalizePagination(offset int, limit *int) (int, *int) {
	if offset < 0 {
		offset = 0
	}
	if limit == nil {
		return offset, nil
	}
	v := *limit
	if v <= 0 {
		v = 1
	}
	return offset, &v
}

func paginateSlice[T any](all []T, offset int, limit *int) Paginated[T] {
	offset, limit = normalizePagination(offset, limit)
	if limit == nil {
		if offset >= len(all) {
			return Paginated[T]{Items: make([]T, 0), HasMore: false}
		}
		return Paginated[T]{Items: all[offset:], HasMore: false}
	}
	if offset >= len(all) {
		return Paginated[T]{Items: make([]T, 0), HasMore: false}
	}
	end := offset + *limit
	hasMore := false
	if end < len(all) {
		hasMore = true
	} else {
		end = len(all)
	}
	return Paginated[T]{Items: all[offset:end], HasMore: hasMore}
}
