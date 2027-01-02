package datasync

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

func shanghaiTime(year int, month time.Month, day, hour, min, sec int) *time.Time {
	t := time.Date(year, month, day, hour, min, sec, 0, utils.ShanghaiLocation)
	return &t
}

func shanghaiTimeValue(year int, month time.Month, day, hour, min, sec int) time.Time {
	return *shanghaiTime(year, month, day, hour, min, sec)
}

func testSeasonMeta() wiki52poke.ChampionsPageMeta {
	return wiki52poke.ChampionsPageMeta{
		URL:       "https://wiki.52poke.com/wiki/seasons",
		Title:     "赛季（Champions）",
		FetchedAt: shanghaiTime(2026, 12, 1, 4, 0, 0),
	}
}

type mockChampionsSource struct {
	seasonsSnap *wiki52poke.ChampionsSeasonsSnapshot
	regsSnap    *wiki52poke.ChampionsRegulationsSnapshot
	itemsSnap   *wiki52poke.ChampionsItemsSnapshot

	seasonsCalls int
	regsCalls    int
	itemsCalls   int
}

func (m *mockChampionsSource) FetchSeasons(_ context.Context) (*wiki52poke.ChampionsSeasonsSnapshot, error) {
	m.seasonsCalls++
	if m.seasonsSnap == nil {
		return &wiki52poke.ChampionsSeasonsSnapshot{}, nil
	}
	return m.seasonsSnap, nil
}

func (m *mockChampionsSource) FetchRegulations(_ context.Context) (*wiki52poke.ChampionsRegulationsSnapshot, error) {
	m.regsCalls++
	if m.regsSnap == nil {
		return &wiki52poke.ChampionsRegulationsSnapshot{}, nil
	}
	return m.regsSnap, nil
}

func (m *mockChampionsSource) FetchItems(_ context.Context) (*wiki52poke.ChampionsItemsSnapshot, error) {
	m.itemsCalls++
	if m.itemsSnap == nil {
		return &wiki52poke.ChampionsItemsSnapshot{}, nil
	}
	return m.itemsSnap, nil
}

type mockChampionsRepo struct {
	seasons  []store.ChampionsSeasonModel
	regs     []store.ChampionsRegulationModel
	regPokes []store.ChampionsRegulationPokemonModel
	regItems []store.ChampionsRegulationItemModel

	pokes     []store.PokemonModel
	forms     []store.PokemonFormModel
	items     []store.ItemModel
	abilities []store.AbilityModel
	formAbs   []store.PokemonFormAbilityModel

	txCount          int
	nextRegID        int
	nextSeaID        int
	upsertedReg      []string
	upsertedSea      []string
	pokeQueryRegIDs  [][]int
	itemQueryRegIDs  [][]int
	countQueryRegIDs [][]int
}

func newMockChampionsRepo() *mockChampionsRepo {
	return &mockChampionsRepo{
		nextRegID: 100,
		nextSeaID: 200,
		pokes: []store.PokemonModel{
			{ID: 3, NameZh: "妙蛙花"},
			{ID: 6, NameZh: "喷火龙"},
			{ID: 26, NameZh: "雷丘"},
			{ID: 128, NameZh: "肯泰罗"},
		},
		forms: []store.PokemonFormModel{
			{ID: 301, PokemonID: 3, FormType: "default", NameZh: "妙蛙花", IsDefault: 1},
			{ID: 601, PokemonID: 6, FormType: "default", NameZh: "喷火龙", IsDefault: 1},
			{ID: 602, PokemonID: 6, FormType: "mega-x", NameZh: "超级喷火龙X", DisplayNameZh: strPtr("超级进化X"), IsDefault: 0},
			{ID: 2601, PokemonID: 26, FormType: "default", NameZh: "雷丘", IsDefault: 1},
			{ID: 2602, PokemonID: 26, FormType: "alola", NameZh: "雷丘（阿罗拉的样子）", DisplayNameZh: strPtr("阿罗拉的样子"), IsDefault: 0},
			{ID: 12801, PokemonID: 128, FormType: "default", NameZh: "肯泰罗", IsDefault: 1},
			{ID: 12802, PokemonID: 128, FormType: "paldea-combat", NameZh: "肯泰罗（帕底亚斗战种）", DisplayNameZh: strPtr("帕底亚斗战种"), IsDefault: 0},
		},
		items: []store.ItemModel{
			{ID: 501, NameZh: "喷火龙进化石X"},
			{ID: 502, NameZh: "气势披带"},
		},
	}
}

func (m *mockChampionsRepo) WithTx(_ context.Context, fn func(tx ChampionsSyncRepo) error) error {
	m.txCount++
	return fn(m)
}

func (m *mockChampionsRepo) FindLatestChampionsSeasonEndAt(_ context.Context) (*time.Time, error) {
	var maxT *time.Time
	for _, s := range m.seasons {
		if !s.EndAt.IsZero() && (maxT == nil || s.EndAt.After(*maxT)) {
			cp := s.EndAt
			maxT = &cp
		}
	}
	return maxT, nil
}

func (m *mockChampionsRepo) FindLatestChampionsRegulationEndAt(_ context.Context) (*time.Time, error) {
	var maxT *time.Time
	for _, r := range m.regs {
		if r.EndAt != nil && (maxT == nil || r.EndAt.After(*maxT)) {
			cp := *r.EndAt
			maxT = &cp
		}
	}
	return maxT, nil
}

func (m *mockChampionsRepo) ListChampionsSeasons(_ context.Context) ([]store.ChampionsSeasonModel, error) {
	return append([]store.ChampionsSeasonModel(nil), m.seasons...), nil
}

