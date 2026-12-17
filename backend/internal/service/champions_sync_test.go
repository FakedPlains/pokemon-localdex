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

	pokes []store.PokemonModel
	forms []store.PokemonFormModel
	items []store.ItemModel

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
		if s.EndAt != nil && (maxT == nil || s.EndAt.After(*maxT)) {
			cp := *s.EndAt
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

func (m *mockChampionsRepo) UpsertChampionsSeason(_ context.Context, row *store.ChampionsSeasonModel) (int, error) {
	m.upsertedSea = append(m.upsertedSea, row.SeasonCode)
	for i := range m.seasons {
		if m.seasons[i].SeasonCode == row.SeasonCode {
			row.ID = m.seasons[i].ID
			if row.RegulationID == nil {
				row.RegulationID = m.seasons[i].RegulationID
			}
			m.seasons[i] = *row
			return row.ID, nil
		}
	}
	m.nextSeaID++
	row.ID = m.nextSeaID
	m.seasons = append(m.seasons, *row)
	return row.ID, nil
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
		{ID: 1, RegulationID: regID, PokemonID: intPtr(3), FormID: intPtr(301), MSPCode: "0003", NameZh: "妙蛙花", SortOrder: 1},
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: &regID, RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &ChampionsSeasonsSnapshot{
			Seasons: []ChampionsSeasonInput{
				{SeasonCode: "M-9", RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
				{SeasonCode: "M-10", RegulationCode: "M-D", StartAt: shanghaiTime(2027, 1, 6, 10, 0, 0), EndAt: shanghaiTime(2027, 2, 3, 9, 59, 59)},
			},
		},
	}

	svc := NewChampionsSyncWithRepo(repo, src)

	// 4 days before M-9 end_at (2027-01-02 03:30) -> outside window, zero remote calls
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 2, 3, 30, 0) }
	summary, err := svc.Sync(context.Background(), ChampionsSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("outside-window Sync: %v", err)
	}
	if !summary.SkippedOutsideWindow || src.seasonsCalls != 0 || src.regsCalls != 0 || src.itemsCalls != 0 {
		t.Fatalf("expected skipped outside window with 0 source calls, got summary=%+v calls=(%d,%d,%d)",
			summary, src.seasonsCalls, src.regsCalls, src.itemsCalls)
	}

	// Exactly 3 days before M-9 end_at at 03:30 (2027-01-03 03:30) -> seasons due, regulations still far away
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }
	summary, err = svc.Sync(context.Background(), ChampionsSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("in-window Sync: %v", err)
	}
	if summary.SkippedOutsideWindow || !summary.Changed || src.seasonsCalls != 1 || src.regsCalls != 0 || src.itemsCalls != 0 {
		t.Fatalf("expected seasons-only sync, got summary=%+v calls=(%d,%d,%d)",
			summary, src.seasonsCalls, src.regsCalls, src.itemsCalls)
	}
	if len(summary.Seasons.Added) != 1 || summary.Seasons.Added[0] != "M-10" {
		t.Fatalf("expected M-10 added, got %+v", summary.Seasons)
	}

	// Next day (2027-01-04 03:30) -> latest season end_at has advanced to 2027-02-03, so back outside window!
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 4, 3, 30, 0) }
	summary, err = svc.Sync(context.Background(), ChampionsSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("post-advance Sync: %v", err)
	}
	if !summary.SkippedOutsideWindow || src.seasonsCalls != 1 {
		t.Fatalf("expected window to close after M-10 persisted, got summary=%+v calls=%d", summary, src.seasonsCalls)
	}
}

