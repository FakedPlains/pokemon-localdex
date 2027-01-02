package datasync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/pokechamdb"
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

func TestUsageResolverRulesAndBUG05Aliases(t *testing.T) {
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
			{ID: 201, NameZh: "咒术之符", NameJa: strPtr("のろいのおふだ")},
		},
		[]store.AbilityModel{
			{ID: 300, NameZh: "沙隐", NameJa: strPtr("すながくれ")},
			{ID: 301, NameZh: "咒术之躯", NameJa: strPtr("のろわれボディ")},
			{ID: 302, NameZh: "诱爆", NameJa: strPtr("ゆうばく")},
		},
	)

	pid, fid := resolver.LookupBySlug("floette")
	if pid == nil || *pid != 670 || fid == nil || *fid != 10 {
		t.Fatalf("LookupBySlug(floette) = (%v, %v), want (670, 10)", pid, fid)
	}
	pid, fid = resolver.LookupBySlug("indeedee-female")
	if pid == nil || *pid != 876 || fid == nil || *fid != 21 {
		t.Fatalf("LookupBySlug(indeedee-female) = (%v, %v), want (876, 21)", pid, fid)
	}
	pid, fid = resolver.LookupPartner("", "仆斩将军")
	if pid == nil || *pid != 983 || fid == nil || *fid != 30 {
		t.Fatalf("LookupPartner(仆斩将军) = (%v, %v), want (983, 30)", pid, fid)
	}

	id, nameZh := resolver.ResolveCatalogName("items", "プテラナイト")
	if id == nil || *id != 200 || nameZh != "化石翼龙进化石" {
		t.Fatalf("ResolveCatalogName(items, プテラナイト) = (%v, %q), want (200, 化石翼龙进化石)", id, nameZh)
	}
	id, nameZh = resolver.ResolveCatalogName("abilities", "すなかくれ")
	if id == nil || *id != 300 || nameZh != "沙隐" {
		t.Fatalf("ResolveCatalogName(abilities, すなかくれ) = (%v, %q), want (300, 沙隐)", id, nameZh)
	}
	id, nameZh = resolver.ResolveCatalogName("moves", "10まんボルト")
	if id == nil || *id != 100 || nameZh != "十万伏特" {
		t.Fatalf("ResolveCatalogName(moves, 10まんボルト) = (%v, %q), want (100, 十万伏特)", id, nameZh)
	}

	// BUG-05 Chinese alias resolutions (legacy/community translations -> 52Poké standard names)
	if id, nameZh = resolver.ResolveCatalogName("items", "诅咒之符"); id == nil || *id != 201 || nameZh != "咒术之符" {
		t.Fatalf("BUG-05 item alias failed: got (%v, %q), want (201, 咒术之符)", id, nameZh)
	}
	if id, nameZh = resolver.ResolveCatalogName("abilities", "诅咒之躯"); id == nil || *id != 301 || nameZh != "咒术之躯" {
		t.Fatalf("BUG-05 ability alias failed: got (%v, %q), want (301, 咒术之躯)", id, nameZh)
	}
	if id, nameZh = resolver.ResolveCatalogName("abilities", "引爆"); id == nil || *id != 302 || nameZh != "诱爆" {
		t.Fatalf("BUG-05 ability alias failed: got (%v, %q), want (302, 诱爆)", id, nameZh)
	}
}