func (m *mockChampionsRepo) ListAllChampionsRegulations(_ context.Context) ([]store.ChampionsRegulationModel, error) {
	return append([]store.ChampionsRegulationModel(nil), m.regs...), nil
}

func (m *mockChampionsRepo) CountChampionsRegulationPokemonByRegIDs(_ context.Context, regIDs []int) (map[int]int, error) {
	m.countQueryRegIDs = append(m.countQueryRegIDs, append([]int(nil), regIDs...))
	want := make(map[int]bool, len(regIDs))
	for _, id := range regIDs {
		want[id] = true
	}
	out := make(map[int]int, len(regIDs))
	for _, r := range m.regPokes {
		if want[r.RegulationID] {
			out[r.RegulationID]++
		}
	}
	return out, nil
}

func (m *mockChampionsRepo) ListChampionsRegulationPokemonByRegIDs(_ context.Context, regIDs []int) ([]store.ChampionsRegulationPokemonModel, error) {
	m.pokeQueryRegIDs = append(m.pokeQueryRegIDs, append([]int(nil), regIDs...))
	want := make(map[int]bool, len(regIDs))
	for _, id := range regIDs {
		want[id] = true
	}
	var out []store.ChampionsRegulationPokemonModel
	for _, r := range m.regPokes {
		if want[r.RegulationID] {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *mockChampionsRepo) ListChampionsRegulationItemsByRegIDs(_ context.Context, regIDs []int) ([]store.ChampionsRegulationItemModel, error) {
	m.itemQueryRegIDs = append(m.itemQueryRegIDs, append([]int(nil), regIDs...))
	want := make(map[int]bool, len(regIDs))
	for _, id := range regIDs {
		want[id] = true
	}
	var out []store.ChampionsRegulationItemModel
	for _, r := range m.regItems {
		if want[r.RegulationID] {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *mockChampionsRepo) ListAllPokemonForResolve(_ context.Context) ([]store.PokemonModel, error) {
	return m.pokes, nil
}

func (m *mockChampionsRepo) ListAllPokemonFormsForResolve(_ context.Context) ([]store.PokemonFormModel, error) {
	return m.forms, nil
}

func (m *mockChampionsRepo) ListAllItemsForResolve(_ context.Context) ([]store.ItemModel, error) {
	return m.items, nil
}

func (m *mockChampionsRepo) ListAllAbilitiesForResolve(_ context.Context) ([]store.AbilityModel, error) {
	return m.abilities, nil
}

func (m *mockChampionsRepo) ListFormAbilitiesByFormIDs(_ context.Context, formIDs []int, _ bool) ([]store.PokemonFormAbilityModel, error) {
	want := make(map[int]bool, len(formIDs))
	for _, id := range formIDs {
		want[id] = true
	}
	var out []store.PokemonFormAbilityModel
	for _, fa := range m.formAbs {
		if want[fa.FormID] {
			out = append(out, fa)
		}
	}
	return out, nil
}

func (m *mockChampionsRepo) UpsertChampionsRegulation(_ context.Context, row *store.ChampionsRegulationModel) (int, error) {
	m.upsertedReg = append(m.upsertedReg, row.RegulationCode)
	for i := range m.regs {
		if m.regs[i].RegulationCode == row.RegulationCode {
			row.ID = m.regs[i].ID
			m.regs[i] = *row
			return row.ID, nil
		}
	}
	m.nextRegID++
	row.ID = m.nextRegID
	m.regs = append(m.regs, *row)
	return row.ID, nil
}

func (m *mockChampionsRepo) UpsertChampionsSeasons(_ context.Context, rows []store.ChampionsSeasonModel) (int, error) {
	for i := range rows {
		row := rows[i]
		m.upsertedSea = append(m.upsertedSea, row.SeasonCode)
		updated := false
		for j := range m.seasons {
			if m.seasons[j].SeasonCode == row.SeasonCode {
				row.ID = m.seasons[j].ID
				m.seasons[j] = row
				updated = true
				break
			}
		}
		if updated {
			continue
		}
		m.nextSeaID++
		row.ID = m.nextSeaID
		m.seasons = append(m.seasons, row)
	}
	return len(rows), nil
}

func (m *mockChampionsRepo) UpsertAndPruneChampionsRegulationPokemon(_ context.Context, regID int, rows []store.ChampionsRegulationPokemonModel) (int, error) {
	var kept []store.ChampionsRegulationPokemonModel
	for _, r := range m.regPokes {
		if r.RegulationID != regID {
			kept = append(kept, r)
		}
	}
	for _, r := range rows {
		r.RegulationID = regID
		kept = append(kept, r)
	}
	m.regPokes = kept
	return len(rows), nil
}

func (m *mockChampionsRepo) UpsertAndPruneChampionsRegulationItems(_ context.Context, regID int, rows []store.ChampionsRegulationItemModel) (int, error) {
	var kept []store.ChampionsRegulationItemModel
	for _, r := range m.regItems {
		if r.RegulationID != regID {
			kept = append(kept, r)
		}
	}
	for _, r := range rows {
		r.RegulationID = regID
		kept = append(kept, r)
	}
	m.regItems = kept
	return len(rows), nil
}

func TestValidateChampionsSyncScopes(t *testing.T) {
	got, err := ValidateChampionsSyncScopes("")
	if err != nil || len(got) != 3 {
		t.Fatalf("empty scopes = (%v, %v), want 3 scopes", got, err)
	}
	got, err = ValidateChampionsSyncScopes("seasons, items, seasons")
	if err != nil || len(got) != 2 || got[0] != "seasons" || got[1] != "items" {
		t.Fatalf("dedup scopes = (%v, %v)", got, err)
	}
	if _, err := ValidateChampionsSyncScopes("seasons,unknown"); err == nil {
		t.Fatal("expected error for unknown scope")
	}
}

func TestChampionsSyncWindowGating(t *testing.T) {
	repo := newMockChampionsRepo()
	regID := 1
	regName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: regID, RegulationCode: "M-D", Name: &regName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
	}
	repo.regPokes = []store.ChampionsRegulationPokemonModel{
		{ID: 1, RegulationID: regID, PokemonID: 3, FormID: 301, SortOrder: 1},
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: regID, RegulationCode: "M-D", StartAt: shanghaiTimeValue(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTimeValue(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &wiki52poke.ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []wiki52poke.ChampionsSeason{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
				{SeasonCode: "M-10", RegulationCode: "M-D", StartAt: shanghaiTime(2027, 1, 6, 10, 0, 0), EndAt: shanghaiTime(2027, 2, 3, 9, 59, 59)},
			},
		},
	}

	svc := NewChampionsSeasonSyncWithRepo(repo, src)

	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 2, 3, 30, 0) }
	summary, err := svc.Sync(context.Background(), ChampionsSeasonSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("outside-window Sync: %v", err)
	}
	if !summary.SkippedOutsideWindow || src.seasonsCalls != 0 || src.regsCalls != 0 || src.itemsCalls != 0 {
		t.Fatalf("expected skipped outside window with 0 source calls, got summary=%+v calls=(%d,%d,%d)",
			summary, src.seasonsCalls, src.regsCalls, src.itemsCalls)
	}

	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }
	summary, err = svc.Sync(context.Background(), ChampionsSeasonSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("in-window Sync: %v", err)
	}
	if summary.SkippedOutsideWindow || !summary.Changed || src.seasonsCalls != 1 || src.regsCalls != 0 || src.itemsCalls != 0 {
		t.Fatalf("expected seasons-only sync, got summary=%+v calls=(%d,%d,%d)",
			summary, src.seasonsCalls, src.regsCalls, src.itemsCalls)
	}
	if len(summary.Added) != 1 || summary.Added[0] != "M-10" {
		t.Fatalf("expected M-10 added, got %+v", summary)
	}
	if len(repo.upsertedSea) != 1 || repo.upsertedSea[0] != "M-10" {
		t.Fatalf("expected only the new season to be upserted, got %v", repo.upsertedSea)
	}

	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 4, 3, 30, 0) }
	summary, err = svc.Sync(context.Background(), ChampionsSeasonSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("post-advance Sync: %v", err)
	}
	if !summary.SkippedOutsideWindow || src.seasonsCalls != 1 {
		t.Fatalf("expected window to close after M-10 persisted, got summary=%+v calls=%d", summary, src.seasonsCalls)
	}
}

