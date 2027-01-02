package service

import (
	"context"
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

func strPtr(s string) *string { return &s }
func intPtr(v int) *int       { return &v }

func shanghaiTimePtr(year int, month time.Month, day, hour, min, sec int) *time.Time {
	t := time.Date(year, month, day, hour, min, sec, 0, utils.ShanghaiLocation)
	return &t
}

func TestFormatChampionsPeriodText(t *testing.T) {
	got := FormatChampionsPeriodText(
		shanghaiTimePtr(2026, 12, 2, 10, 0, 0),
		shanghaiTimePtr(2027, 1, 6, 9, 59, 59),
	)
	if want := "2026年12月2日～2027年1月6日9:59"; got != want {
		t.Fatalf("FormatChampionsPeriodText = %q, want %q", got, want)
	}

	openEnded := FormatChampionsPeriodText(shanghaiTimePtr(2027, 1, 6, 10, 0, 0), nil)
	if want := "2027年1月6日～"; openEnded != want {
		t.Fatalf("openEnded = %q, want %q", openEnded, want)
	}

	if empty := FormatChampionsPeriodText(nil, nil); empty != "" {
		t.Fatalf("empty = %q, want empty", empty)
	}
}

func TestResolveNatureIDCanonical(t *testing.T) {
	checks := []struct {
		name string
		want int
	}{
		{"勤奋", 1}, {"Hardy", 1}, {"がんばりや", 1},
		{"怕寂寞", 2}, {"Lonely", 2},
		{"固执", 3}, {"Adamant", 3}, {"いじっぱり", 3},
		{"顽皮", 4}, {"Naughty", 4},
		{"勇敢", 5}, {"Brave", 5},
		{"淘气", 8}, {"Impish", 8},
		{"悠闲", 10}, {"Relaxed", 10},
		{"爽朗", 14}, {"Jolly", 14}, {"ようき", 14},
		{"内敛", 16}, {"Modest", 16},
		{"害羞", 18}, {"Bashful", 18},
		{"冷静", 20}, {"Quiet", 20},
		{"慎重", 23}, {"Careful", 23},
		{"浮躁", 24}, {"Quirky", 24},
		{"自大", 25}, {"Sassy", 25},
	}
	for _, tc := range checks {
		got := ResolveNatureID(tc.name)
		if got == nil || *got != tc.want {
			t.Errorf("ResolveNatureID(%q) = %v, want %d", tc.name, got, tc.want)
		}
		if def, ok := utils.NatureDefs[tc.want]; !ok || def.NameZh == "" {
			t.Errorf("utils.NatureDefs missing id %d", tc.want)
		}
	}
	if got := ResolveNatureID("不存在的性格"); got != nil {
		t.Errorf("expected nil for unknown nature, got %d", *got)
	}
}

func TestBuildUsageRankHistory(t *testing.T) {
	d1 := time.Date(2026, 12, 13, 0, 0, 0, 0, utils.ShanghaiLocation)
	d2 := time.Date(2026, 12, 14, 0, 0, 0, 0, utils.ShanghaiLocation)
	descRows := []store.ChampionsUsageRankDailyModel{
		{UsagePokemonID: 1, SnapshotDate: d2, Rank: 6},
		{UsagePokemonID: 1, SnapshotDate: d1, Rank: 9},
	}
	hist, prev, delta := buildUsageRankHistory(descRows, 7, "M-7", "M")
	if len(hist) != 2 || hist[0].Date != "2026-12-13" || hist[1].Date != "2026-12-14" || hist[0].SeasonCode != "M-7" || hist[0].RegulationCode != "M" {
		t.Fatalf("unexpected history ordering: %+v", hist)
	}
	if prev == nil || *prev != 9 || delta == nil || *delta != 3 {
		t.Fatalf("expected prev=9 delta=+3, got prev=%v delta=%v", prev, delta)
	}
	if h0, p0, d0 := buildUsageRankHistory(nil, 7, "M-7", "M"); h0 != nil || p0 != nil || d0 != nil {
		t.Fatalf("expected nil for empty input, got (%v, %v, %v)", h0, p0, d0)
	}
}

func TestMapGenerationRecordsStructuredJSON(t *testing.T) {
	validJSON := `{"blocks":[{"type":"kv","pairs":[{"label":"威力","value":"75"}]}]}`
	invalidJSON := `{broken`
	rows := []store.GenerationRecordRow{
		{Generation: 2, GameVersionCode: strPtr(""), Description: strPtr("增加效果")},
		{Generation: 99, GameVersionCode: strPtr("CHAMP"), Description: strPtr("威力:75"), VersionExclusive: 1, StructuredData: &validJSON},
		{Generation: 8, GameVersionCode: strPtr("LA"), Description: strPtr("fallback"), VersionExclusive: 1, StructuredData: &invalidJSON},
	}
	got := mapGenerationRecords(rows)
	if len(got) != 3 {
		t.Fatalf("expected 3 records, got %d", len(got))
	}
	if len(got[0].Structured) != 0 {
		t.Fatalf("plain record should omit structured payload, got %s", got[0].Structured)
	}
	if string(got[1].Structured) != validJSON || !got[1].VersionExclusive || got[1].GameVersionName != "Pokémon Champions" {
		t.Fatalf("unexpected Champions mapped record: %+v", got[1])
	}
	if len(got[2].Structured) != 0 {
		t.Fatalf("invalid JSONB must safely fall back to nil Structured, got %s", got[2].Structured)
	}
}

func TestBuildBaseDetailAndFormMetadata(t *testing.T) {
	f64 := func(v float64) *float64 { return &v }
	forms := []PokemonFormEntry{
		assemblePokemonFormEntry(
			store.PokemonFormModel{
				ID: 10, PokemonID: 103, FormType: "default", FormCategory: "default",
				NameZh: "椰蛋树", IsDefault: 1, SortOrder: 0,
				Category: strPtr("椰子宝可梦"), HeightM: f64(2.0), WeightKg: f64(120.0), IntroducedGeneration: intPtr(1),
			},
			nil, nil, nil, nil, nil,
		),
		assemblePokemonFormEntry(
			store.PokemonFormModel{
				ID: 11, PokemonID: 103, FormType: "alola", FormCategory: "regional-alola",
				NameZh: "椰蛋树（阿罗拉的样子）", IsDefault: 0, SortOrder: 1,
				Category: strPtr("椰子宝可梦"), HeightM: f64(10.9), WeightKg: f64(415.6), IntroducedGeneration: intPtr(7),
			},
			nil, nil, nil, nil, nil,
		),
	}
	if forms[1].HeightM == nil || *forms[1].HeightM != 10.9 || forms[1].WeightKg == nil || *forms[1].WeightKg != 415.6 {
		t.Fatalf("expected Alolan form height/weight preserved, got %+v", forms[1])
	}
	if forms[1].IntroducedGeneration == nil || *forms[1].IntroducedGeneration != 7 {
		t.Fatalf("expected Alolan introducedGeneration=7, got %+v", forms[1].IntroducedGeneration)
	}
	detail := buildBaseDetail(&store.PokemonModel{ID: 103, NameZh: "椰蛋树"}, forms)
	if detail.Category != "椰子宝可梦" || detail.HeightM == nil || *detail.HeightM != 2.0 || detail.WeightKg == nil || *detail.WeightKg != 120.0 {
		t.Fatalf("expected top-level detail to fall back cleanly to default form meta, got %+v", detail)
	}
}

func TestPickDefaultChampionsSeasonID(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, utils.ShanghaiLocation)
	seasons := []ChampionsSeasonSummary{
		{
			ID:      3,
			StartAt: "2027-01-01T10:00:00+08:00",
			EndAt:   "2027-02-01T09:59:59+08:00",
		},
		{
			ID:      2,
			StartAt: "2026-12-01T10:00:00+08:00",
			EndAt:   "2026-12-31T23:59:59+08:00",
		},
		{
			ID:      1,
			StartAt: "2026-11-01T10:00:00+08:00",
			EndAt:   "2026-11-30T23:59:59+08:00",
		},
	}

	if id, ok := pickDefaultChampionsSeasonID(seasons, now); !ok || id != 2 {
		t.Fatalf("active season = (%d, %v), want (2, true)", id, ok)
	}

	offSeason := time.Date(2027, 1, 1, 2, 0, 0, 0, utils.ShanghaiLocation)
	if id, ok := pickDefaultChampionsSeasonID(seasons, offSeason); !ok || id != 2 {
		t.Fatalf("off-season fallback = (%d, %v), want (2, true)", id, ok)
	}

	allFuture := time.Date(2026, 10, 1, 0, 0, 0, 0, utils.ShanghaiLocation)
	if id, ok := pickDefaultChampionsSeasonID(seasons, allFuture); !ok || id != 3 {
		t.Fatalf("all-future fallback = (%d, %v), want (3, true)", id, ok)
	}

	if id, ok := pickDefaultChampionsSeasonID(nil, now); ok || id != 0 {
		t.Fatalf("empty seasons = (%d, %v), want (0, false)", id, ok)
	}
}

