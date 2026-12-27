package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

func strPtr(s string) *string { return &s }
func intPtr(v int) *int       { return &v }

func TestParseUsageFormats(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{"single", "double"}},
		{"all", []string{"single", "double"}},
		{"single", []string{"single"}},
		{"double, single, double", []string{"double", "single"}},
		{"tournament", nil},
		{"bogus", nil},
	}
	for _, tc := range cases {
		got := ParseUsageFormats(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("ParseUsageFormats(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("ParseUsageFormats(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestResolveNatureIDCanonical(t *testing.T) {
	// Verify canonical IDs match frontend/shared-types/src/constants.ts 1:1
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
		if def, ok := natureDefs[tc.want]; !ok || def.NameZh == "" {
			t.Errorf("natureDefs missing id %d", tc.want)
		}
	}
	if got := ResolveNatureID("不存在的性格"); got != nil {
		t.Errorf("expected nil for unknown nature, got %d", *got)
	}
}

func TestUsageResolverRules(t *testing.T) {
	resolver := buildUsageResolver(
		[]store.PokemonModel{
			{ID: 670, NameZh: "花叶蒂", NameJa: strPtr("フラエッテ")},
			{ID: 876, NameZh: "爱管侍", NameJa: strPtr("イエッサン")},
			{ID: 983, NameZh: "仆刀将军", NameJa: strPtr("ドドゲザン")},
		},
		[]store.PokemonFormModel{
			{ID: 10, PokemonID: 670, FormType: "eternal", NameZh: "永恒之花", NameEn: strPtr("Floette-Eternal"), IsDefault: 0},
			{ID: 20, PokemonID: 876, FormType: "default", NameZh: "雄性", NameEn: strPtr("Indeedee"), IsDefault: 1},
			{ID: 21, PokemonID: 876, FormType: "female", NameZh: "雌性", NameEn: strPtr("Indeedee-F"), IsDefault: 0},
			{ID: 30, PokemonID: 983, FormType: "default", NameZh: "仆刀将军", NameEn: strPtr("Kingambit"), IsDefault: 1},
		},
		[]store.MoveModel{
			{ID: 100, NameZh: "十万伏特", NameJa: strPtr("１０まんボルト")},
		},
		[]store.ItemModel{
			{ID: 200, NameZh: "化石翼龙进化石", NameJa: strPtr("リプテラナイト")},
		},
		[]store.AbilityModel{
			{ID: 300, NameZh: "沙隐", NameJa: strPtr("すながくれ")},
		},
	)

	// Slug override: floette -> floette-eternal
	pid, fid := resolver.LookupBySlug("floette")
	if pid == nil || *pid != 670 || fid == nil || *fid != 10 {
		t.Fatalf("LookupBySlug(floette) = (%v, %v), want (670, 10)", pid, fid)
	}

	// -female normalization -> -f
	pid, fid = resolver.LookupBySlug("indeedee-female")
	if pid == nil || *pid != 876 || fid == nil || *fid != 21 {
		t.Fatalf("LookupBySlug(indeedee-female) = (%v, %v), want (876, 21)", pid, fid)
	}

	// Chinese partner alias: 仆斩将军 -> 仆刀将军
	pid, fid = resolver.LookupPartner("", "仆斩将军")
	if pid == nil || *pid != 983 || fid == nil || *fid != 30 {
		t.Fatalf("LookupPartner(仆斩将军) = (%v, %v), want (983, 30)", pid, fid)
	}

	// Japanese alias lookup for item and ability
	id, nameZh := resolver.ResolveCatalogName("items", "プテラナイト")
	if id == nil || *id != 200 || nameZh != "化石翼龙进化石" {
		t.Fatalf("ResolveCatalogName(items, プテラナイト) = (%v, %q), want (200, 化石翼龙进化石)", id, nameZh)
	}
	id, nameZh = resolver.ResolveCatalogName("abilities", "すなかくれ")
	if id == nil || *id != 300 || nameZh != "沙隐" {
		t.Fatalf("ResolveCatalogName(abilities, すなかくれ) = (%v, %q), want (300, 沙隐)", id, nameZh)
	}
	// Fullwidth alnum move lookup
	id, nameZh = resolver.ResolveCatalogName("moves", "10まんボルト")
	if id == nil || *id != 100 || nameZh != "十万伏特" {
		t.Fatalf("ResolveCatalogName(moves, 10まんボルト) = (%v, %q), want (100, 十万伏特)", id, nameZh)
	}
}

// ── In-Memory Mock Repo & Source for UsageSyncService Tests ──

type mockUsageRepo struct {
	season    *store.ChampionsSeasonModel
	seasons   map[string]*store.ChampionsSeasonModel
	pokes     []store.PokemonModel
	forms     []store.PokemonFormModel
	moves     []store.MoveModel
	items     []store.ItemModel
	abilities []store.AbilityModel

	nextID         int
	usagePokemon   []store.ChampionsUsagePokemonModel
	usageRankDaily []store.ChampionsUsageRankDailyModel
	usageMoves     []store.ChampionsUsageMoveModel
	usageItems     []store.ChampionsUsageItemModel
	usageAbilities []store.ChampionsUsageAbilityModel
	usageNatures   []store.ChampionsUsageNatureModel
	usagePartners  []store.ChampionsUsagePartnerModel
	usageEVs       []store.ChampionsUsageEvSpreadModel
}

func (m *mockUsageRepo) WithTx(ctx context.Context, fn func(tx UsageSyncRepo) error) error {
	return fn(m)
}
func (m *mockUsageRepo) FindChampionsSeasonByCode(_ context.Context, code string) (*store.ChampionsSeasonModel, error) {
	if m.seasons != nil {
		if row, ok := m.seasons[code]; ok {
			return row, nil
		}
	}
	if m.season != nil && m.season.SeasonCode == code {
		return m.season, nil
	}
	return nil, nil
}
func (m *mockUsageRepo) FindLatestActiveChampionsSeason(_ context.Context, _ time.Time) (*store.ChampionsSeasonModel, error) {
	return m.season, nil
}
func (m *mockUsageRepo) ListAllPokemonForResolve(_ context.Context) ([]store.PokemonModel, error) {
	return m.pokes, nil
}
func (m *mockUsageRepo) ListAllPokemonFormsForResolve(_ context.Context) ([]store.PokemonFormModel, error) {
	return m.forms, nil
}
func (m *mockUsageRepo) ListAllMovesForResolve(_ context.Context) ([]store.MoveModel, error) {
	return m.moves, nil
}
func (m *mockUsageRepo) ListAllItemsForResolve(_ context.Context) ([]store.ItemModel, error) {
	return m.items, nil
}
func (m *mockUsageRepo) ListAllAbilitiesForResolve(_ context.Context) ([]store.AbilityModel, error) {
	return m.abilities, nil
}
func (m *mockUsageRepo) UpsertChampionsUsagePokemon(_ context.Context, row *store.ChampionsUsagePokemonModel) (int, error) {
	for i := range m.usagePokemon {
		existing := &m.usagePokemon[i]
		if existing.SeasonID == row.SeasonID &&
			existing.Format == row.Format &&
			existing.EventID == row.EventID &&
			existing.FormID == row.FormID {
			existing.PokemonID = row.PokemonID
			existing.Rank = row.Rank
			existing.FetchedAt = row.FetchedAt
			return existing.ID, nil
		}
	}
	m.nextID++
	cp := *row
	cp.ID = m.nextID
	m.usagePokemon = append(m.usagePokemon, cp)
	return cp.ID, nil
}
func (m *mockUsageRepo) UpsertChampionsUsageRankDaily(_ context.Context, rows []store.ChampionsUsageRankDailyModel) (int, error) {
	for _, r := range rows {
		dateKey := utils.FormatShanghaiDate(r.SnapshotDate)
		updated := false
		for i := range m.usageRankDaily {
			if m.usageRankDaily[i].UsagePokemonID == r.UsagePokemonID &&
				utils.FormatShanghaiDate(m.usageRankDaily[i].SnapshotDate) == dateKey {
				m.usageRankDaily[i].Rank = r.Rank
				m.usageRankDaily[i].FetchedAt = r.FetchedAt
				updated = true
				break
			}
		}
		if !updated {
			m.usageRankDaily = append(m.usageRankDaily, r)
		}
	}
	return len(rows), nil
}
func (m *mockUsageRepo) UpsertAndPruneUsageMoves(_ context.Context, parentID int, rows []store.ChampionsUsageMoveModel) (int, error) {
	for _, r := range rows {
		m.nextID++
		r.ID = m.nextID
		r.UsagePokemonID = parentID
		m.usageMoves = append(m.usageMoves, r)
	}
	return len(rows), nil
}
func (m *mockUsageRepo) UpsertAndPruneUsageItems(_ context.Context, parentID int, rows []store.ChampionsUsageItemModel) (int, error) {
	for _, r := range rows {
		m.nextID++
		r.ID = m.nextID
		r.UsagePokemonID = parentID
		m.usageItems = append(m.usageItems, r)
	}
	return len(rows), nil
}
func (m *mockUsageRepo) UpsertAndPruneUsageAbilities(_ context.Context, parentID int, rows []store.ChampionsUsageAbilityModel) (int, error) {
	for _, r := range rows {
		m.nextID++
		r.ID = m.nextID
		r.UsagePokemonID = parentID
		m.usageAbilities = append(m.usageAbilities, r)
	}
	return len(rows), nil
}
func (m *mockUsageRepo) UpsertAndPruneUsageNatures(_ context.Context, parentID int, rows []store.ChampionsUsageNatureModel) (int, error) {
	for _, r := range rows {
		m.nextID++
		r.ID = m.nextID
		r.UsagePokemonID = parentID
		m.usageNatures = append(m.usageNatures, r)
	}
	return len(rows), nil
}
func (m *mockUsageRepo) UpsertAndPruneUsagePartners(_ context.Context, parentID int, rows []store.ChampionsUsagePartnerModel) (int, error) {
	for _, r := range rows {
		m.nextID++
		r.ID = m.nextID
		r.UsagePokemonID = parentID
		m.usagePartners = append(m.usagePartners, r)
	}
	return len(rows), nil
}
func (m *mockUsageRepo) UpsertAndPruneUsageEvSpreads(_ context.Context, parentID int, rows []store.ChampionsUsageEvSpreadModel) (int, error) {
	for _, r := range rows {
		m.nextID++
		r.ID = m.nextID
		r.UsagePokemonID = parentID
		m.usageEVs = append(m.usageEVs, r)
	}
	return len(rows), nil
}

type mockUsageSource struct {
	listFn   func(ctx context.Context, season, format string) (*UsageListSnapshot, error)
	detailFn func(ctx context.Context, slug, season, format string, jaToSlug map[string]string) (*UsagePokemonDetail, error)
}

func (s *mockUsageSource) FetchUsageList(ctx context.Context, season, format string) (*UsageListSnapshot, error) {
	return s.listFn(ctx, season, format)
}
func (s *mockUsageSource) FetchPokemonDetail(ctx context.Context, slug, season, format string, jaToSlug map[string]string) (*UsagePokemonDetail, error) {
	return s.detailFn(ctx, slug, season, format, jaToSlug)
}

func TestUsageSyncServiceSyncAndDegrade(t *testing.T) {
	repo := &mockUsageRepo{
		season: &store.ChampionsSeasonModel{ID: 7, SeasonCode: "M-7"},
		pokes: []store.PokemonModel{
			{ID: 25, NameZh: "皮卡丘"},
			{ID: 132, NameZh: "百变怪"},
		},
		forms: []store.PokemonFormModel{
			{ID: 250, PokemonID: 25, FormType: "default", NameZh: "皮卡丘", NameEn: strPtr("Pikachu"), IsDefault: 1},
			{ID: 1320, PokemonID: 132, FormType: "default", NameZh: "百变怪", NameEn: strPtr("Ditto"), IsDefault: 1},
		},
		moves: []store.MoveModel{{ID: 85, NameZh: "十万伏特", NameJa: strPtr("１０まんボルト")}},
	}
	src := &mockUsageSource{
		listFn: func(_ context.Context, season, format string) (*UsageListSnapshot, error) {
			return &UsageListSnapshot{
				FetchedAt: "2026-12-10T04:00:00Z",
				Entries: []UsagePokemonEntry{
					{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"},
					{Slug: "ditto", Rank: 2, NameJa: "メタモン"},
				},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*UsagePokemonDetail, error) {
			if slug == "ditto" {
				return nil, errors.New("upstream 502")
			}
			return &UsagePokemonDetail{
				Slug:    slug,
				Moves:   []UsageNamedEntry{{Name: "10まんボルト", Rank: 1, Percentage: 88.5}},
				Natures: []UsageNamedEntry{{Name: "いじっぱり", Rank: 1, Percentage: 60.0}},
			}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

	summary, err := svc.Sync(context.Background(), UsageSyncRequest{
		Season:  "latest",
		Formats: "single,double",
	})
	if err != nil {
		t.Fatalf("Sync returned unexpected error: %v", err)
	}
	if len(summary) != 1 || summary[0].SeasonCode != "M-7" || len(summary[0].Results) != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	for _, r := range summary[0].Results {
		if r.PokemonCount != 2 || r.DetailOK != 1 || r.DetailErrors != 1 {
			t.Errorf("unexpected format stat: %+v", r)
		}
	}
	if len(repo.usageMoves) != 2 || repo.usageMoves[0].MoveID != 85 {
		t.Fatalf("unexpected usageMoves: %+v", repo.usageMoves)
	}
	if len(repo.usageNatures) != 2 || repo.usageNatures[0].NatureID != 3 {
		t.Fatalf("expected Adamant nature_id=3, got: %+v", repo.usageNatures)
	}
	// Daily rank snapshots: 2 formats x 2 entries = 4 rows, normalized to Asia/Shanghai
	if len(repo.usageRankDaily) != 4 {
		t.Fatalf("expected 4 daily rank rows, got %d: %+v", len(repo.usageRankDaily), repo.usageRankDaily)
	}
	for _, dr := range repo.usageRankDaily {
		// Fetched at 2026-12-10 12:00+08:00 -> data belongs to T-1 (2026-12-09)
		if got := utils.FormatShanghaiDate(dr.SnapshotDate); got != "2026-12-09" {
			t.Errorf("expected Shanghai T-1 snapshot_date 2026-12-09, got %s", got)
		}
		if _, offset := dr.FetchedAt.Zone(); offset != 8*3600 {
			t.Errorf("expected Asia/Shanghai (+08:00) fetched_at, got offset=%d (%v)", offset, dr.FetchedAt)
		}
	}
}

func TestUsageSyncServiceDailyRankIdempotentAndMultiDay(t *testing.T) {
	repo := &mockUsageRepo{
		season: &store.ChampionsSeasonModel{ID: 7, SeasonCode: "M-7"},
		pokes:  []store.PokemonModel{{ID: 25, NameZh: "皮卡丘"}},
		forms:  []store.PokemonFormModel{{ID: 250, PokemonID: 25, FormType: "default", NameZh: "皮卡丘", NameEn: strPtr("Pikachu"), IsDefault: 1}},
	}

	var curRank int
	var curFetchedAt string
	src := &mockUsageSource{
		listFn: func(_ context.Context, _, _ string) (*UsageListSnapshot, error) {
			return &UsageListSnapshot{
				FetchedAt: curFetchedAt,
				Entries:   []UsagePokemonEntry{{Slug: "pikachu", Rank: curRank, NameJa: "ピカチュウ"}},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*UsagePokemonDetail, error) {
			return &UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

	// Day 1 run at UTC 2026-12-13T20:00:00Z -> Asia/Shanghai 2026-12-14 04:00+08:00 -> snapshot_date T-1 = 2026-12-13
	curRank = 10
	curFetchedAt = "2026-12-13T20:00:00Z"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-7", Formats: "double"}); err != nil {
		t.Fatalf("day 1 sync: %v", err)
	}
	// Same-day re-run at 2026-12-14 10:30+08:00 overwrites 2026-12-13 rank idempotently
	curRank = 9
	curFetchedAt = "2026-12-14T10:30:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-7", Formats: "double"}); err != nil {
		t.Fatalf("day 1 rerun: %v", err)
	}
	if len(repo.usageRankDaily) != 1 || repo.usageRankDaily[0].Rank != 9 {
		t.Fatalf("expected 1 idempotent row with rank=9, got %+v", repo.usageRankDaily)
	}

	// Day 2 run at 2026-12-15 04:00+08:00 -> snapshot_date T-1 = 2026-12-14
	curRank = 6
	curFetchedAt = "2026-12-15T04:00:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-7", Formats: "double"}); err != nil {
		t.Fatalf("day 2 sync: %v", err)
	}
	if len(repo.usageRankDaily) != 2 {
		t.Fatalf("expected 2 daily rows across 2 Shanghai dates, got %+v", repo.usageRankDaily)
	}

	// Verify buildUsageRankHistory computes positive delta (+3) when moving #9 -> #6
	descRows := []store.ChampionsUsageRankDailyModel{repo.usageRankDaily[1], repo.usageRankDaily[0]}
	hist, prev, delta := buildUsageRankHistory(descRows, 7, "M-7", "M")
	if len(hist) != 2 || hist[0].Date != "2026-12-13" || hist[1].Date != "2026-12-14" || hist[0].SeasonCode != "M-7" || hist[0].RegulationCode != "M" {
		t.Fatalf("unexpected history ordering: %+v", hist)
	}
	if prev == nil || *prev != 9 || delta == nil || *delta != 3 {
		t.Fatalf("expected prev=9 delta=+3, got prev=%v delta=%v", prev, delta)
	}
	// Check zero-input returns nil gracefully
	if h0, p0, d0 := buildUsageRankHistory(nil, 7, "M-7", "M"); h0 != nil || p0 != nil || d0 != nil {
		t.Fatalf("expected nil for empty input, got (%v, %v, %v)", h0, p0, d0)
	}
	_ = time.Second
}

func TestUsageSyncServiceDryRunAndCancel(t *testing.T) {
	repo := &mockUsageRepo{
		season: &store.ChampionsSeasonModel{ID: 8, SeasonCode: "M-8"},
	}
	src := &mockUsageSource{
		listFn: func(_ context.Context, _, _ string) (*UsageListSnapshot, error) {
			return &UsageListSnapshot{
				Entries: []UsagePokemonEntry{{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"}},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*UsagePokemonDetail, error) {
			return &UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

	// DryRun writes nothing
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-8", Formats: "single", DryRun: true}); err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}
	if len(repo.usagePokemon) != 0 {
		t.Fatalf("expected 0 writes in DryRun, got %d", len(repo.usagePokemon))
	}

	// Cancelled context stops immediately
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.Sync(ctx, UsageSyncRequest{Season: "M-8", Formats: "single"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestUsageSyncPureIDSkipsAndRecordsUnmatched(t *testing.T) {
	newRepo := func() *mockUsageRepo {
		return &mockUsageRepo{
			season: &store.ChampionsSeasonModel{ID: 8, SeasonCode: "M-8"},
			pokes: []store.PokemonModel{
				{ID: 25, NameZh: "皮卡丘"},
				{ID: 876, NameZh: "爱管侍"},
			},
			forms: []store.PokemonFormModel{
				{ID: 250, PokemonID: 25, FormType: "default", NameZh: "皮卡丘", NameEn: strPtr("Pikachu"), IsDefault: 1},
				{ID: 8762, PokemonID: 876, FormType: "female", NameZh: "爱管侍(雌性的样子)", NameEn: strPtr("Indeedee-F"), IsDefault: 0},
			},
			moves:     []store.MoveModel{{ID: 85, NameZh: "十万伏特", NameJa: strPtr("１０まんボルト")}},
			items:     []store.ItemModel{{ID: 300, NameZh: "气势披带", NameJa: strPtr("きあいのタスキ")}},
			abilities: []store.AbilityModel{{ID: 31, NameZh: "避雷针", NameJa: strPtr("ひらいしん")}},
		}
	}

	var detailSlugs []string
	src := &mockUsageSource{
		listFn: func(_ context.Context, _, _ string) (*UsageListSnapshot, error) {
			return &UsageListSnapshot{
				FetchedAt: "2026-12-16T04:00:00+08:00",
				Entries: []UsagePokemonEntry{
					{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"},
					{Slug: "Pikachu", Rank: 2, NameJa: "ピカチュウ"}, // same slug, case-insensitive -> same form_id=250
					{Slug: "mystery-mon", Rank: 3, NameJa: "神秘兽"},
				},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*UsagePokemonDetail, error) {
			detailSlugs = append(detailSlugs, slug)
			return &UsagePokemonDetail{
				Slug: slug,
				Moves: []UsageNamedEntry{
					{Name: "十万伏特", Rank: 1, Percentage: 60},
					{Name: "10まんボルト", Rank: 2, Percentage: 40}, // synonym of move_id=85 -> deduplicated
					{Name: "未知新招式", Rank: 3, Percentage: 10},
				},
				Items: []UsageNamedEntry{
					{Name: "气势披带", Rank: 1, Percentage: 50},
					{Name: "未知新道具", Rank: 2, Percentage: 15},
				},
				Abilities: []UsageNamedEntry{
					{Name: "ひらいしん", Rank: 1, Percentage: 80},
					{Name: "未知新特性", Rank: 2, Percentage: 5},
				},
				Natures: []UsageNamedEntry{
					{Name: "胆小", Rank: 1, Percentage: 70},
					{Name: "未知性格", Rank: 2, Percentage: 5},
				},
				Partners: []UsagePartnerEntry{
					{Slug: "indeedee-female", NameJa: "爱管侍(雌性的样子)", Rank: 1},
					{Slug: "unknown-mate", NameJa: "未知队友", Rank: 2},
				},
			}, nil
		},
	}

	// 1. Live sync writes pure-ID rows only, skips & records unmatched entries
	repo := newRepo()
	var logs []string
	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	}

	sum, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-8", Formats: "double"})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if len(detailSlugs) != 1 || detailSlugs[0] != "pikachu" {
		t.Fatalf("expected detail fetched only for matched deduplicated pokemon, got %v", detailSlugs)
	}
	if len(repo.usagePokemon) != 1 || repo.usagePokemon[0].PokemonID != 25 || repo.usagePokemon[0].FormID != 250 {
		t.Fatalf("unexpected usagePokemon: %+v", repo.usagePokemon)
	}
	if len(repo.usageRankDaily) != 1 {
		t.Fatalf("expected 1 daily rank row, got %d", len(repo.usageRankDaily))
	}
	if len(repo.usageMoves) != 1 || repo.usageMoves[0].MoveID != 85 {
		t.Fatalf("expected 1 deduplicated move row (id=85), got %+v", repo.usageMoves)
	}
	if len(repo.usageItems) != 1 || repo.usageItems[0].ItemID != 300 {
		t.Fatalf("expected 1 matched item row (id=300), got %+v", repo.usageItems)
	}
	if len(repo.usageAbilities) != 1 || repo.usageAbilities[0].AbilityID != 31 {
		t.Fatalf("expected 1 matched ability row (id=31), got %+v", repo.usageAbilities)
	}
	if len(repo.usageNatures) != 1 || repo.usageNatures[0].NatureID != 11 {
		t.Fatalf("expected 1 matched nature row (id=11), got %+v", repo.usageNatures)
	}
	if len(repo.usagePartners) != 1 || repo.usagePartners[0].PartnerPokemonID != 876 || repo.usagePartners[0].PartnerFormID != 8762 {
		t.Fatalf("expected 1 matched partner row (876/8762), got %+v", repo.usagePartners)
	}

	if len(sum) != 1 || len(sum[0].Results) != 1 || sum[0].Results[0].SkippedPokemon != 1 || sum[0].Results[0].Unmatched == nil || sum[0].Results[0].Unmatched.Total() != 6 {
		t.Fatalf("expected 6 unmatched entries across all categories, got %+v", sum)
	}
	unmatched := sum[0].Results[0].Unmatched
	if unmatched.Pokemon[0] != "mystery-mon (神秘兽)" ||
		unmatched.Partners[0] != "unknown-mate (未知队友)" ||
		unmatched.Moves[0] != "未知新招式" ||
		unmatched.Items[0] != "未知新道具" ||
		unmatched.Abilities[0] != "未知新特性" ||
		unmatched.Natures[0] != "未知性格" {
		t.Fatalf("unexpected unmatched summary contents: %+v", unmatched)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "Run unmatched summary") {
		t.Fatalf("expected unmatched summary log line, got logs=%v", logs)
	}

	// 2. DryRun also collects unmatched entries without persisting any rows
	dryRepo := newRepo()
	drySvc := NewUsageSyncWithRepo(dryRepo, src)
	drySvc.logf = func(string, ...any) {}
	drySum, err := drySvc.Sync(context.Background(), UsageSyncRequest{Season: "M-8", Formats: "double", DryRun: true})
	if err != nil {
		t.Fatalf("DryRun Sync failed: %v", err)
	}
	if len(dryRepo.usagePokemon) != 0 || len(drySum) != 1 || len(drySum[0].Results) != 1 || drySum[0].Results[0].Unmatched == nil || drySum[0].Results[0].Unmatched.Total() != 6 {
		t.Fatalf("expected DryRun to collect 6 unmatched with 0 writes, got rows=%d seasons=%+v", len(dryRepo.usagePokemon), drySum)
	}
}

func TestUsageSyncRejectsUnknownFormat(t *testing.T) {
	svc := NewUsageSyncWithRepo(&mockUsageRepo{
		season: &store.ChampionsSeasonModel{ID: 9, SeasonCode: "M-9"},
	}, &mockUsageSource{})
	svc.logf = func(string, ...any) {}

	if _, err := svc.Sync(context.Background(), UsageSyncRequest{
		Season:  "M-9",
		Formats: "single,bogus",
	}); err == nil {
		t.Fatal("expected error for unknown format token")
	}
}

func TestUsageSyncSnapshotDateFromUpdatedAt(t *testing.T) {
	repo := &mockUsageRepo{
		season: &store.ChampionsSeasonModel{ID: 9, SeasonCode: "M-9"},
		pokes:  []store.PokemonModel{{ID: 25, NameZh: "皮卡丘"}},
		forms:  []store.PokemonFormModel{{ID: 250, PokemonID: 25, FormType: "default", NameZh: "皮卡丘", NameEn: strPtr("Pikachu"), IsDefault: 1}},
	}

	var curUpdatedAt, curFetchedAt string
	var curRank int
	src := &mockUsageSource{
		listFn: func(_ context.Context, _, _ string) (*UsageListSnapshot, error) {
			return &UsageListSnapshot{
				Entries:   []UsagePokemonEntry{{Slug: "pikachu", Rank: curRank, NameJa: "ピカチュウ"}},
				FetchedAt: curFetchedAt,
				UpdatedAt: curUpdatedAt,
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*UsagePokemonDetail, error) {
			return &UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

	// Run 1: upstream updatedAt is 2026-12-14T20:00:00Z -> Asia/Shanghai 2026-12-15 04:00:00+08:00 -> snapshot_date=2026-12-15
	// while job executes on 2026-12-16 04:00+08:00 (fetched_at must stay 2026-12-16T04:00:00+08:00)
	curRank = 5
	curUpdatedAt = "2026-12-14T20:00:00Z"
	curFetchedAt = "2026-12-16T04:00:00+08:00"
	sum, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-9", Formats: "double"})
	if err != nil {
		t.Fatalf("run 1 sync: %v", err)
	}
	if len(sum) != 1 || len(sum[0].Results) != 1 ||
		sum[0].Results[0].SnapshotDate != "2026-12-15" || sum[0].Results[0].UpdatedAt != "2026-12-15T04:00:00+08:00" {
		t.Fatalf("unexpected summary after run 1: %+v", sum)
	}
	if len(repo.usageRankDaily) != 1 ||
		utils.FormatShanghaiDate(repo.usageRankDaily[0].SnapshotDate) != "2026-12-15" ||
		utils.FormatShanghaiRFC3339(repo.usageRankDaily[0].FetchedAt) != "2026-12-16T04:00:00+08:00" {
		t.Fatalf("unexpected daily row after run 1: %+v", repo.usageRankDaily)
	}

	// Run 2: next day (2026-12-17 04:00+08:00), site did NOT update (same updatedAt) ->
	// still overwrites snapshot_date=2026-12-15 (no duplicate row!), while fetched_at advances to 2026-12-17
	curFetchedAt = "2026-12-17T04:00:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-9", Formats: "double"}); err != nil {
		t.Fatalf("run 2 sync: %v", err)
	}
	if len(repo.usageRankDaily) != 1 {
		t.Fatalf("expected 1 deduplicated daily row when updatedAt unchanged, got %d: %+v", len(repo.usageRankDaily), repo.usageRankDaily)
	}
	if utils.FormatShanghaiRFC3339(repo.usageRankDaily[0].FetchedAt) != "2026-12-17T04:00:00+08:00" {
		t.Fatalf("expected fetched_at updated to execution time 2026-12-17T04:00:00+08:00, got %s",
			utils.FormatShanghaiRFC3339(repo.usageRankDaily[0].FetchedAt))
	}

	// Run 3: site updates with +09:00 timestamp (2026-12-17T00:30:00+09:00 -> Asia/Shanghai 2026-12-16 23:30:00+08:00 -> 2026-12-16)
	curRank = 3
	curUpdatedAt = "2026-12-17T00:30:00+09:00"
	curFetchedAt = "2026-12-18T04:00:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-9", Formats: "double"}); err != nil {
		t.Fatalf("run 3 sync: %v", err)
	}
	if len(repo.usageRankDaily) != 2 || utils.FormatShanghaiDate(repo.usageRankDaily[1].SnapshotDate) != "2026-12-16" {
		t.Fatalf("expected 2nd row with Shanghai date 2026-12-16 from +09:00 updatedAt, got %+v", repo.usageRankDaily)
	}
}

func TestUsageSyncMultiSeasons(t *testing.T) {
	if got := ParseUsageSeasons("M-8, M-9, m-8"); len(got) != 2 || got[0] != "M-8" || got[1] != "M-9" {
		t.Fatalf("ParseUsageSeasons with comma Season = %v, want [M-8 M-9]", got)
	}
	if got := ParseUsageSeasons(""); len(got) != 1 || got[0] != "latest" {
		t.Fatalf("ParseUsageSeasons empty = %v, want [latest]", got)
	}

	s8 := &store.ChampionsSeasonModel{ID: 8, SeasonCode: "M-8"}
	s9 := &store.ChampionsSeasonModel{ID: 9, SeasonCode: "M-9"}
	repo := &mockUsageRepo{
		season:  s9,
		seasons: map[string]*store.ChampionsSeasonModel{"M-8": s8, "M-9": s9},
		pokes:   []store.PokemonModel{{ID: 25, NameZh: "皮卡丘"}},
		forms:   []store.PokemonFormModel{{ID: 250, PokemonID: 25, FormType: "default", NameZh: "皮卡丘", NameEn: strPtr("Pikachu"), IsDefault: 1}},
	}

	var fetched []string
	src := &mockUsageSource{
		listFn: func(_ context.Context, season, format string) (*UsageListSnapshot, error) {
			fetched = append(fetched, season+":"+format)
			updatedAt := "2026-12-01T12:00:00+08:00"
			if season == "M-9" {
				updatedAt = "2026-12-16T12:00:00+08:00"
			}
			return &UsageListSnapshot{
				Entries:   []UsagePokemonEntry{{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"}},
				FetchedAt: "2026-12-17T04:00:00+08:00",
				UpdatedAt: updatedAt,
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*UsagePokemonDetail, error) {
			return &UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

	// Comma-separated seasons including "latest" + "M-9" (same season ID=9 -> deduplicated) + "M-8"
	sum, err := svc.Sync(context.Background(), UsageSyncRequest{
		Season:  "M-8,latest,M-9",
		Formats: "double",
	})
	if err != nil {
		t.Fatalf("multi-season Sync: %v", err)
	}
	if len(fetched) != 2 || fetched[0] != "M-8:double" || fetched[1] != "M-9:double" {
		t.Fatalf("expected deduplicated fetches [M-8:double M-9:double], got %v", fetched)
	}
	if len(sum) != 2 || sum[0].SeasonCode != "M-8" || len(sum[0].Results) != 1 || sum[0].Results[0].SnapshotDate != "2026-12-01" ||
		sum[1].SeasonCode != "M-9" || len(sum[1].Results) != 1 || sum[1].Results[0].SnapshotDate != "2026-12-16" {
		t.Fatalf("unexpected multi-season summary: %+v", sum)
	}
	if len(repo.usagePokemon) != 2 || len(repo.usageRankDaily) != 2 {
		t.Fatalf("expected 2 usage_pokemon and 2 daily rows across 2 seasons, got up=%d daily=%d",
			len(repo.usagePokemon), len(repo.usageRankDaily))
	}
}