func TestChampionsRegulationSyncResolvesFormsWithoutSeasonEscalation(t *testing.T) {
	repo := newMockChampionsRepo()
	regID := 1
	regName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: regID, RegulationCode: "M-D", Name: &regName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
	}
	repo.regPokes = []store.ChampionsRegulationPokemonModel{
		{ID: 1, RegulationID: regID, PokemonID: 3, FormID: 301, SortOrder: 1},
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: regID, RegulationCode: "M-D", StartAt: shanghaiTimeValue(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTimeValue(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &wiki52poke.ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []wiki52poke.ChampionsSeason{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
				{SeasonCode: "M-10", RegulationCode: "M-E", StartAt: shanghaiTime(2027, 1, 6, 10, 0, 0), EndAt: shanghaiTime(2027, 2, 3, 9, 59, 59)},
			},
		},
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 1, 6, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 4, 7, 9, 59, 59),
					Pokemon: []wiki52poke.ChampionsPokemonEntry{
						{DexNumber: intPtr(26), MSPCode: "0026A", FormCode: "A", InferredFormType: "alola", NameZh: "雷丘（阿罗拉的样子）", SortOrder: 1},
						{DexNumber: intPtr(6), MSPCode: "0006MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "喷火龙（超级进化X）", SortOrder: 2},
						{DexNumber: intPtr(128), MSPCode: "0128", FormCode: "", InferredFormType: "paldea-combat", NameZh: "肯泰罗（帕底亚斗战种）", SortOrder: 3},
						{DexNumber: intPtr(9999), MSPCode: "9999", FormCode: "", NameZh: "未知宝可梦", SortOrder: 4},
					},
				},
			},
		},
		itemsSnap: &wiki52poke.ChampionsItemsSnapshot{
			Items: []wiki52poke.ChampionsItemEntry{
				{NameZh: "喷火龙进化石X", IsBattleItem: true, SortOrder: 1},
				{NameZh: "气势披带", IsBattleItem: true, SortOrder: 2},
				{NameZh: "对战票券", IsBattleItem: false, SortOrder: 3},
				{NameZh: "未知新道具", IsBattleItem: true, SortOrder: 4},
			},
		},
	}

	seasonSvc := NewChampionsSeasonSyncWithRepo(repo, src)
	seasonSvc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }
	seasonSummary, err := seasonSvc.Sync(context.Background(), ChampionsSeasonSyncRequest{LeadDays: 3})
	if err != nil {
		t.Fatalf("season sync: %v", err)
	}
	if src.regsCalls != 0 || src.itemsCalls != 0 {
		t.Fatalf("season sync must not fetch regulations, calls=(%d,%d)", src.regsCalls, src.itemsCalls)
	}
	if len(seasonSummary.UnresolvedSeasons) != 1 || seasonSummary.UnresolvedSeasons[0].SeasonCode != "M-10" || seasonSummary.UnresolvedSeasons[0].RegulationCode != "M-E" || seasonSummary.UnresolvedSeasons[0].Reason != "regulation_id" {
		t.Fatalf("expected unresolved season M-10/M-E, got %+v", seasonSummary.UnresolvedSeasons)
	}

	svc := NewChampionsSyncWithRepo(repo, src)
	summary, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations,items", IgnoreWindow: true})
	if err != nil {
		t.Fatalf("regulation sync: %v", err)
	}
	if src.seasonsCalls != 1 || src.regsCalls != 1 || src.itemsCalls != 1 {
		t.Fatalf("expected one explicit regulation+items fetch, calls=(%d,%d,%d)", src.seasonsCalls, src.regsCalls, src.itemsCalls)
	}
	if summary.Items == nil || summary.Items.Linked != 2 || len(summary.Items.Unmatched) != 1 || summary.Items.Unmatched[0] != "未知新道具" {
		t.Fatalf("unexpected items summary: %+v", summary.Items)
	}

	var m10 *store.ChampionsSeasonModel
	var regE *store.ChampionsRegulationModel
	for i := range repo.regs {
		if repo.regs[i].RegulationCode == "M-E" {
			regE = &repo.regs[i]
		}
	}
	for i := range repo.seasons {
		if repo.seasons[i].SeasonCode == "M-10" {
			m10 = &repo.seasons[i]
		}
	}
	if regE == nil || m10 != nil {
		t.Fatalf("expected M-10 to stay out of the database until its regulation exists, got regE=%+v m10=%+v", regE, m10)
	}
	linked, err := seasonSvc.Sync(context.Background(), ChampionsSeasonSyncRequest{IgnoreWindow: true})
	if err != nil {
		t.Fatalf("relink season sync: %v", err)
	}
	for i := range repo.seasons {
		if repo.seasons[i].SeasonCode == "M-10" {
			m10 = &repo.seasons[i]
		}
	}
	if m10 == nil || m10.RegulationID != regE.ID || len(linked.Added) != 1 || linked.Added[0] != "M-10" {
		t.Fatalf("expected rerun to insert M-10 linked to M-E, got summary=%+v m10=%+v", linked, m10)
	}

	formByPokemonID := make(map[int]int)
	regEPokeCount := 0
	for _, rp := range repo.regPokes {
		if rp.RegulationID == regE.ID {
			regEPokeCount++
			formByPokemonID[rp.PokemonID] = rp.FormID
		}
	}
	if regEPokeCount != 3 || formByPokemonID[26] != 2602 || formByPokemonID[6] != 602 || formByPokemonID[128] != 12802 {
		t.Fatalf("unexpected form resolutions (count=%d): %+v", regEPokeCount, formByPokemonID)
	}
	if len(summary.UnmatchedPokemon) != 1 || summary.UnmatchedPokemon[0] != "未知宝可梦" {
		t.Fatalf("expected unmatched pokemon recorded and skipped, got %+v", summary.UnmatchedPokemon)
	}
}

