package service

import (
	"context"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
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
	selfQuickDefaultCache *ttlCache[selfQuickDefaultSnapshot]
	resolveIndexCache     *ttlCache[any]
	metaOpponentsGroup    singleflight.Group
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
		selfQuickDefaultCache: newTTLCache[selfQuickDefaultSnapshot](5*time.Minute, 256),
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
	Generation       int    `json:"generation"`
	GameVersionCode  string `json:"gameVersionCode,omitempty"`
	GameVersionName  string `json:"gameVersionName,omitempty"`
	Description      string `json:"description,omitempty"`
	Notes            string `json:"notes,omitempty"`
	VersionExclusive bool   `json:"versionExclusive,omitempty"`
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

var gameVersionNames = map[string]string{
	"rbg": "红·绿·蓝", "y": "皮卡丘", "gs": "金·银", "c": "水晶",
	"rs": "红宝石·蓝宝石", "e": "绿宝石", "frlg": "火红·叶绿",
	"dp": "钻石·珍珠", "pt": "白金", "hgss": "心金·魂银",
	"bw": "黑·白", "b2w2": "黑2·白2",
	"xy": "X·Y", "oras": "欧米伽红宝石·阿尔法蓝宝石",
	"sm": "太阳·月亮", "usum": "究极之日·究极之月", "lgpe": "Let's Go! 皮卡丘·伊布",
	"swsh": "剑·盾", "bdsp": "晶灿钻石·明亮珍珠", "la": "传说 阿尔宙斯",
	"sv": "朱·紫", "za": "传说 Z-A",
}

func gameVersionDisplayName(code *string) string {
	if code == nil || *code == "" {
		return ""
	}
	if name, ok := gameVersionNames[*code]; ok {
		return name
	}
	return *code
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
		out = append(out, GenerationRecord{
			Generation:       gr.Generation,
			GameVersionCode:  derefStr(gr.GameVersionCode),
			GameVersionName:  gameVersionDisplayName(gr.GameVersionCode),
			Description:      derefStr(gr.Description),
			Notes:            derefStr(gr.Notes),
			VersionExclusive: gr.VersionExclusive != 0,
		})
	}
	return out
}

func sameIntPtr(a, b *int) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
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