func TestChampionsSyncEscalatesOnNewRegulationRef(t *testing.T) {
	repo := newMockChampionsRepo()
	regID := 1
	regName := "赛制M-D"
	repo.regs = []store.ChampionsRegulationModel{
		{ID: regID, RegulationCode: "M-D", Name: &regName, StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 3, 3, 9, 59, 59)},
	}
	repo.regPokes = []store.ChampionsRegulationPokemonModel{
		{ID: 1, RegulationID: regID, PokemonID: intPtr(3), FormID: intPtr(301), MSPCode: "0003", NameZh: "妙蛙花", SortOrder: 1},
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: &regID, RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
	}

	// M-10 references brand-new regulation M-E even though latestRegEnd is still 2 months away
	src := &mockChampionsSource{
		seasonsSnap: &ChampionsSeasonsSnapshot{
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

	svc := NewChampionsSyncWithRepo(repo, src)
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }

	summary, err := svc.Sync(context.Background(), ChampionsSyncRequest{LeadDays: 3, IgnoreWindow: false})
	if err != nil {
		t.Fatalf("escalated Sync: %v", err)
	}
	if !summary.Window.TriggeredByNewRegRef || src.regsCalls != 1 || src.itemsCalls != 1 {
		t.Fatalf("expected escalation to regulations+items, got window=%+v calls=(%d,%d,%d)",
			summary.Window, src.seasonsCalls, src.regsCalls, src.itemsCalls)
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
	if regE == nil || m10 == nil || m10.RegulationID == nil || *m10.RegulationID != regE.ID {
		t.Fatalf("expected M-10 linked to M-E, got regE=%+v m10=%+v", regE, m10)
	}

	// Verify form resolution accuracy (alola, mega-x, paldea-combat)
	formByMSP := make(map[string]int)
	for _, rp := range repo.regPokes {
		if rp.RegulationID == regE.ID && rp.FormID != nil {
			formByMSP[rp.MSPCode] = *rp.FormID
		}
	}
	if formByMSP["0026A"] != 2602 || formByMSP["0006MX"] != 602 || formByMSP["0128"] != 12802 {
		t.Fatalf("unexpected form resolutions: %+v", formByMSP)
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
			PokemonID:    intPtr(3),
			FormID:       intPtr(301),
			MSPCode:      fmt.Sprintf("%04d", i),
			NameZh:       fmt.Sprintf("宝可梦%d", i),
			SortOrder:    i,
		})
	}
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: &regID, RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
	}

	// 1. Exact same season -> skippedUnchanged=true, txCount=0
	src := &mockChampionsSource{
		seasonsSnap: &ChampionsSeasonsSnapshot{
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

	svc := NewChampionsSyncWithRepo(repo, src)
	summary, err := svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "seasons", IgnoreWindow: true})
	if err != nil {
		t.Fatalf("unchanged Sync: %v", err)
	}
	if !summary.SkippedUnchanged || repo.txCount != 0 {
		t.Fatalf("expected skippedUnchanged with 0 tx, got summary=%+v txCount=%d", summary, repo.txCount)
	}

	// 2. Shrink from 25 -> 1 pokemon blocked by default shrink guard
	_, err = svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true})
	if err == nil || !strings.Contains(err.Error(), "shrink guard") || repo.txCount != 0 {
		t.Fatalf("expected shrink guard error and 0 tx, got err=%v txCount=%d", err, repo.txCount)
	}

	// 3. Explicit allowShrink=true permits write
	summary, err = svc.Sync(context.Background(), ChampionsSyncRequest{Scopes: "regulations", IgnoreWindow: true, AllowShrink: true})
	if err != nil || !summary.Changed || repo.txCount != 1 {
		t.Fatalf("expected allowShrink write to succeed, got summary=%+v err=%v txCount=%d", summary, err, repo.txCount)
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
		{ID: 1, RegulationID: 1, PokemonID: intPtr(3), FormID: intPtr(301), MSPCode: "0003", NameZh: "妙蛙花", SortOrder: 1},
		{ID: 2, RegulationID: 2, PokemonID: intPtr(6), FormID: intPtr(601), MSPCode: "0006", NameZh: "喷火龙", SortOrder: 1},
	}
	repo.regItems = []store.ChampionsRegulationItemModel{
		{ID: 1, RegulationID: 1, ItemID: 501, SortOrder: 1},
		{ID: 2, RegulationID: 2, ItemID: 501, SortOrder: 1},
	}
	reg2ID := 2
	repo.seasons = []store.ChampionsSeasonModel{
		{ID: 9, SeasonCode: "M-9", RegulationID: &reg2ID, RegulationCode: "M-D", StartAt: shanghaiTime(2026, 12, 2, 10, 0, 0), EndAt: shanghaiTime(2027, 1, 6, 9, 59, 59)},
	}

	src := &mockChampionsSource{
		seasonsSnap: &ChampionsSeasonsSnapshot{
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

	svc := NewChampionsSyncWithRepo(repo, src)
	svc.nowFn = func() time.Time { return *shanghaiTime(2027, 1, 3, 3, 30, 0) }

	// 1. Season-only window hit (regs not due): uses lightweight count query, zero detail reads
	if _, err := svc.Sync(context.Background(), ChampionsSyncRequest{LeadDays: 3, IgnoreWindow: false}); err != nil {
		t.Fatalf("seasons window Sync: %v", err)
	}
	if len(repo.countQueryRegIDs) != 1 || len(repo.countQueryRegIDs[0]) != 1 || repo.countQueryRegIDs[0][0] != 2 {
		t.Fatalf("expected lightweight count query only for regID=2, got %v", repo.countQueryRegIDs)
	}
	if len(repo.pokeQueryRegIDs) != 0 || len(repo.itemQueryRegIDs) != 0 {
		t.Fatalf("expected zero detail queries on seasons-only sync, got poke=%v item=%v", repo.pokeQueryRegIDs, repo.itemQueryRegIDs)
	}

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