func TestChampionsSeasonSyncRecordsMissingRegulation(t *testing.T) {
	repo := newMockChampionsRepo()
	regID := 1
	regName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: regID, RegulationCode: "M-D", Name: &regName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: regID, RegulationCode: "M-D", StartAt: shanghaiTimeValue(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTimeValue(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &wiki52poke.ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []wiki52poke.ChampionsSeason{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
				{SeasonCode: "M-10", RegulationCode: "M-E", StartAt: shanghaiTime(2027, 1, 6, 10, 0, 0), EndAt: shanghaiTime(2027, 2, 3, 9, 59, 59)},
				{SeasonCode: "M-11", RegulationCode: "M-D", StartAt: shanghaiTime(2027, 2, 3, 10, 0, 0)},
			},
		},
	}

	svc := NewChampionsSeasonSyncWithRepo(repo, src)
	var logs []string
	svc.logf = func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	}

	summary, err := svc.Sync(context.Background(), ChampionsSeasonSyncRequest{IgnoreWindow: true})
	if err != nil {
		t.Fatalf("season sync: %v", err)
	}
	if src.regsCalls != 0 || src.itemsCalls != 0 {
		t.Fatalf("season sync must not fetch regulations or items, calls=(%d,%d)", src.regsCalls, src.itemsCalls)
	}
	if len(summary.UnresolvedSeasons) != 2 ||
		summary.UnresolvedSeasons[0].SeasonCode != "M-10" || summary.UnresolvedSeasons[0].Reason != "regulation_id" ||
		summary.UnresolvedSeasons[1].SeasonCode != "M-11" || summary.UnresolvedSeasons[1].Reason != "end_at" {
		t.Fatalf("expected unresolved seasons M-10 and M-11, got %+v", summary.UnresolvedSeasons)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "Skipped seasons not written") {
		t.Fatalf("expected unresolved regulation log, got %v", logs)
	}
}