func TestUsageResolverDeterminism(t *testing.T) {
	// Even when placeholder/higher-ID duplicate moves appear after official rows,
	// indexCatalog must deterministically keep the lowest canonical ID.
	resolver := buildUsageResolver(
		[]store.PokemonModel{
			{ID: 479, NameZh: "洛托姆"},
		},
		[]store.PokemonFormModel{
			{ID: 505, PokemonID: 479, FormType: "wash", NameZh: "清洗洛托姆", NameEn: strPtr("Rotom-Wash"), IsDefault: 0},
			{ID: 502, PokemonID: 479, FormType: "heat", NameZh: "加热洛托姆", NameEn: strPtr("Rotom-Heat"), IsDefault: 0},
		},
		[]store.MoveModel{
			{ID: 85, NameZh: "十万伏特", NameJa: strPtr("１０まんボルト")},
			{ID: 900012, NameZh: "十万伏特", NameJa: strPtr("１０まんボルト")},
		},
		nil,
		nil,
	)

	// Official move ID 85 must win over placeholder 900012.
	if id, _ := resolver.ResolveCatalogName("moves", "十万伏特"); id == nil || *id != 85 {
		t.Fatalf("ResolveCatalogName(十万伏特) = %v, want canonical id 85", id)
	}

	// Prefix fallback across multiple non-default forms must always pick the lowest formID (502).
	for i := 0; i < 30; i++ {
		pid, fid := resolver.LookupBySlug("rotom")
		if pid == nil || *pid != 479 || fid == nil || *fid != 502 {
			t.Fatalf("iter %d: LookupBySlug(rotom) = (%v, %v), want deterministic (479, 502)", i, pid, fid)
		}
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
	listFn   func(ctx context.Context, season, format string) (*pokechamdb.UsageListSnapshot, error)
	detailFn func(ctx context.Context, slug, season, format string, jaToSlug map[string]string) (*pokechamdb.UsagePokemonDetail, error)
}

func (s *mockUsageSource) FetchUsageList(ctx context.Context, season, format string) (*pokechamdb.UsageListSnapshot, error) {
	return s.listFn(ctx, season, format)
}
func (s *mockUsageSource) FetchPokemonDetail(ctx context.Context, slug, season, format string, jaToSlug map[string]string) (*pokechamdb.UsagePokemonDetail, error) {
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
		listFn: func(_ context.Context, season, format string) (*pokechamdb.UsageListSnapshot, error) {
			return &pokechamdb.UsageListSnapshot{
				FetchedAt: "2026-12-10T04:00:00Z",
				Entries: []pokechamdb.UsagePokemonEntry{
					{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"},
					{Slug: "ditto", Rank: 2, NameJa: "メタモン"},
				},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*pokechamdb.UsagePokemonDetail, error) {
			if slug == "ditto" {
				return nil, errors.New("upstream 502")
			}
			return &pokechamdb.UsagePokemonDetail{
				Slug:    slug,
				Moves:   []pokechamdb.UsageNamedEntry{{Name: "10まんボルト", Rank: 1, Percentage: 88.5}},
				Natures: []pokechamdb.UsageNamedEntry{{Name: "いじっぱり", Rank: 1, Percentage: 60.0}},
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
	if len(repo.usageRankDaily) != 4 {
		t.Fatalf("expected 4 daily rank rows, got %d: %+v", len(repo.usageRankDaily), repo.usageRankDaily)
	}
	for _, dr := range repo.usageRankDaily {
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
		listFn: func(_ context.Context, _, _ string) (*pokechamdb.UsageListSnapshot, error) {
			return &pokechamdb.UsageListSnapshot{
				FetchedAt: curFetchedAt,
				Entries:   []pokechamdb.UsagePokemonEntry{{Slug: "pikachu", Rank: curRank, NameJa: "ピカチュウ"}},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*pokechamdb.UsagePokemonDetail, error) {
			return &pokechamdb.UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

	curRank = 10
	curFetchedAt = "2026-12-13T20:00:00Z"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-7", Formats: "double"}); err != nil {
		t.Fatalf("day 1 sync: %v", err)
	}
	curRank = 9
	curFetchedAt = "2026-12-14T10:30:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-7", Formats: "double"}); err != nil {
		t.Fatalf("day 1 rerun: %v", err)
	}
	if len(repo.usageRankDaily) != 1 || repo.usageRankDaily[0].Rank != 9 {
		t.Fatalf("expected 1 idempotent row with rank=9, got %+v", repo.usageRankDaily)
	}

	curRank = 6
	curFetchedAt = "2026-12-15T04:00:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-7", Formats: "double"}); err != nil {
		t.Fatalf("day 2 sync: %v", err)
	}
	if len(repo.usageRankDaily) != 2 {
		t.Fatalf("expected 2 daily rows across 2 Shanghai dates, got %+v", repo.usageRankDaily)
	}
}

func TestUsageSyncServiceDryRunAndCancel(t *testing.T) {
	repo := &mockUsageRepo{
		season: &store.ChampionsSeasonModel{ID: 8, SeasonCode: "M-8"},
	}
	src := &mockUsageSource{
		listFn: func(_ context.Context, _, _ string) (*pokechamdb.UsageListSnapshot, error) {
			return &pokechamdb.UsageListSnapshot{
				Entries: []pokechamdb.UsagePokemonEntry{{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"}},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*pokechamdb.UsagePokemonDetail, error) {
			return &pokechamdb.UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-8", Formats: "single", DryRun: true}); err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}
	if len(repo.usagePokemon) != 0 {
		t.Fatalf("expected 0 writes in DryRun, got %d", len(repo.usagePokemon))
	}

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
		listFn: func(_ context.Context, _, _ string) (*pokechamdb.UsageListSnapshot, error) {
			return &pokechamdb.UsageListSnapshot{
				FetchedAt: "2026-12-16T04:00:00+08:00",
				Entries: []pokechamdb.UsagePokemonEntry{
					{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"},
					{Slug: "Pikachu", Rank: 2, NameJa: "ピカチュウ"},
					{Slug: "mystery-mon", Rank: 3, NameJa: "神秘兽"},
				},
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*pokechamdb.UsagePokemonDetail, error) {
			detailSlugs = append(detailSlugs, slug)
			return &pokechamdb.UsagePokemonDetail{
				Slug: slug,
				Moves: []pokechamdb.UsageNamedEntry{
					{Name: "十万伏特", Rank: 1, Percentage: 60},
					{Name: "10まんボルト", Rank: 2, Percentage: 40},
					{Name: "未知新招式", Rank: 3, Percentage: 10},
				},
				Items: []pokechamdb.UsageNamedEntry{
					{Name: "气势披带", Rank: 1, Percentage: 50},
					{Name: "未知新道具", Rank: 2, Percentage: 15},
				},
				Abilities: []pokechamdb.UsageNamedEntry{
					{Name: "ひらいしん", Rank: 1, Percentage: 80},
					{Name: "未知新特性", Rank: 2, Percentage: 5},
				},
				Natures: []pokechamdb.UsageNamedEntry{
					{Name: "胆小", Rank: 1, Percentage: 70},
					{Name: "未知性格", Rank: 2, Percentage: 5},
				},
				Partners: []pokechamdb.UsagePartnerEntry{
					{Slug: "indeedee-female", NameJa: "爱管侍(雌性的样子)", Rank: 1},
					{Slug: "unknown-mate", NameJa: "未知队友", Rank: 2},
				},
			}, nil
		},
	}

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
	if len(repo.usageMoves) != 1 || repo.usageMoves[0].MoveID != 85 || len(repo.usageItems) != 1 || len(repo.usageAbilities) != 1 || len(repo.usageNatures) != 1 || len(repo.usagePartners) != 1 {
		t.Fatalf("unexpected resolved detail rows")
	}
	if len(sum) != 1 || len(sum[0].Results) != 1 || sum[0].Results[0].SkippedPokemon != 1 || sum[0].Results[0].Unmatched == nil || sum[0].Results[0].Unmatched.Total() != 6 {
		t.Fatalf("expected 6 unmatched entries across all categories, got %+v", sum)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "Run unmatched summary") {
		t.Fatalf("expected unmatched summary log line, got logs=%v", logs)
	}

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
		listFn: func(_ context.Context, _, _ string) (*pokechamdb.UsageListSnapshot, error) {
			return &pokechamdb.UsageListSnapshot{
				Entries:   []pokechamdb.UsagePokemonEntry{{Slug: "pikachu", Rank: curRank, NameJa: "ピカチュウ"}},
				FetchedAt: curFetchedAt,
				UpdatedAt: curUpdatedAt,
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*pokechamdb.UsagePokemonDetail, error) {
			return &pokechamdb.UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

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

	curFetchedAt = "2026-12-17T04:00:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-9", Formats: "double"}); err != nil {
		t.Fatalf("run 2 sync: %v", err)
	}
	if len(repo.usageRankDaily) != 1 {
		t.Fatalf("expected 1 deduplicated daily row when updatedAt unchanged, got %d", len(repo.usageRankDaily))
	}

	curRank = 3
	curUpdatedAt = "2026-12-17T00:30:00+09:00"
	curFetchedAt = "2026-12-18T04:00:00+08:00"
	if _, err := svc.Sync(context.Background(), UsageSyncRequest{Season: "M-9", Formats: "double"}); err != nil {
		t.Fatalf("run 3 sync: %v", err)
	}
	if len(repo.usageRankDaily) != 2 || utils.FormatShanghaiDate(repo.usageRankDaily[1].SnapshotDate) != "2026-12-16" {
		t.Fatalf("expected 2nd row with Shanghai date 2026-12-16, got %+v", repo.usageRankDaily)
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
		listFn: func(_ context.Context, season, format string) (*pokechamdb.UsageListSnapshot, error) {
			fetched = append(fetched, season+":"+format)
			updatedAt := "2026-12-01T12:00:00+08:00"
			if season == "M-9" {
				updatedAt = "2026-12-16T12:00:00+08:00"
			}
			return &pokechamdb.UsageListSnapshot{
				Entries:   []pokechamdb.UsagePokemonEntry{{Slug: "pikachu", Rank: 1, NameJa: "ピカチュウ"}},
				FetchedAt: "2026-12-17T04:00:00+08:00",
				UpdatedAt: updatedAt,
			}, nil
		},
		detailFn: func(_ context.Context, slug, _, _ string, _ map[string]string) (*pokechamdb.UsagePokemonDetail, error) {
			return &pokechamdb.UsagePokemonDetail{Slug: slug}, nil
		},
	}

	svc := NewUsageSyncWithRepo(repo, src)
	svc.logf = func(string, ...any) {}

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