func TestListPokemon_LatestSeasonCacheHit(t *testing.T) {
	// Using New(nil) proves warm-cache hits execute zero DB queries.
	svc := New(nil)
	ctx := context.Background()

	svc.seasonsCache.Set(seasonsCacheKey, []ChampionsSeasonSummary{
		{
			ID:      2,
			StartAt: "2026-01-01T00:00:00+08:00",
			EndAt:   "2099-01-01T00:00:00+08:00",
		},
	})
	svc.usageListCache.Set("usage-roster:2:double", []pokemonListRow{
		{
			poke:            pokemonBasicRow{ID: 727, DexNumber: 727, NameZh: "炽焰咆哮虎", NameEn: "Incineroar"},
			formID:          7270,
			formType:        "default",
			formName:        "炽焰咆哮虎",
			isDefault:       true,
			usageRank:       intPtr(1),
			usageRankChange: intPtr(2),
			primaryType:     "火",
			secondaryType:   "恶",
			image:           &ImageAsset{URL: "https://example.test/incineroar.png"},
			hasCardMeta:     true,
		},
		{
			poke:          pokemonBasicRow{ID: 6, DexNumber: 6, NameZh: "喷火龙", NameEn: "Charizard"},
			formID:        602,
			formType:      "mega-y",
			formName:      "超级喷火龙Y",
			isDefault:     false,
			usageRank:     intPtr(2),
			primaryType:   "火",
			secondaryType: "飞行",
			image:         &ImageAsset{URL: "https://example.test/charizard-y.png"},
			hasCardMeta:   true,
		},
	})

	lim := 1
	page, err := svc.ListPokemon(ctx, PokemonListFilters{
		UseLatestSeason: true,
		BattleFormat:    "double",
		Sort:            "usage",
		Order:           "asc",
		View:            "card",
		Limit:           &lim,
		Offset:          0,
	})
	if err != nil {
		t.Fatalf("ListPokemon(latest) error: %v", err)
	}
	if len(page.Items) != 1 || !page.HasMore {
		t.Fatalf("unexpected page: len=%d hasMore=%v", len(page.Items), page.HasMore)
	}
	if page.Items[0].ID != 727 || page.Items[0].PrimaryType != "火" || page.Items[0].SecondaryType != "恶" || page.Items[0].UsageRank == nil || *page.Items[0].UsageRank != 1 {
		t.Fatalf("unexpected first usage item: %+v", page.Items[0])
	}

	pos, err := svc.GetPokemonCardPosition(ctx, 6, PokemonListFilters{
		UseLatestSeason: true,
		BattleFormat:    "double",
		Sort:            "usage",
		Order:           "asc",
	}, intPtr(602))
	if err != nil || pos == nil || *pos != 1 {
		t.Fatalf("GetPokemonCardPosition(latest) = (%v, %v), want (1, nil)", pos, err)
	}

	// Query + desc ordering over cached roster without mutating cache order.
	descRes, err := svc.ListPokemon(ctx, PokemonListFilters{
		UseLatestSeason: true,
		BattleFormat:    "double",
		Sort:            "usage",
		Order:           "desc",
		View:            "card",
	})
	if err != nil || len(descRes.Items) != 2 || descRes.Items[0].ID != 6 {
		t.Fatalf("ListPokemon(latest, desc) = (%+v, %v), want ID=6 first", descRes.Items, err)
	}
}