func TestChampionsSyncSkipsUnchangedAndGuardsShrink(t *testing.T) {
	repo := newMockChampionsRepo()
	regID := 1
	regName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: regID, RegulationCode: "M-D", Name: &regName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
	}
	for i := 1; i <= 25; i++ {
		repo.regPokes = append(repo.regPokes, store.ChampionsRegulationPokemonModel{
			ID:           i,
			RegulationID: regID,
			PokemonID:    i,
			FormID:       i*100 + 1,
			SortOrder:    i,
		})
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: regID, RegulationCode: "M-D", StartAt: shanghaiTimeValue(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTimeValue(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &wiki52poke.ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []wiki52poke.ChampionsSeason{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
			},
		},
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon: []wiki52poke.ChampionsPokemonEntry{
						{DexNumber: intPtr(3), MSPCode: "0003", NameZh: "妙蛙花", SortOrder: 1},
					},
				},
			},
		},
	}

	seasonSvc := NewChampionsSeasonSyncWithRepo(repo, src)
	summary, err := seasonSvc.Sync(context.Background(), ChampionsSeasonSyncRequest{IgnoreWindow: true})
	if err != nil {
		t.Fatalf("unchanged Sync: %v", err)
	}
	if !summary.SkippedUnchanged || repo.txCount != 0 {
		t.Fatalf("expected skippedUnchanged with 0 tx, got summary=%+v txCount=%d", summary, repo.txCount)
	}

	svc := NewChampionsSyncWithRepo(repo, src)
	_, err = svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true})
	if err == nil || !strings.Contains(err.Error(), "shrink guard") || repo.txCount != 0 {
		t.Fatalf("expected shrink guard error and 0 tx, got err=%v txCount=%d", err, repo.txCount)
	}

	regSummary, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true, AllowShrink: true})
	if err != nil || !regSummary.Changed || repo.txCount != 1 {
		t.Fatalf("expected allowShrink write to succeed, got summary=%+v err=%v txCount=%d", regSummary, err, repo.txCount)
	}
}

func TestChampionsSyncScopedDBQueries(t *testing.T) {
	repo := newMockChampionsRepo()
	oldName := "赛制M-A"
	curName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: 2, RegulationCode: "M-D", Name: &curName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
		{ID: 1, RegulationCode: "M-A", Name: &oldName, StartAt: shanghaiTime(2026, 3, 1, 10, 0, 0), EndAt: shanghaiTime(2026, 6, 1, 9, 59, 59)},
	}
	repo.regPokes = []store.ChampionsRegulationPokemonModel{
		{ID: 1, RegulationID: 1, PokemonID: 3, FormID: 301, SortOrder: 1},
		{ID: 2, RegulationID: 2, PokemonID: 6, FormID: 601, SortOrder: 1},
	}
	repo.regItems = []store.ChampionsRegulationItemModel{
		{ID: 1, RegulationID: 1, ItemID: 501, SortOrder: 1},
		{ID: 2, RegulationID: 2, ItemID: 501, SortOrder: 1},
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: 2, RegulationCode: "M-D", StartAt: shanghaiTimeValue(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTimeValue(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &wiki52poke.ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []wiki52poke.ChampionsSeason{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
			},
		},
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon: []wiki52poke.ChampionsPokemonEntry{
						{DexNumber: intPtr(6), MSPCode: "0006", NameZh: "喷火龙", SortOrder: 1},
					},
				},
			},
		},
		itemsSnap: &wiki52poke.ChampionsItemsSnapshot{
			Items: []wiki52poke.ChampionsItemEntry{
				{NameZh: "喷火龙进化石X", IsBattleItem: true, SortOrder: 1},
				{NameZh: "气势披带", IsBattleItem: true, SortOrder: 2},
			},
		},
	}

	seasonSvc := NewChampionsSeasonSyncWithRepo(repo, src)
	seasonSvc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }
	if _, err := seasonSvc.Sync(context.Background(), ChampionsSeasonSyncRequest{LeadDays: 3}); err != nil {
		t.Fatalf("seasons window Sync: %v", err)
	}
	if len(repo.countQueryRegIDs) != 0 || len(repo.pokeQueryRegIDs) != 0 || len(repo.itemQueryRegIDs) != 0 {
		t.Fatalf("expected no regulation pool queries during season sync, got count=%v poke=%v item=%v",
			repo.countQueryRegIDs, repo.pokeQueryRegIDs, repo.itemQueryRegIDs)
	}

	svc := NewChampionsSyncWithRepo(repo, src)
	if _, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true}); err != nil {
		t.Fatalf("regulations Sync: %v", err)
	}
	if len(repo.pokeQueryRegIDs) != 1 || len(repo.pokeQueryRegIDs[0]) != 1 || repo.pokeQueryRegIDs[0][0] != 2 {
		t.Fatalf("expected scoped pokemon query for regID=[2], got %v", repo.pokeQueryRegIDs)
	}

	if _, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "items", IgnoreWindow: true}); err != nil {
		t.Fatalf("items Sync: %v", err)
	}
	if len(repo.itemQueryRegIDs) != 1 || len(repo.itemQueryRegIDs[0]) != 1 || repo.itemQueryRegIDs[0][0] != 2 {
		t.Fatalf("expected scoped items query for active regID=[2], got %v", repo.itemQueryRegIDs)
	}
	var reg1Items, reg2Items int
	for _, it := range repo.regItems {
		if it.RegulationID == 1 {
			reg1Items++
		} else if it.RegulationID == 2 {
			reg2Items++
		}
	}
	if reg1Items != 1 || reg2Items != 2 {
		t.Fatalf("expected archived reg 1 untouched (1 item) and active reg 2 updated (2 items), got reg1=%d reg2=%d", reg1Items, reg2Items)
	}
}

