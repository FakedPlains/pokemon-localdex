package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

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

func testSeasonMeta() ChampionsPageMeta {
	return ChampionsPageMeta{
		URL:       "https://wiki.52poke.com/wiki/seasons",
		Title:     "赛季（Champions）",
		FetchedAt: shanghaiTime(2026, 12, 1, 4, 0, 0),
	}
}

type mockChampionsSource struct {
	seasonsSnap *ChampionsSeasonsSnapshot
	regsSnap    *ChampionsRegulationsSnapshot
	itemsSnap   *ChampionsItemsSnapshot

	seasonsCalls int
	regsCalls    int
	itemsCalls   int
}

func (m *mockChampionsSource) FetchSeasons(_ context.Context) (*ChampionsSeasonsSnapshot, error) {
	m.seasonsCalls++
	if m.seasonsSnap == nil {
		return &ChampionsSeasonsSnapshot{}, nil
	}
	return m.seasonsSnap, nil
}

func (m *mockChampionsSource) FetchRegulations(_ context.Context) (*ChampionsRegulationsSnapshot, error) {
	m.regsCalls++
	if m.regsSnap == nil {
		return &ChampionsRegulationsSnapshot{}, nil
	}
	return m.regsSnap, nil
}

func (m *mockChampionsSource) FetchItems(_ context.Context) (*ChampionsItemsSnapshot, error) {
	m.itemsCalls++
	if m.itemsSnap == nil {
		return &ChampionsItemsSnapshot{}, nil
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

func TestFormatChampionsPeriodText(t *testing.T) {
	got := FormatChampionsPeriodText(
		shanghaiTime(2026, 12, 2, 10, 0, 0),
		shanghaiTime(2027, 1, 6, 9, 59, 59),
	)
	if want := "2026年12月2日～2027年1月6日9:59"; got != want {
		t.Fatalf("FormatChampionsPeriodText = %q, want %q", got, want)
	}

	openEnded := FormatChampionsPeriodText(shanghaiTime(2027, 1, 6, 10, 0, 0), nil)
	if want := "2027年1月6日～"; openEnded != want {
		t.Fatalf("openEnded = %q, want %q", openEnded, want)
	}

	if empty := FormatChampionsPeriodText(nil, nil); empty != "" {
		t.Fatalf("empty = %q, want empty", empty)
	}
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
		seasonsSnap: &ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []ChampionsSeasonInput{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
				{SeasonCode: "M-10", RegulationCode: "M-D", StartAt: shanghaiTime(2027, 1, 6, 10, 0, 0), EndAt: shanghaiTime(2027, 2, 3, 9, 59, 59)},
			},
		},
	}

	svc := NewChampionsSeasonSyncWithRepo(repo, src)

	// 4 days before M-9 end_at (2027-01-02 03:30) -> outside window, zero remote calls
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 2, 3, 30, 0) }
	summary, err := svc.Sync(context.Background(), ChampionsSeasonSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("outside-window Sync: %v", err)
	}
	if !summary.SkippedOutsideWindow || src.seasonsCalls != 0 || src.regsCalls != 0 || src.itemsCalls != 0 {
		t.Fatalf("expected skipped outside window with 0 source calls, got summary=%+v calls=(%d,%d,%d)",
			summary, src.seasonsCalls, src.regsCalls, src.itemsCalls)
	}

	// Exactly 3 days before M-9 end_at at 03:30 (2027-01-03 03:30) -> seasons due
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

	// Next day (2027-01-04 03:30) -> latest season end_at has advanced to 2027-02-03, so back outside window!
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

	// M-10 references brand-new regulation M-E even though latestRegEnd is still 2 months away
	src := &mockChampionsSource{
		seasonsSnap: &ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []ChampionsSeasonInput{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
				{SeasonCode: "M-10", RegulationCode: "M-E", StartAt: shanghaiTime(2027, 1, 6, 10, 0, 0), EndAt: shanghaiTime(2027, 2, 3, 9, 59, 59)},
			},
		},
		regsSnap: &ChampionsRegulationsSnapshot{
			Regulations: []ChampionsRegulationInput{
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 1, 6, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 4, 7, 9, 59, 59),
					Pokemon: []ChampionsPokemonInput{
						{DexNumber: intPtr(26), MSPCode: "0026A", FormCode: "A", InferredFormType: "alola", NameZh: "雷丘（阿罗拉的样子）", SortOrder: 1},
						{DexNumber: intPtr(6), MSPCode: "0006MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "喷火龙（超级进化X）", SortOrder: 2},
						{DexNumber: intPtr(128), MSPCode: "0128", FormCode: "", InferredFormType: "paldea-combat", NameZh: "肯泰罗（帕底亚斗战种）", SortOrder: 3},
						{DexNumber: intPtr(9999), MSPCode: "9999", FormCode: "", NameZh: "未知宝可梦", SortOrder: 4},
					},
				},
			},
		},
		itemsSnap: &ChampionsItemsSnapshot{
			Items: []ChampionsItemInput{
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
	if len(seasonSummary.Added) != 0 || len(repo.upsertedSea) != 0 {
		t.Fatalf("expected unresolved season to stay out of the database, added=%v upserted=%v", seasonSummary.Added, repo.upsertedSea)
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

	// Verify M-10 is linked to newly created M-E regulation ID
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

	// Verify form resolution accuracy (alola, mega-x, paldea-combat) & unmatched pokemon skipped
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
		seasonsSnap: &ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []ChampionsSeasonInput{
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
	if len(summary.Added) != 0 || len(repo.upsertedSea) != 0 {
		t.Fatalf("expected unresolved season to stay out of the database, added=%v upserted=%v", summary.Added, repo.upsertedSea)
	}

	for i := range repo.seasons {
		if repo.seasons[i].SeasonCode == "M-10" || repo.seasons[i].SeasonCode == "M-11" {
			t.Fatalf("expected %s not inserted, got %+v", repo.seasons[i].SeasonCode, repo.seasons[i])
		}
	}
	joinedLogs := strings.Join(logs, "\n")
	if !strings.Contains(joinedLogs, "Skipped seasons not written") {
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

	// 1. Exact same season -> skippedUnchanged=true, txCount=0
	src := &mockChampionsSource{
		seasonsSnap: &ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []ChampionsSeasonInput{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
			},
		},
		regsSnap: &ChampionsRegulationsSnapshot{
			Regulations: []ChampionsRegulationInput{
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon: []ChampionsPokemonInput{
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
	// 2. Shrink from 25 -> 1 pokemon blocked by default shrink guard
	_, err = svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true})
	if err == nil || !strings.Contains(err.Error(), "shrink guard") || repo.txCount != 0 {
		t.Fatalf("expected shrink guard error and 0 tx, got err=%v txCount=%d", err, repo.txCount)
	}

	// 3. Explicit allowShrink=true permits write
	regSummary, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true, AllowShrink: true})
	if err != nil || !regSummary.Changed || repo.txCount != 1 {
		t.Fatalf("expected allowShrink write to succeed, got summary=%+v err=%v txCount=%d", regSummary, err, repo.txCount)
	}
}

func TestChampionsSyncScopedDBQueries(t *testing.T) {
	repo := newMockChampionsRepo()
	oldName := "赛制M-A"
	curName := "赛制M-D"
	// reg 1 is archived (ended in 2026-06), reg 2 is active (ends in 2027-03)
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
	reg2ID := 2
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: reg2ID, RegulationCode: "M-D", StartAt: shanghaiTimeValue(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTimeValue(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &ChampionsSeasonsSnapshot{
			Meta: testSeasonMeta(),
			Seasons: []ChampionsSeasonInput{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
			},
		},
		regsSnap: &ChampionsRegulationsSnapshot{
			Regulations: []ChampionsRegulationInput{
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon: []ChampionsPokemonInput{
						{DexNumber: intPtr(6), MSPCode: "0006", NameZh: "喷火龙", SortOrder: 1},
					},
				},
			},
		},
		itemsSnap: &ChampionsItemsSnapshot{
			Items: []ChampionsItemInput{
				{NameZh: "喷火龙进化石X", IsBattleItem: true, SortOrder: 1},
				{NameZh: "气势披带", IsBattleItem: true, SortOrder: 2},
			},
		},
	}

	seasonSvc := NewChampionsSeasonSyncWithRepo(repo, src)
	seasonSvc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }

	// 1. Season sync only reads regulation codes for linking. It does not count or load pools.
	if _, err := seasonSvc.Sync(context.Background(), ChampionsSeasonSyncRequest{LeadDays: 3}); err != nil {
		t.Fatalf("seasons window Sync: %v", err)
	}
	if len(repo.countQueryRegIDs) != 0 || len(repo.pokeQueryRegIDs) != 0 || len(repo.itemQueryRegIDs) != 0 {
		t.Fatalf("expected no regulation pool queries during season sync, got count=%v poke=%v item=%v",
			repo.countQueryRegIDs, repo.pokeQueryRegIDs, repo.itemQueryRegIDs)
	}

	svc := NewChampionsSyncWithRepo(repo, src)

	// 2. Regulations sync only queries pokemon for fetched regulation M-D (ID=2), never archived M-A (ID=1)
	if _, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true}); err != nil {
		t.Fatalf("regulations Sync: %v", err)
	}
	if len(repo.pokeQueryRegIDs) != 1 || len(repo.pokeQueryRegIDs[0]) != 1 || repo.pokeQueryRegIDs[0][0] != 2 {
		t.Fatalf("expected scoped pokemon query for regID=[2], got %v", repo.pokeQueryRegIDs)
	}

	// 3. Items-only sync queries & updates only active regulation (ID=2), leaving archived M-A (ID=1) untouched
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

	// Upstream parses entries that do not resolve to any DB rows (0 linked pokemon, 0 linked battle items).
	// Because UpsertAndPrune intentionally preserves existing pools on empty input, summary.Changed must stay false.
	src := &mockChampionsSource{
		regsSnap: &ChampionsRegulationsSnapshot{
			Regulations: []ChampionsRegulationInput{
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon:        []ChampionsPokemonInput{{NameZh: "未知宝可梦XYZ", SortOrder: 1}},
				},
			},
		},
		itemsSnap: &ChampionsItemsSnapshot{
			Items: []ChampionsItemInput{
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
		regsSnap: &ChampionsRegulationsSnapshot{
			Regulations: []ChampionsRegulationInput{
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 1, 6, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 4, 7, 9, 59, 59),
					Pokemon: []ChampionsPokemonInput{
						{DexNumber: intPtr(26), MSPCode: "0026", FormCode: "", NameZh: "雷丘", SortOrder: 1},
						// MSP backfill format: bare species name with explicit FormCode="A" must match Alola (2602), not default (2601).
						{DexNumber: intPtr(26), MSPCode: "0026A", FormCode: "A", NameZh: "雷丘", SortOrder: 2},
						// Missing Mega Raichu X must NOT collapse into default Raichu (2601).
						{DexNumber: intPtr(26), MSPCode: "0026MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "雷丘（超级进化X）", SortOrder: 3},
						// Missing alternate form without FormCode must NOT collapse into default Charizard (601) or Mega-X (602).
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
		regsSnap: &ChampionsRegulationsSnapshot{
			Regulations: []ChampionsRegulationInput{
				{
					RegulationCode: "M-A",
					Name:           "赛制M-A",
					StartAt:        shanghaiTime(2026, 3, 1, 10, 0, 0),
					EndAt:          shanghaiTime(2026, 6, 1, 9, 59, 59),
					Pokemon:        []ChampionsPokemonInput{{DexNumber: intPtr(3), MSPCode: "0003", NameZh: "妙蛙花", SortOrder: 1}},
				},
				{
					RegulationCode: "M-D",
					Name:           "赛制M-D",
					StartAt:        shanghaiTime(2026, 12, 2, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 3, 3, 9, 59, 59),
					Pokemon:        []ChampionsPokemonInput{{DexNumber: intPtr(6), MSPCode: "0006", NameZh: "喷火龙", SortOrder: 1}},
				},
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 3, 3, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 6, 1, 9, 59, 59),
					Pokemon:        []ChampionsPokemonInput{{DexNumber: intPtr(26), MSPCode: "0026", NameZh: "雷丘", SortOrder: 1}},
				},
			},
		},
		itemsSnap: &ChampionsItemsSnapshot{
			Items: []ChampionsItemInput{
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

	// Only existing active regulation M-D (ID=2) should be queried for existing items; archived M-A (ID=1) must be skipped.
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

	// Off-season fallback: when all fetched regulations have ended, only the single latest regulation (M-E) receives items.
	repo.itemQueryRegIDs = nil
	src.itemsSnap.Items = []ChampionsItemInput{{NameZh: "喷火龙进化石X", IsBattleItem: true, SortOrder: 1}}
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
	// Give default forms abilities, but leave Charizard Mega-X (602) without abilities (simulating Z-A Mega).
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
		regsSnap: &ChampionsRegulationsSnapshot{
			Regulations: []ChampionsRegulationInput{
				{
					RegulationCode: "M-E",
					Name:           "赛制M-E",
					StartAt:        shanghaiTime(2027, 1, 6, 10, 0, 0),
					EndAt:          shanghaiTime(2027, 4, 7, 9, 59, 59),
					Pokemon: []ChampionsPokemonInput{
						{DexNumber: intPtr(6), MSPCode: "0006MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "喷火龙（超级进化X）", SortOrder: 1},
						{DexNumber: intPtr(26), MSPCode: "0026MX", FormCode: "MX", InferredFormType: "mega-x", NameZh: "雷丘（超级进化X）", SortOrder: 2},
					},
				},
			},
		},
		itemsSnap: &ChampionsItemsSnapshot{
			Items: []ChampionsItemInput{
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
	// Dex 6 (abilityless Mega-X 602) and Dex 26 (missing Mega Raichu X form) must both be scheduled for refresh.
	if len(plan.RefreshPokemonDex) != 2 || plan.RefreshPokemonDex[0] != 6 || plan.RefreshPokemonDex[1] != 26 {
		t.Fatalf("expected RefreshPokemonDex=[6,26], got %v", plan.RefreshPokemonDex)
	}
	if len(plan.AbilitylessFormIDs) != 1 || plan.AbilitylessFormIDs[0] != 602 {
		t.Fatalf("expected AbilitylessFormIDs=[602], got %v", plan.AbilitylessFormIDs)
	}

	// Persist regulation M-E and inspect calc data gaps (forms/items missing name_en and form 602 missing ability).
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