func TestIsKnownChampionsSeasonGuardsEmptyCacheEviction(t *testing.T) {
	svc := New(nil)
	ctx := context.Background()

	svc.seasonsCache.Set(seasonsCacheKey, []ChampionsSeasonSummary{
		{ID: 2, SeasonCode: "S2", RegulationCode: "Reg-M-A"},
	})
	if !svc.isKnownChampionsSeason(ctx, 2) {
		t.Fatal("expected season 2 to be recognized from seasonsCache")
	}
	if svc.isKnownChampionsSeason(ctx, 0) || svc.isKnownChampionsSeason(ctx, -1) || svc.isKnownChampionsSeason(ctx, 99999) {
		t.Fatal("expected invalid or nonexistent season IDs to return false")
	}

	// Pre-warm hot season entries across all three season-scoped caches.
	svc.usageListCache.Set("usage-roster:2:double", []pokemonListRow{{formID: 7270}})
	svc.speedMetaCache.Set("speedmeta:2:double", []ChampionsSpeedMetaEntry{{PokemonID: 727}})
	svc.metaOpponentsCache.Set("meta:2:double", []metaOpponentPreset{{PokemonID: 727}})

	// Simulate probing 80 nonexistent season IDs (> maxEntries of all three caches):
	// gated empty-cache writes must skip unknown seasons and never evict hot season entries.
	for badSeason := 10000; badSeason < 10080; badSeason++ {
		if svc.isKnownChampionsSeason(ctx, badSeason) {
			t.Fatalf("unexpected known season %d", badSeason)
		}
	}
	// Verify a known season IS allowed to cache an empty slice when no rows exist yet.
	if !svc.isKnownChampionsSeason(ctx, 2) {
		t.Fatal("expected known season 2 to remain eligible for empty-slice caching")
	}

	if got, ok := svc.usageListCache.Get("usage-roster:2:double"); !ok || len(got) != 1 {
		t.Fatalf("hot usageListCache entry evicted: ok=%v len=%d", ok, len(got))
	}
	if got, ok := svc.speedMetaCache.Get("speedmeta:2:double"); !ok || len(got) != 1 {
		t.Fatalf("hot speedMetaCache entry evicted: ok=%v len=%d", ok, len(got))
	}
	if got, ok := svc.metaOpponentsCache.Get("meta:2:double"); !ok || len(got) != 1 {
		t.Fatalf("hot metaOpponentsCache entry evicted: ok=%v len=%d", ok, len(got))
	}
}