func TestChampionsSyncEmptyResolvedPoolDoesNotReportChanged(t *testing.T) {
	repo := newMockChampionsRepo()
	regName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: 2, RegulationCode: "M-D", Name: &regName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
	}
	repo.regPokes = []store.ChampionsRegulationPokemonModel{
		{ID: 1, RegulationID: 2, PokemonID: 6, FormID: 601, SortOrder: 1},
	}
	repo.regItems = []store.ChampionsRegulationItemModel{
		{ID: 1, RegulationID: 2, ItemID: 501, SortOrder: 1},
	}

	src := &mockChampionsSource{
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon:        []wiki52poke.ChampionsPokemonEntry{{NameZh: "未知宝可梦XYZ", SortOrder: 1}},
				},
			},
		},
		itemsSnap: &wiki52poke.ChampionsItemsSnapshot{
			Items: []wiki52poke.ChampionsItemEntry{
				{NameZh: "非对战道具", IsBattleItem: false, SortOrder: 1},
			},
		},
	}

	svc := NewChampionsSyncWithRepo(repo, src)
	summary, err := svc.Sync(context.Background(), ChampionsSyncRequest{
		Scopes:       "regulations,items",
		IgnoreWindow: true,
	})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if summary.Changed || !summary.SkippedUnchanged || repo.txCount != 0 {
		t.Fatalf("expected Changed=false, SkippedUnchanged=true, txCount=0; got summary=%+v txCount=%d", summary, repo.txCount)
	}
	if len(repo.regPokes) != 1 || len(repo.regItems) != 1 {
		t.Fatalf("expected existing pools untouched, got pokes=%d items=%d", len(repo.regPokes), len(repo.regItems))
	}
}

func TestChampionsSyncMissingAlternateFormDoesNotFallbackToDefault(t *testing.T) {
	repo := newMockChampionsRepo()
	src := &mockChampionsSource{
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 1, 6, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 4, 7, 9, 59, 59),
					Pokemon: []wiki52poke.ChampionsPokemonEntry{
						{DexNumber: intPtr(26), MSPCode: "0026", FormCode: "", NameZh: "雷丘", SortOrder: 1},
						{DexNumber: intPtr(26), MSPCode: "0026A", FormCode: "A", NameZh: "雷丘", SortOrder: 2},
						{DexNumber: intPtr(26), MSPCode: "0026MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "雷丘（超级进化X）", SortOrder: 3},
						{DexNumber: intPtr(6), MSPCode: "0006", FormCode: "", InferredFormType: "mega-z", NameZh: "喷火龙（超级进化Z）", SortOrder: 4},
					},
				},
			},
		},
	}

	svc := NewChampionsSyncWithRepo(repo, src)
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 10, 12, 0, 0) }
	summary, err := svc.Sync(context.Background(), ChampionsSyncRequest{
		Scopes:       "regulations",
		IgnoreWindow: true,
	})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	gotForms := make(map[int]bool)
	for _, rp := range repo.regPokes {
		gotForms[rp.FormID] = true
	}
	if len(gotForms) != 2 || !gotForms[2601] || !gotForms[2602] {
		t.Fatalf("expected only default Raichu (2601) and Alolan Raichu (2602) linked, got %+v", gotForms)
	}
	wantUnmatched := map[string]bool{
		"雷丘（超级进化X） (form=MX)": true,
		"喷火龙（超级进化Z）":          true,
	}
	if len(summary.UnmatchedPokemon) != len(wantUnmatched) {
		t.Fatalf("expected %d unmatched forms, got %v", len(wantUnmatched), summary.UnmatchedPokemon)
	}
	for _, u := range summary.UnmatchedPokemon {
		if !wantUnmatched[u] {
			t.Fatalf("unexpected unmatched entry %q in %v", u, summary.UnmatchedPokemon)
		}
	}
}

func TestChampionsSyncCombinedRegsAndItemsProtectsArchivedRegulations(t *testing.T) {
	repo := newMockChampionsRepo()
	oldName := "赛制M-A"
	curName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: 1, RegulationCode: "M-A", Name: &oldName, StartAt: shanghaiTime(2026, 3, 1, 10, 0, 0), EndAt: shanghaiTime(2026, 6, 1, 9, 59, 59)},
		{ID: 2, RegulationCode: "M-D", Name: &curName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
	}
	repo.regPokes = []store.ChampionsRegulationPokemonModel{
		{ID: 1, RegulationID: 1, PokemonID: 3, FormID: 301, SortOrder: 1},
		{ID: 2, RegulationID: 2, PokemonID: 6, FormID: 601, SortOrder: 1},
	}
	repo.regItems = []store.ChampionsRegulationItemModel{
		{ID: 1, RegulationID: 1, ItemID: 501, SortOrder: 1},
		{ID: 2, RegulationID: 2, ItemID: 501, SortOrder: 1},
	}

	src := &mockChampionsSource{
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-A",
					Name:           "赛制M-A",
					StartAt:        shanghaiTime(2026, 3, 1, 10, 0, 0),
					EndAt:          shanghaiTime(2026, 6, 1, 9, 59, 59),
					Pokemon:        []wiki52poke.ChampionsPokemonEntry{{DexNumber: intPtr(3), MSPCode: "0003", NameZh: "妙蛙花", SortOrder: 1}},
				},
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon:        []wiki52poke.ChampionsPokemonEntry{{DexNumber: intPtr(6), MSPCode: "0006", NameZh: "喷火龙", SortOrder: 1}},
				},
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 3, 3, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 6, 1, 9, 59, 59),
					Pokemon:        []wiki52poke.ChampionsPokemonEntry{{DexNumber: intPtr(26), MSPCode: "0026", NameZh: "雷丘", SortOrder: 1}},
				},
			},
		},
		itemsSnap: &wiki52poke.ChampionsItemsSnapshot{
			Items: []wiki52poke.ChampionsItemEntry{
				{NameZh: "喷火龙进化石X", IsBattleItem: true, SortOrder: 1},
				{NameZh: "气势披带", IsBattleItem: true, SortOrder: 2},
			},
		},
	}

	svc := NewChampionsSyncWithRepo(repo, src)
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }
	if _, err := svc.Sync(context.Background(), ChampionsSyncRequest{
		Scopes:       "regulations,items",
		IgnoreWindow: true,
	}); err != nil {
		t.Fatalf("combined sync failed: %v", err)
	}

	if len(repo.itemQueryRegIDs) != 1 || len(repo.itemQueryRegIDs[0]) != 1 || repo.itemQueryRegIDs[0][0] != 2 {
		t.Fatalf("expected item query only for active existing reg [2], got %v", repo.itemQueryRegIDs)
	}

	var regEID int
	for _, r := range repo.regs {
		if r.RegulationCode == "M-E" {
			regEID = r.ID
		}
	}
	if regEID == 0 {
		t.Fatalf("expected M-E created")
	}

	counts := map[int]int{}
	for _, it := range repo.regItems {
		counts[it.RegulationID]++
	}
	if counts[1] != 1 || counts[2] != 2 || counts[regEID] != 2 {
		t.Fatalf("expected archived M-A=1 item (untouched), active M-D=2, new M-E=2; got %+v", counts)
	}

	repo.itemQueryRegIDs = nil
	src.itemsSnap.Items = []wiki52poke.ChampionsItemEntry{{NameZh: "喷火龙进化石X", IsBattleItem: true, SortOrder: 1}}
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 8, 1, 0, 0, 0) }
	if _, err := svc.Sync(context.Background(), ChampionsSyncRequest{
		Scopes:       "regulations,items",
		IgnoreWindow: true,
		AllowShrink:  true,
	}); err != nil {
		t.Fatalf("off-season combined sync failed: %v", err)
	}
	if len(repo.itemQueryRegIDs) != 1 || len(repo.itemQueryRegIDs[0]) != 1 || repo.itemQueryRegIDs[0][0] != regEID {
		t.Fatalf("expected off-season item query only for latest reg [%d], got %v", regEID, repo.itemQueryRegIDs)
	}
	counts = map[int]int{}
	for _, it := range repo.regItems {
		counts[it.RegulationID]++
	}
	if counts[1] != 1 || counts[2] != 2 || counts[regEID] != 1 {
		t.Fatalf("expected off-season update only on latest M-E (1), preserving M-A (1) and M-D (2); got %+v", counts)
	}
}

func TestChampionsBackfillPlanAndCalcDataGaps(t *testing.T) {
	repo := newMockChampionsRepo()
	abID := 1
	repo.abilities = []store.AbilityModel{
		{ID: 1, NameZh: "猛火", NameEn: strPtr("Blaze")},
		{ID: 2, NameZh: "未填英文名特性"},
	}
	repo.formAbs = []store.PokemonFormAbilityModel{
		{FormID: 301, AbilityID: &abID, AbilityNameZh: "猛火", Slot: 1},
		{FormID: 2601, AbilityID: &abID, AbilityNameZh: "猛火", Slot: 1},
	}

	src := &mockChampionsSource{
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 1, 6, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 4, 7, 9, 59, 59),
					Pokemon: []wiki52poke.ChampionsPokemonEntry{
						{DexNumber: intPtr(6), MSPCode: "0006MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "喷火龙（超级进化X）", SortOrder: 1},
						{DexNumber: intPtr(26), MSPCode: "0026MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "雷丘（超级进化X）", SortOrder: 2},
					},
				},
			},
		},
		itemsSnap: &wiki52poke.ChampionsItemsSnapshot{
			Items: []wiki52poke.ChampionsItemEntry{
				{NameZh: "气势披带", IsBattleItem: true, SortOrder: 1},
				{NameZh: "雷丘进化石Ｘ", IsBattleItem: true, SortOrder: 2},
			},
		},
	}

	svc := NewChampionsSyncWithRepo(repo, src)
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 10, 12, 0, 0) }
	plan, err := svc.InspectBackfillPlan(context.Background(), ChampionsSyncRequest{IgnoreWindow: true})
	if err != nil {
		t.Fatalf("InspectBackfillPlan: %v", err)
	}
	if !plan.HasWork() {
		t.Fatalf("expected plan.HasWork()=true, got %+v", plan)
	}
	if len(plan.MissingItems) != 1 || plan.MissingItems[0] != "雷丘进化石Ｘ" {
		t.Fatalf("expected missing item 雷丘进化石Ｘ, got %v", plan.MissingItems)
	}
	if len(plan.RefreshPokemonDex) != 2 || plan.RefreshPokemonDex[0] != 6 || plan.RefreshPokemonDex[1] != 26 {
		t.Fatalf("expected RefreshPokemonDex=[6,26], got %v", plan.RefreshPokemonDex)
	}
	if len(plan.AbilitylessFormIDs) != 1 || plan.AbilitylessFormIDs[0] != 602 {
		t.Fatalf("expected AbilitylessFormIDs=[602], got %v", plan.AbilitylessFormIDs)
	}

	if _, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations,items", IgnoreWindow: true}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	gaps, err := svc.InspectCalcDataGaps(context.Background(), []string{"M-E"})
	if err != nil || gaps == nil {
		t.Fatalf("expected non-nil calc data gaps, got gaps=%+v err=%v", gaps, err)
	}
	if len(gaps.FormsMissingAbilities) != 1 || gaps.FormsMissingAbilities[0] != "超级喷火龙X" {
		t.Fatalf("expected FormsMissingAbilities=[超级喷火龙X], got %+v", gaps)
	}
	if len(gaps.FormsMissingNameEn) != 1 || len(gaps.ItemsMissingNameEn) != 1 {
		t.Fatalf("expected missing name_en reported for form and item, got %+v", gaps)
	}
}

func TestChampionsSyncRegionalSubformDoesNotMisbind(t *testing.T) {
	repo := newMockChampionsRepo()
	// Add Darmanitan with only plain Galarian form (missing galar-zen) and a second species
	// with only galar-zen (missing plain galar) plus legacy-typed Alolan Raichu variant check.
	repo.pokes = append(repo.pokes,
		store.PokemonModel{ID: 555, NameZh: "达摩狒狒"},
		store.PokemonModel{ID: 556, NameZh: "测试伽勒尔"},
	)
	repo.forms = append(repo.forms,
		store.PokemonFormModel{ID: 55501, PokemonID: 555, FormType: "default", NameZh: "达摩狒狒", IsDefault: 1},
		store.PokemonFormModel{ID: 55502, PokemonID: 555, FormType: "galar", NameZh: "达摩狒狒（伽勒尔的样子）", DisplayNameZh: strPtr("伽勒尔的样子"), IsDefault: 0},
		store.PokemonFormModel{ID: 55601, PokemonID: 556, FormType: "default", NameZh: "测试伽勒尔", IsDefault: 1},
		store.PokemonFormModel{ID: 55602, PokemonID: 556, FormType: "galar-zen", NameZh: "测试伽勒尔（伽勒尔达摩模式）", DisplayNameZh: strPtr("伽勒尔达摩模式"), IsDefault: 0},
	)

	resolver := buildChampionsSyncResolver(repo.pokes, repo.forms, repo.items)

	// 1. Tauros DB only has paldea-combat (12802): missing paldea-blaze must NOT mis-bind to 12802.
	if got := resolver.LookupFormID(intPtr(128), "肯泰罗（帕底亚火炽种）", "PB", "paldea-blaze"); got != nil {
		t.Fatalf("missing paldea-blaze mis-bound to form %d", *got)
	}
	if got := resolver.LookupFormID(intPtr(128), "肯泰罗（帕底亚火炽种）", "", ""); got != nil {
		t.Fatalf("missing paldea-blaze (inferred from label) mis-bound to form %d", *got)
	}
	if got := resolver.LookupFormID(intPtr(128), "肯泰罗（帕底亚斗战种）", "PC", "paldea-combat"); got == nil || *got != 12802 {
		t.Fatalf("existing paldea-combat should resolve to 12802, got %v", got)
	}

	// 2. Darmanitan DB only has galar (55502): missing galar-zen must NOT mis-bind to 55502.
	if got := resolver.LookupFormID(intPtr(555), "达摩狒狒（伽勒尔达摩模式）", "GZ", "galar-zen"); got != nil {
		t.Fatalf("missing galar-zen mis-bound to form %d", *got)
	}
	if got := resolver.LookupFormID(intPtr(555), "达摩狒狒（伽勒尔达摩模式）", "", ""); got != nil {
		t.Fatalf("missing galar-zen (inferred from label) mis-bound to form %d", *got)
	}

	// 3. Reverse case: DB only has galar-zen (55602): missing plain galar must NOT mis-bind to 55602.
	if got := resolver.LookupFormID(intPtr(556), "测试伽勒尔（伽勒尔的样子）", "G", "galar"); got != nil {
		t.Fatalf("missing plain galar mis-bound to galar-zen form %d", *got)
	}

	// 4. Verify InspectBackfillPlan picks up missing regional subforms for pokemon-sync backfill.
	src := &mockChampionsSource{
		regsSnap: &wiki52poke.ChampionsRegulationsSnapshot{
			Regulations: []wiki52poke.ChampionsRegulation{
				{
					RegulationCode: "M-F",
					Name:           "赛制M-F",
					StartAt:        shanghaiTime(2027, 4, 1, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 7, 1, 9, 59, 59),
					Pokemon: []wiki52poke.ChampionsPokemonEntry{
						{DexNumber: intPtr(128), MSPCode: "0128PB", FormCode: "PB", InferredFormType: "paldea-blaze", NameZh: "肯泰罗（帕底亚火炽种）", SortOrder: 1},
						{DexNumber: intPtr(555), MSPCode: "0555GZ", FormCode: "GZ", InferredFormType: "galar-zen", NameZh: "达摩狒狒（伽勒尔达摩模式）", SortOrder: 2},
					},
				},
			},
		},
	}
	svc := NewChampionsSyncWithRepo(repo, src)
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 4, 2, 12, 0, 0) }
	plan, err := svc.InspectBackfillPlan(context.Background(), ChampionsSyncRequest{IgnoreWindow: true})
	if err != nil {
		t.Fatalf("InspectBackfillPlan: %v", err)
	}
	if len(plan.RefreshPokemonDex) != 2 || plan.RefreshPokemonDex[0] != 128 || plan.RefreshPokemonDex[1] != 555 {
		t.Fatalf("expected missing regional subforms to schedule backfill for [128, 555], got %v", plan.RefreshPokemonDex)
	}
}
