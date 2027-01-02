package datasync

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Shared In-Memory Sync Repo Mock ──

type mockSyncRepo struct {
	abilities   map[int]store.AbilityModel
	abilityGen  map[int][]store.GenerationRecordUpsert
	items       map[int]store.ItemModel
	itemGen     map[int][]store.GenerationRecordUpsert
	moves       map[int]store.MoveModel
	moveGen     map[int][]store.GenerationRecordUpsert
	fieldEffs   map[int]store.FieldEffectModel
	fieldEffGen map[int][]store.GenerationRecordUpsert
	pokemon     map[int]store.PokemonModel
	forms       map[int]store.PokemonFormModel
	formStats   map[int][]store.PokemonFormStatModel
	formTypes   map[int][]store.PokemonFormTypeModel
	formAbs     map[int][]store.PokemonFormAbilityModel
	formImgs    map[int][]store.PokemonFormImageModel
	evoChains   map[int][]store.EvolutionChainModel
	learnsets   map[int]map[int][]store.PokemonMoveModel // pokemonID -> gen -> rows

	nextItemID    int
	nextFieldID   int
	nextFormID    int
	nextUnnumAbID int
	nextUnnumMvID int
	nextStubMvID  int
	txCount       int
}

func newMockSyncRepo() *mockSyncRepo {
	return &mockSyncRepo{
		abilities:     map[int]store.AbilityModel{},
		abilityGen:    map[int][]store.GenerationRecordUpsert{},
		items:         map[int]store.ItemModel{},
		itemGen:       map[int][]store.GenerationRecordUpsert{},
		moves:         map[int]store.MoveModel{},
		moveGen:       map[int][]store.GenerationRecordUpsert{},
		fieldEffs:     map[int]store.FieldEffectModel{},
		fieldEffGen:   map[int][]store.GenerationRecordUpsert{},
		pokemon:       map[int]store.PokemonModel{},
		forms:         map[int]store.PokemonFormModel{},
		formStats:     map[int][]store.PokemonFormStatModel{},
		formTypes:     map[int][]store.PokemonFormTypeModel{},
		formAbs:       map[int][]store.PokemonFormAbilityModel{},
		formImgs:      map[int][]store.PokemonFormImageModel{},
		evoChains:     map[int][]store.EvolutionChainModel{},
		learnsets:     map[int]map[int][]store.PokemonMoveModel{},
		nextItemID:    600,
		nextFieldID:   1,
		nextFormID:    3000,
		nextUnnumAbID: store.UnnumberedAbilityIDBase,
		nextUnnumMvID: store.UnnumberedMoveIDBase,
		nextStubMvID:  store.StubMoveIDBase,
	}
}

// AbilitySyncRepo
func (m *mockSyncRepo) WithTx(_ context.Context, fn func(tx AbilitySyncRepo) error) error {
	m.txCount++
	return fn(m)
}

func (m *mockSyncRepo) ListAllAbilitiesForResolve(_ context.Context) ([]store.AbilityModel, error) {
	out := make([]store.AbilityModel, 0, len(m.abilities))
	for _, a := range m.abilities {
		out = append(out, a)
	}
	return out, nil
}

func (m *mockSyncRepo) UpsertAbility(_ context.Context, row *store.AbilityModel) (int, error) {
	cp := *row
	if cp.ID <= 0 {
		for _, a := range m.abilities {
			if a.NameZh == cp.NameZh {
				cp.ID = a.ID
				break
			}
		}
		if cp.ID <= 0 {
			cp.ID = m.nextUnnumAbID
			m.nextUnnumAbID++
		}
	}
	m.abilities[cp.ID] = cp
	if cp.ID > 0 && cp.ID < store.UnnumberedAbilityIDBase {
		for id, a := range m.abilities {
			if a.NameZh == cp.NameZh && id >= store.UnnumberedAbilityIDBase && id != cp.ID {
				delete(m.abilities, id)
			}
		}
	}
	row.ID = cp.ID
	return cp.ID, nil
}

func (m *mockSyncRepo) UpsertAbilityGenerationRecords(_ context.Context, abilityID int, rows []store.GenerationRecordUpsert) error {
	m.abilityGen[abilityID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// ItemSyncRepo adapter
type mockItemRepo struct{ *mockSyncRepo }

func (r mockItemRepo) WithTx(_ context.Context, fn func(tx ItemSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockSyncRepo) ListAllItemsForResolve(_ context.Context) ([]store.ItemModel, error) {
	out := make([]store.ItemModel, 0, len(m.items))
	for _, it := range m.items {
		out = append(out, it)
	}
	return out, nil
}

func (m *mockSyncRepo) UpsertItem(_ context.Context, row *store.ItemModel) (int, error) {
	cp := *row
	for _, it := range m.items {
		if it.NameZh == cp.NameZh {
			cp.ID = it.ID
			break
		}
	}
	if cp.ID <= 0 {
		m.nextItemID++
		cp.ID = m.nextItemID
	}
	m.items[cp.ID] = cp
	row.ID = cp.ID
	return cp.ID, nil
}

func (m *mockSyncRepo) UpsertItemGenerationRecords(_ context.Context, itemID int, rows []store.GenerationRecordUpsert) error {
	m.itemGen[itemID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// MoveSyncRepo adapter
type mockMoveRepo struct{ *mockSyncRepo }

func (r mockMoveRepo) WithTx(_ context.Context, fn func(tx MoveSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockSyncRepo) ListAllMovesForResolve(_ context.Context) ([]store.MoveModel, error) {
	out := make([]store.MoveModel, 0, len(m.moves))
	for _, mv := range m.moves {
		out = append(out, mv)
	}
	return out, nil
}

func (m *mockSyncRepo) UpsertMove(_ context.Context, row *store.MoveModel) (int, error) {
	cp := *row
	if cp.ID <= 0 {
		for _, mv := range m.moves {
			if mv.NameZh == cp.NameZh && mv.ID < store.StubMoveIDBase {
				cp.ID = mv.ID
				break
			}
		}
		if cp.ID <= 0 {
			cp.ID = m.nextUnnumMvID
			m.nextUnnumMvID++
		}
	}
	m.moves[cp.ID] = cp
	promoteFloor := 0
	if cp.ID > 0 && cp.ID < store.UnnumberedMoveIDBase {
		promoteFloor = store.UnnumberedMoveIDBase
	} else if cp.ID >= store.UnnumberedMoveIDBase && cp.ID < store.StubMoveIDBase {
		promoteFloor = store.StubMoveIDBase
	}
	if promoteFloor > 0 {
		for id, mv := range m.moves {
			if mv.NameZh == cp.NameZh && id >= promoteFloor && id != cp.ID {
				delete(m.moves, id)
			}
		}
	}
	row.ID = cp.ID
	return cp.ID, nil
}

func (m *mockSyncRepo) UpsertMoveGenerationRecords(_ context.Context, moveID int, rows []store.GenerationRecordUpsert) error {
	m.moveGen[moveID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// FieldEffectSyncRepo adapter
type mockFieldEffectRepo struct{ *mockSyncRepo }

func (r mockFieldEffectRepo) WithTx(_ context.Context, fn func(tx FieldEffectSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockSyncRepo) ListFieldEffects(_ context.Context, _ *int, _ string) ([]store.FieldEffectModel, error) {
	out := make([]store.FieldEffectModel, 0, len(m.fieldEffs))
	for _, f := range m.fieldEffs {
		out = append(out, f)
	}
	return out, nil
}

func (m *mockSyncRepo) UpsertFieldEffect(_ context.Context, row *store.FieldEffectModel) (int, error) {
	cp := *row
	for _, f := range m.fieldEffs {
		if f.Kind == cp.Kind && f.Key == cp.Key {
			cp.ID = f.ID
			break
		}
	}
	if cp.ID <= 0 {
		cp.ID = m.nextFieldID
		m.nextFieldID++
	}
	m.fieldEffs[cp.ID] = cp
	row.ID = cp.ID
	return cp.ID, nil
}

func (m *mockSyncRepo) UpsertFieldEffectGenerationRecords(_ context.Context, feID int, rows []store.GenerationRecordUpsert) error {
	m.fieldEffGen[feID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// PokemonSyncRepo adapter
type mockPokemonRepo struct{ *mockSyncRepo }

func (r mockPokemonRepo) WithTx(_ context.Context, fn func(tx PokemonSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockSyncRepo) ListAllPokemonForResolve(_ context.Context) ([]store.PokemonModel, error) {
	out := make([]store.PokemonModel, 0, len(m.pokemon))
	for _, p := range m.pokemon {
		out = append(out, p)
	}
	return out, nil
}

func (m *mockSyncRepo) ListFormsByPokemonID(_ context.Context, pokemonID int, _ bool) ([]store.PokemonFormModel, error) {
	var out []store.PokemonFormModel
	for _, f := range m.forms {
		if f.PokemonID == pokemonID {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *mockSyncRepo) ListFormsByPokemonIDs(_ context.Context, pokemonIDs []int) ([]store.PokemonFormModel, error) {
	want := make(map[int]bool, len(pokemonIDs))
	for _, id := range pokemonIDs {
		want[id] = true
	}
	var out []store.PokemonFormModel
	for _, f := range m.forms {
		if want[f.PokemonID] {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *mockSyncRepo) BatchFindAbilityIDsByNameZh(_ context.Context, names []string) (map[string]int, error) {
	out := make(map[string]int, len(names))
	for _, n := range names {
		for _, a := range m.abilities {
			if a.NameZh == n {
				out[n] = a.ID
				break
			}
		}
	}
	return out, nil
}

func (m *mockSyncRepo) UpsertPokemon(_ context.Context, row *store.PokemonModel) (int, error) {
	m.pokemon[row.ID] = *row
	return row.ID, nil
}

func (m *mockSyncRepo) UpsertPokemonForm(_ context.Context, row *store.PokemonFormModel) (int, error) {
	cp := *row
	if cp.ID > 0 {
		prev := m.forms[cp.ID]
		if (cp.NameEn == nil || *cp.NameEn == "") && prev.NameEn != nil {
			cp.NameEn = prev.NameEn
		}
		cp.RequiredItemID = prev.RequiredItemID
		m.forms[cp.ID] = cp
		return cp.ID, nil
	}
	for _, f := range m.forms {
		if f.PokemonID == cp.PokemonID && f.FormType == cp.FormType {
			cp.ID = f.ID
			cp.RequiredItemID = f.RequiredItemID
			if (cp.NameEn == nil || *cp.NameEn == "") && f.NameEn != nil {
				cp.NameEn = f.NameEn
			}
			m.forms[cp.ID] = cp
			row.ID = cp.ID
			return cp.ID, nil
		}
	}
	m.nextFormID++
	cp.ID = m.nextFormID
	m.forms[cp.ID] = cp
	row.ID = cp.ID
	return cp.ID, nil
}

func (m *mockSyncRepo) UpsertPokemonFormStats(_ context.Context, rows []store.PokemonFormStatModel) error {
	for _, r := range rows {
		m.formStats[r.FormID] = append(m.formStats[r.FormID], r)
	}
	return nil
}

func (m *mockSyncRepo) ReplacePokemonFormMainlineTypes(_ context.Context, formID int, rows []store.PokemonFormTypeModel) error {
	m.formTypes[formID] = append([]store.PokemonFormTypeModel(nil), rows...)
	return nil
}

func (m *mockSyncRepo) ReplacePokemonFormMainlineAbilities(_ context.Context, formID int, rows []store.PokemonFormAbilityModel) error {
	m.formAbs[formID] = append([]store.PokemonFormAbilityModel(nil), rows...)
	return nil
}

func (m *mockSyncRepo) UpsertPokemonFormImages(_ context.Context, rows []store.PokemonFormImageModel) error {
	for _, r := range rows {
		m.formImgs[r.FormID] = append(m.formImgs[r.FormID], r)
	}
	return nil
}

// FormItemSyncRepo adapter
type mockFormItemRepo struct{ *mockSyncRepo }

func (r mockFormItemRepo) WithTx(_ context.Context, fn func(tx FormItemSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockSyncRepo) ListAllPokemonFormsWithMeta(_ context.Context) ([]store.PokemonFormModel, error) {
	out := make([]store.PokemonFormModel, 0, len(m.forms))
	for _, f := range m.forms {
		out = append(out, f)
	}
	return out, nil
}

func (m *mockSyncRepo) UpdatePokemonFormRequiredItem(_ context.Context, formID, itemID int) error {
	f := m.forms[formID]
	v := itemID
	f.RequiredItemID = &v
	m.forms[formID] = f
	return nil
}

// EvolutionSyncRepo adapter
type mockEvolutionRepo struct{ *mockSyncRepo }

func (r mockEvolutionRepo) WithTx(_ context.Context, fn func(tx EvolutionSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockSyncRepo) ListEvolutionChainsOverlapping(
	_ context.Context,
	chainID int,
	pokemonIDs []int,
) ([]int, []store.EvolutionChainModel, error) {
	seenPIDs := make(map[int]bool, len(pokemonIDs)*2)
	for _, id := range pokemonIDs {
		if id > 0 {
			seenPIDs[id] = true
		}
	}
	affected := make(map[int]bool)
	if chainID > 0 {
		affected[chainID] = true
	}
	for pass := 0; pass < 3; pass++ {
		changed := false
		for cid, rows := range m.evoChains {
			if affected[cid] {
				for _, r := range rows {
					if r.FromPokemonID != nil && *r.FromPokemonID > 0 && !seenPIDs[*r.FromPokemonID] {
						seenPIDs[*r.FromPokemonID] = true
						changed = true
					}
					if r.ToPokemonID > 0 && !seenPIDs[r.ToPokemonID] {
						seenPIDs[r.ToPokemonID] = true
						changed = true
					}
				}
				continue
			}
			for _, r := range rows {
				if (r.FromPokemonID != nil && seenPIDs[*r.FromPokemonID]) || seenPIDs[r.ToPokemonID] {
					affected[cid] = true
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	var affectedIDs []int
	var out []store.EvolutionChainModel
	for cid := range affected {
		affectedIDs = append(affectedIDs, cid)
		out = append(out, m.evoChains[cid]...)
	}
	return affectedIDs, out, nil
}

func (m *mockSyncRepo) ReplaceEvolutionChainsByIDs(
	_ context.Context,
	deleteChainIDs []int,
	newRows []store.EvolutionChainModel,
) (int, error) {
	if len(newRows) == 0 {
		return 0, nil
	}
	for _, cid := range deleteChainIDs {
		delete(m.evoChains, cid)
	}
	for _, r := range newRows {
		delete(m.evoChains, r.ChainID)
	}
	for _, r := range newRows {
		m.evoChains[r.ChainID] = append(m.evoChains[r.ChainID], r)
	}
	return len(newRows), nil
}

// LearnsetSyncRepo adapter
type mockLearnsetRepo struct{ *mockSyncRepo }

func (r mockLearnsetRepo) WithTx(_ context.Context, fn func(tx LearnsetSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockSyncRepo) ListAllPokemonFormsForResolve(_ context.Context) ([]store.PokemonFormModel, error) {
	return m.ListAllPokemonFormsWithMeta(context.Background())
}

func (m *mockSyncRepo) EnsureMovesByNameZh(_ context.Context, names []string) (map[string]int, error) {
	out := make(map[string]int, len(names))
	for _, n := range names {
		found := 0
		for _, mv := range m.moves {
			if mv.NameZh == n {
				found = mv.ID
				break
			}
		}
		if found == 0 {
			found = m.nextStubMvID
			m.nextStubMvID++
			m.moves[found] = store.MoveModel{ID: found, NameZh: n}
		}
		out[n] = found
	}
	return out, nil
}

func (m *mockSyncRepo) ReplacePokemonMovesForGeneration(_ context.Context, pokemonID, generation int, rows []store.PokemonMoveModel) (int, error) {
	if m.learnsets[pokemonID] == nil {
		m.learnsets[pokemonID] = map[int][]store.PokemonMoveModel{}
	}
	m.learnsets[pokemonID][generation] = append([]store.PokemonMoveModel(nil), rows...)
	return len(rows), nil
}

// ── Mock Sources ──

type mockAbilitySrc struct {
	list    []wiki52poke.AbilitySeed
	details map[string]*wiki52poke.AbilityPayload
	errs    map[string]error
}

func (s *mockAbilitySrc) FetchAbilityList(_ context.Context) ([]wiki52poke.AbilitySeed, error) {
	return s.list, nil
}
func (s *mockAbilitySrc) FetchAbilityDetail(_ context.Context, seed wiki52poke.AbilitySeed) (*wiki52poke.AbilityPayload, error) {
	if err := s.errs[seed.NameZh]; err != nil {
		return nil, err
	}
	return s.details[seed.NameZh], nil
}

type mockItemSrc struct {
	list    []wiki52poke.ItemSeed
	details map[string]*wiki52poke.ItemPayload
}

func (s *mockItemSrc) FetchItemList(_ context.Context) ([]wiki52poke.ItemSeed, error) {
	return s.list, nil
}
func (s *mockItemSrc) FetchItemDetail(_ context.Context, seed wiki52poke.ItemSeed) (*wiki52poke.ItemPayload, error) {
	return s.details[seed.NameZh], nil
}

type mockMoveSrc struct {
	list    []wiki52poke.MoveSeed
	details map[string]*wiki52poke.MovePayload
}

func (s *mockMoveSrc) FetchMoveList(_ context.Context) ([]wiki52poke.MoveSeed, error) {
	return s.list, nil
}
func (s *mockMoveSrc) FetchMoveDetail(_ context.Context, seed wiki52poke.MoveSeed) (*wiki52poke.MovePayload, error) {
	return s.details[seed.NameZh], nil
}

type mockFieldEffectSrc struct {
	seeds   []wiki52poke.FieldEffectSeed
	details map[string]*wiki52poke.FieldEffectPayload
}

func (s *mockFieldEffectSrc) ListFieldEffectSeeds() []wiki52poke.FieldEffectSeed { return s.seeds }
func (s *mockFieldEffectSrc) FetchFieldEffectDetail(_ context.Context, seed wiki52poke.FieldEffectSeed) (*wiki52poke.FieldEffectPayload, error) {
	return s.details[seed.Key], nil
}

type mockPokemonSrc struct {
	list    []wiki52poke.PokemonSeed
	details map[int]*wiki52poke.PokemonPayload
}

func (s *mockPokemonSrc) FetchPokemonList(_ context.Context) ([]wiki52poke.PokemonSeed, error) {
	return s.list, nil
}
func (s *mockPokemonSrc) FetchPokemonDetail(_ context.Context, seed wiki52poke.PokemonSeed, _ map[string]string) (*wiki52poke.PokemonPayload, error) {
	return s.details[seed.DexNumber], nil
}

type mockFormItemSrc struct{ bindings []wiki52poke.FormItemBinding }

func (s *mockFormItemSrc) FetchFormItemBindings(_ context.Context) ([]wiki52poke.FormItemBinding, error) {
	return s.bindings, nil
}

type mockEvolutionSrc struct{ steps map[int][]wiki52poke.EvolutionStep }

func (s *mockEvolutionSrc) FetchEvolutionSteps(_ context.Context, dex int, _, _ string) ([]wiki52poke.EvolutionStep, error) {
	return s.steps[dex], nil
}

type mockLearnsetSrc struct {
	byDexGen map[int]map[int]map[string][]wiki52poke.LearnsetEntry
}

func (s *mockLearnsetSrc) FetchLearnset(_ context.Context, dex int, _ string, gen int) (map[string][]wiki52poke.LearnsetEntry, error) {
	if m := s.byDexGen[dex]; m != nil {
		return m[gen], nil
	}
	return nil, nil
}

// ── Unit Tests Covering All 8 Atomic Services & Safety Guards ──

func TestAbilityItemMoveFieldEffectSyncServices(t *testing.T) {
	repo := newMockSyncRepo()
	repo.abilities[1] = store.AbilityModel{ID: 1, NameZh: "静电"}
	repo.items[501] = store.ItemModel{ID: 501, NameZh: "气势披带"}
	repo.moves[85] = store.MoveModel{ID: 85, NameZh: "十万伏特"}

	// 1. AbilitySync: missing mode inserts unnumbered Champions ability (>= 10001) + targeted fallback fetches unlisted ability.
	abSrc := &mockAbilitySrc{
		list: []wiki52poke.AbilitySeed{
			{Number: intPtr(1), NameZh: "静电", IntroducedGeneration: intPtr(3)},
			{Number: nil, NameZh: "冠军之力", IntroducedGeneration: intPtr(99)},
		},
		details: map[string]*wiki52poke.AbilityPayload{
			"冠军之力": {
				NameZh: "冠军之力", NameEn: "Champion Power", IntroducedGeneration: intPtr(99),
				Generations: []wiki52poke.GenerationRecord{{Generation: 99, GameVersionCode: "CHAMP", Description: "Champions专属"}},
			},
			"未入表新特性": {
				NameZh: "未入表新特性", NameEn: "Unlisted Trait", IntroducedGeneration: intPtr(99),
			},
		},
	}
	abSvc := NewAbilitySyncWithRepo(repo, abSrc)
	abSum, err := abSvc.Sync(context.Background(), EntitySyncRequest{Mode: "missing"})
	if err != nil || abSum.Upserted != 1 || repo.abilities[store.UnnumberedAbilityIDBase].NameZh != "冠军之力" {
		t.Fatalf("AbilitySync missing unexpected: sum=%+v err=%v abilities=%+v", abSum, err, repo.abilities)
	}
	if len(repo.abilityGen[store.UnnumberedAbilityIDBase]) != 1 {
		t.Fatalf("expected Champions generation record persisted")
	}
	abSum2, err := abSvc.Sync(context.Background(), EntitySyncRequest{Names: []string{"未入表新特性"}})
	if err != nil || abSum2.Upserted != 1 || repo.abilities[store.UnnumberedAbilityIDBase+1].NameZh != "未入表新特性" {
		t.Fatalf("AbilitySync targeted fallback unexpected: sum=%+v err=%v", abSum2, err)
	}

	// 2. ItemSync: targeted fallback fetches brand-new Mega Stone not yet on item list page.
	itSrc := &mockItemSrc{
		list: []wiki52poke.ItemSeed{{NameZh: "气势披带"}},
		details: map[string]*wiki52poke.ItemPayload{
			"雷丘进化石Ｘ": {NameZh: "雷丘进化石Ｘ", NameEn: "Raichunite X", Category: "超级石"},
		},
	}
	itSvc := NewItemSyncWithRepo(mockItemRepo{repo}, itSrc)
	itSum, err := itSvc.Sync(context.Background(), EntitySyncRequest{Names: []string{"雷丘进化石Ｘ"}})
	if err != nil || itSum.Upserted != 1 || len(repo.items) != 2 {
		t.Fatalf("ItemSync targeted unexpected: sum=%+v err=%v items=%+v", itSum, err, repo.items)
	}
	if _, err := itSvc.Sync(context.Background(), EntitySyncRequest{RefreshGen: 99}); err == nil {
		t.Fatal("expected ItemSync to return an error when RefreshGen > 0 instead of silently matching 0")
	}

	// 3. MoveSync: refreshGen=10 syncs Gen 10 move + DryRun does zero writes.
	mvSrc := &mockMoveSrc{
		list: []wiki52poke.MoveSeed{
			{Number: intPtr(85), NameZh: "十万伏特", IntroducedGeneration: intPtr(1)},
			{Number: intPtr(950), NameZh: "十代新招", IntroducedGeneration: intPtr(10)},
		},
		details: map[string]*wiki52poke.MovePayload{
			"十代新招": {Number: intPtr(950), NameZh: "十代新招", NameEn: "Gen10 Move", Type: "电", Category: "特殊", IntroducedGeneration: intPtr(10)},
		},
	}
	mvSvc := NewMoveSyncWithRepo(mockMoveRepo{repo}, mvSrc)
	beforeTx := repo.txCount
	drySum, err := mvSvc.Sync(context.Background(), EntitySyncRequest{RefreshGen: 10, DryRun: true})
	if err != nil || drySum.Upserted != 1 || repo.txCount != beforeTx {
		t.Fatalf("MoveSync dryRun unexpected: sum=%+v err=%v tx=%d->%d", drySum, err, beforeTx, repo.txCount)
	}
	mvSum, err := mvSvc.Sync(context.Background(), EntitySyncRequest{RefreshGen: 10})
	if err != nil || mvSum.Upserted != 1 || repo.moves[950].NameZh != "十代新招" {
		t.Fatalf("MoveSync refreshGen unexpected: sum=%+v err=%v moves=%+v", mvSum, err, repo.moves)
	}

	// 4. FieldEffectSync: missing mode inserts sun weather + generation records.
	feSrc := &mockFieldEffectSrc{
		seeds: []wiki52poke.FieldEffectSeed{{Kind: 1, Key: "sun", NameZh: "大晴天", IntroducedGeneration: 2}},
		details: map[string]*wiki52poke.FieldEffectPayload{
			"sun": {Kind: 1, Key: "sun", NameZh: "大晴天", NameEn: "Harsh Sunlight", Generations: []wiki52poke.GenerationRecord{{Generation: 9, Description: "晴天描述"}}},
		},
	}
	feSvc := NewFieldEffectSyncWithRepo(mockFieldEffectRepo{repo}, feSrc)
	feSum, err := feSvc.Sync(context.Background(), EntitySyncRequest{Mode: "missing"})
	if err != nil || feSum.Upserted != 1 || len(repo.fieldEffs) != 1 || len(repo.fieldEffGen[1]) != 1 {
		t.Fatalf("FieldEffectSync unexpected: sum=%+v err=%v", feSum, err)
	}
}

func TestMissingModePromotesStubAndUnnumberedMovesAndAbilities(t *testing.T) {
	repo := newMockSyncRepo()
	// Pre-seed a learnset stub move (>= 900001), an unnumbered temp move (>= 10001), and an unnumbered temp ability (>= 10001).
	repo.moves[store.StubMoveIDBase] = store.MoveModel{ID: store.StubMoveIDBase, NameZh: "十代占位招"}
	repo.moves[store.UnnumberedMoveIDBase] = store.MoveModel{ID: store.UnnumberedMoveIDBase, NameZh: "临时招式"}
	repo.abilities[store.UnnumberedAbilityIDBase] = store.AbilityModel{ID: store.UnnumberedAbilityIDBase, NameZh: "临时特性"}

	mvSrc := &mockMoveSrc{
		list: []wiki52poke.MoveSeed{
			{Number: intPtr(951), NameZh: "十代占位招"},
			{Number: intPtr(952), NameZh: "临时招式"},
		},
		details: map[string]*wiki52poke.MovePayload{
			"十代占位招": {Number: intPtr(951), NameZh: "十代占位招", NameEn: "Promoted Stub"},
			"临时招式":  {Number: intPtr(952), NameZh: "临时招式", NameEn: "Promoted Temp"},
		},
	}
	mvSvc := NewMoveSyncWithRepo(mockMoveRepo{repo}, mvSrc)
	mvSum, err := mvSvc.Sync(context.Background(), EntitySyncRequest{Mode: "missing"})
	if err != nil || mvSum.Upserted != 2 {
		t.Fatalf("MoveSync missing promotion unexpected: sum=%+v err=%v", mvSum, err)
	}
	if _, stillStub := repo.moves[store.StubMoveIDBase]; stillStub {
		t.Fatalf("expected stub move %d to be promoted and removed", store.StubMoveIDBase)
	}
	if _, stillTemp := repo.moves[store.UnnumberedMoveIDBase]; stillTemp {
		t.Fatalf("expected unnumbered move %d to be promoted and removed", store.UnnumberedMoveIDBase)
	}
	if repo.moves[951].NameZh != "十代占位招" || repo.moves[952].NameZh != "临时招式" {
		t.Fatalf("expected canonical move IDs 951 and 952, got %+v", repo.moves)
	}

	abSrc := &mockAbilitySrc{
		list: []wiki52poke.AbilitySeed{
			{Number: intPtr(321), NameZh: "临时特性"},
		},
		details: map[string]*wiki52poke.AbilityPayload{
			"临时特性": {Number: intPtr(321), NameZh: "临时特性", NameEn: "Promoted Ability"},
		},
	}
	abSvc := NewAbilitySyncWithRepo(repo, abSrc)
	abSum, err := abSvc.Sync(context.Background(), EntitySyncRequest{Mode: "missing"})
	if err != nil || abSum.Upserted != 1 {
		t.Fatalf("AbilitySync missing promotion unexpected: sum=%+v err=%v", abSum, err)
	}
	if _, stillTemp := repo.abilities[store.UnnumberedAbilityIDBase]; stillTemp {
		t.Fatalf("expected unnumbered ability %d to be promoted and removed", store.UnnumberedAbilityIDBase)
	}
	if repo.abilities[321].NameZh != "临时特性" {
		t.Fatalf("expected canonical ability ID 321, got %+v", repo.abilities)
	}
}

func TestPokemonFormItemEvolutionLearnsetOrderedPipeline(t *testing.T) {
	repo := newMockSyncRepo()
	reqItem := 501
	repo.abilities[1] = store.AbilityModel{ID: 1, NameZh: "静电"}
	repo.items[501] = store.ItemModel{ID: 501, NameZh: "雷丘进化石Ｘ"}
	repo.moves[85] = store.MoveModel{ID: 85, NameZh: "十万伏特"}
	repo.pokemon[25] = store.PokemonModel{ID: 25, NameZh: "皮卡丘"}
	repo.pokemon[26] = store.PokemonModel{ID: 26, NameZh: "雷丘"}
	repo.forms[2601] = store.PokemonFormModel{
		ID: 2601, PokemonID: 26, FormType: "default", FormCategory: "default",
		NameZh: "雷丘", NameEn: strPtr("Raichu"), IsDefault: 1, RequiredItemID: &reqItem,
	}

	// Step 1: PokemonSync adds Mega Raichu X referencing unknown Champions ability "雷霆跃迁".
	pokeSrc := &mockPokemonSrc{
		list: []wiki52poke.PokemonSeed{
			{DexNumber: 26, NameZh: "雷丘", NameEn: "Raichu"},
		},
		details: map[int]*wiki52poke.PokemonPayload{
			26: {
				DexNumber: 26, NameZh: "雷丘", NameEn: "Raichu", IntroducedGeneration: intPtr(1),
				Forms: []wiki52poke.FormPayload{
					{
						FormType: "default", FormCategory: "default", NameZh: "雷丘", DisplayNameZh: "雷丘", NameEn: "",
						IsDefault: true, PrimaryType: "电", Abilities: []string{"静电"},
						StatVariants: []wiki52poke.StatVariant{{Generation: 0, HP: 60, Atk: 90, Def: 55, SpA: 90, SpD: 80, Spe: 110}},
					},
					{
						FormType: "mega-x", FormCategory: "mega", NameZh: "超级雷丘X", DisplayNameZh: "超级雷丘X", NameEn: "Raichu-Mega-X",
						IsDefault: false, SortOrder: 1, PrimaryType: "电", Abilities: []string{"雷霆跃迁"},
						StatVariants: []wiki52poke.StatVariant{{Generation: 99, GameVersionCode: "CHAMP", HP: 60, Atk: 130, Def: 75, SpA: 110, SpD: 90, Spe: 120}},
					},
				},
			},
		},
	}
	pokeSvc := NewPokemonSyncWithRepo(mockPokemonRepo{repo}, pokeSrc)
	pokeSum, err := pokeSvc.Sync(context.Background(), PokemonSyncRequest{DexNumbers: []int{26}})
	if err != nil || pokeSum.Upserted != 1 || pokeSum.FormsUpserted != 2 {
		t.Fatalf("PokemonSync unexpected: sum=%+v err=%v", pokeSum, err)
	}
	if len(pokeSum.UnknownAbilities) != 1 || pokeSum.UnknownAbilities[0] != "雷霆跃迁" {
		t.Fatalf("expected UnknownAbilities=[雷霆跃迁], got %v", pokeSum.UnknownAbilities)
	}
	if def := repo.forms[2601]; derefStr(def.NameEn) != "Raichu" || def.RequiredItemID == nil || *def.RequiredItemID != 501 {
		t.Fatalf("existing default form metadata was not preserved: %+v", def)
	}

	// Orchestrator runs AbilitySync for unknownAbilities, then re-runs PokemonSync to link ability_id cleanly.
	abSvc := NewAbilitySyncWithRepo(repo, &mockAbilitySrc{
		details: map[string]*wiki52poke.AbilityPayload{
			"雷霆跃迁": {NameZh: "雷霆跃迁", NameEn: "Volt Surge", IntroducedGeneration: intPtr(99)},
		},
	})
	if _, err := abSvc.Sync(context.Background(), EntitySyncRequest{Names: pokeSum.UnknownAbilities}); err != nil {
		t.Fatalf("AbilitySync backfill: %v", err)
	}
	pokeSum2, err := pokeSvc.Sync(context.Background(), PokemonSyncRequest{DexNumbers: []int{26}})
	if err != nil || len(pokeSum2.UnknownAbilities) != 0 {
		t.Fatalf("expected 0 unknown abilities after ability-sync backfill, got %+v err=%v", pokeSum2, err)
	}
	var megaFormID int
	for _, f := range repo.forms {
		if f.FormType == "mega-x" {
			megaFormID = f.ID
		}
	}
	if megaFormID == 0 || len(repo.formAbs[megaFormID]) != 1 || repo.formAbs[megaFormID][0].AbilityID == nil {
		t.Fatalf("expected Mega Raichu X linked to new ability ID, formID=%d abs=%+v", megaFormID, repo.formAbs[megaFormID])
	}

	// Step 2: FormItemSync derives & binds Raichunite X (501) onto Mega Raichu X.
	fiSvc := NewFormItemSyncWithRepo(mockFormItemRepo{repo}, &mockFormItemSrc{})
	fiSum, err := fiSvc.Sync(context.Background(), FormItemSyncRequest{})
	if err != nil || fiSum.Updated != 1 || repo.forms[megaFormID].RequiredItemID == nil || *repo.forms[megaFormID].RequiredItemID != 501 {
		t.Fatalf("FormItemSync unexpected: sum=%+v err=%v form=%+v", fiSum, err, repo.forms[megaFormID])
	}

	// Step 3: EvolutionSync writes Pikachu(25) -> Raichu(26) under canonical chain_id=25 inside WithTx
	// (no synthetic form-change rows persisted); empty parse preserves existing family without wiping DB.
	txBeforeEvo := repo.txCount
	evoSvc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, &mockEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			26: {{FromName: "皮卡丘", ToName: "雷丘", Stage: 1, Method: "item", Item: "雷之石"}},
		},
	})
	evoSum, err := evoSvc.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{26}})
	if err != nil || evoSum.ChainsUpdated != 1 || evoSum.StepsInserted != 1 {
		t.Fatalf("EvolutionSync unexpected: sum=%+v err=%v", evoSum, err)
	}
	if repo.txCount != txBeforeEvo+1 {
		t.Fatalf("expected EvolutionSync to wrap ReplaceEvolutionFamily in single WithTx, txCount=%d->%d", txBeforeEvo, repo.txCount)
	}
	if len(repo.evoChains[25]) != 1 || len(repo.evoChains[26]) != 0 {
		t.Fatalf("expected canonical chain_id=25 with 1 edge, got %+v", repo.evoChains)
	}

	// Empty upstream evolution parse must NOT wipe existing canonical chain 25.
	emptyEvoSvc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, &mockEvolutionSrc{steps: map[int][]wiki52poke.EvolutionStep{}})
	emptySum, err := emptyEvoSvc.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{26}})
	if err != nil || emptySum.SkippedEmpty != 1 || emptySum.ChainsUpdated != 0 || len(repo.evoChains[25]) != 1 {
		t.Fatalf("expected empty evolution parse to preserve existing chain, sum=%+v chain=%+v err=%v", emptySum, repo.evoChains[25], err)
	}

	// Step 4: LearnsetSync merges multiple fallback tabs mapping to defaultForm, deduplicates identical alternate form, and creates stub move.
	lsSvc := NewLearnsetSyncWithRepo(mockLearnsetRepo{repo}, &mockLearnsetSrc{
		byDexGen: map[int]map[int]map[string][]wiki52poke.LearnsetEntry{
			26: {
				99: {
					"雷丘": {
						{MoveNameZh: "十万伏特", LearnMethod: "level-up", Level: intPtr(1)},
						{MoveNameZh: "冠军专属招式", LearnMethod: "tm", TMNumber: "TM999"},
					},
					// Another generic/unmapped tab falling back to default form should merge distinct moves, not be dropped!
					"其他版本": {
						{MoveNameZh: "十万伏特", LearnMethod: "level-up", Level: intPtr(1)},
						{MoveNameZh: "电球", LearnMethod: "level-up", Level: intPtr(12)},
					},
					// Identical to merged default -> must be deduplicated out.
					"超级雷丘X": {
						{MoveNameZh: "十万伏特", LearnMethod: "level-up", Level: intPtr(1)},
						{MoveNameZh: "冠军专属招式", LearnMethod: "tm", TMNumber: "TM999"},
						{MoveNameZh: "电球", LearnMethod: "level-up", Level: intPtr(12)},
					},
				},
			},
		},
	})
	lsSum, err := lsSvc.Sync(context.Background(), LearnsetSyncRequest{DexNumbers: []int{26}, Generations: []int{99}})
	if err != nil || lsSum.RowsWritten != 3 {
		t.Fatalf("LearnsetSync unexpected: sum=%+v err=%v", lsSum, err)
	}
	if stub := repo.moves[store.StubMoveIDBase]; stub.NameZh != "冠军专属招式" && stub.NameZh != "电球" {
		t.Fatalf("expected stub move created at %d, got %+v", store.StubMoveIDBase, repo.moves)
	}
}

func TestSyncServicesEmitPerEntryErrorLogs(t *testing.T) {
	repo := newMockSyncRepo()
	abSrc := &mockAbilitySrc{
		list: []wiki52poke.AbilitySeed{
			{Number: intPtr(1), NameZh: "坏特性"},
			{Number: intPtr(2), NameZh: "好特性"},
		},
		details: map[string]*wiki52poke.AbilityPayload{
			"好特性": {Number: intPtr(2), NameZh: "好特性", NameEn: "Good Trait"},
		},
		errs: map[string]error{
			"坏特性": errors.New("upstream 502"),
		},
	}

	var logs []string
	abSvc := NewAbilitySyncWithRepo(repo, abSrc)
	abSvc.logf = func(format string, args ...any) {
		logs = append(logs, fmt.Sprintf(format, args...))
	}

	sum, err := abSvc.Sync(context.Background(), EntitySyncRequest{Mode: "missing"})
	if err != nil {
		t.Fatalf("unexpected top-level error: %v", err)
	}
	if sum.Upserted != 1 || len(sum.Errors) != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "[ABILITY-SYNC] [error] 坏特性: upstream 502") {
		t.Fatalf("expected per-entry error log, got:\n%s", joined)
	}
	if !strings.Contains(joined, "errors=1") {
		t.Fatalf("expected summary error count log, got:\n%s", joined)
	}
}

func TestMainlineFormTypeAndAbilityHistoryTimeline(t *testing.T) {
	// 1. Clefable: Normal (gen=0) -> Fairy (gen=6)
	clefTypes := buildMainlineFormTypeRows(1, "妖精", "", true, []wiki52poke.TypeChange{
		{BeforeGeneration: 6, PrimaryType: "一般"},
	})
	if len(clefTypes) != 2 ||
		clefTypes[0].Generation != 0 || clefTypes[0].TypeName != "一般" ||
		clefTypes[1].Generation != 6 || clefTypes[1].TypeName != "妖精" {
		t.Fatalf("unexpected Clefable type timeline: %+v", clefTypes)
	}

	// 2. Rotom: ApplyToAllForms=true skips default form (already Electric/Ghost) and writes Gen 0 + Gen 5 for Wash form
	rotomChange := []wiki52poke.TypeChange{
		{BeforeGeneration: 5, PrimaryType: "电", SecondaryType: "幽灵", ApplyToAllForms: true},
	}
	rotomDef := buildMainlineFormTypeRows(10, "电", "幽灵", true, rotomChange)
	if len(rotomDef) != 2 || rotomDef[0].Generation != 0 || rotomDef[1].Generation != 0 {
		t.Fatalf("default Rotom should remain single gen=0 slice, got %+v", rotomDef)
	}
	rotomWash := buildMainlineFormTypeRows(11, "电", "水", false, rotomChange)
	if len(rotomWash) != 4 ||
		rotomWash[0].Generation != 0 || rotomWash[1].TypeName != "幽灵" ||
		rotomWash[2].Generation != 5 || rotomWash[3].TypeName != "水" {
		t.Fatalf("unexpected Wash Rotom type timeline: %+v", rotomWash)
	}

	// 3. Gengar: normal ability Levitate (gen=0) -> Cursed Body (gen=7)
	gengarAbs := buildMainlineFormAbilityRows(20, []string{"咒术之躯"}, "", true, []wiki52poke.AbilityChange{
		{BeforeGeneration: 7, Ability: "飘浮", IsHidden: false},
	}, map[string]int{"飘浮": 26, "咒术之躯": 130})
	if len(gengarAbs) != 2 ||
		gengarAbs[0].Generation != 0 || gengarAbs[0].AbilityNameZh != "飘浮" || gengarAbs[0].IsHidden != 0 ||
		gengarAbs[1].Generation != 7 || gengarAbs[1].AbilityNameZh != "咒术之躯" || gengarAbs[1].IsHidden != 0 {
		t.Fatalf("unexpected Gengar ability timeline: %+v", gengarAbs)
	}

	// 4. Zapdos: hidden ability Lightning Rod (gen=0) -> Static (gen=6), preserving Pressure at both slices
	zapdosAbs := buildMainlineFormAbilityRows(30, []string{"压迫感"}, "静电", true, []wiki52poke.AbilityChange{
		{BeforeGeneration: 6, Ability: "避雷针", IsHidden: true},
	}, map[string]int{"压迫感": 46, "避雷针": 31, "静电": 9})
	if len(zapdosAbs) != 4 ||
		zapdosAbs[0].Generation != 0 || zapdosAbs[0].AbilityNameZh != "压迫感" || zapdosAbs[0].IsHidden != 0 ||
		zapdosAbs[1].Generation != 0 || zapdosAbs[1].AbilityNameZh != "避雷针" || zapdosAbs[1].IsHidden != 1 ||
		zapdosAbs[2].Generation != 6 || zapdosAbs[2].AbilityNameZh != "压迫感" || zapdosAbs[2].IsHidden != 0 ||
		zapdosAbs[3].Generation != 6 || zapdosAbs[3].AbilityNameZh != "静电" || zapdosAbs[3].IsHidden != 1 {
		t.Fatalf("unexpected Zapdos ability timeline: %+v", zapdosAbs)
	}
}

func TestPokemonSyncMissingModeFiltersAndUnknownAbilityBackfill(t *testing.T) {
	repo := newMockSyncRepo()
	repo.abilities[1] = store.AbilityModel{ID: 1, NameZh: "茂盛"}
	repo.pokemon[1] = store.PokemonModel{ID: 1, NameZh: "妙蛙种子"}

	pokeSrc := &mockPokemonSrc{
		list: []wiki52poke.PokemonSeed{
			{DexNumber: 1, NameZh: "妙蛙种子", NameEn: "Bulbasaur"},
			{DexNumber: 500, NameZh: "炎武王", NameEn: "Emboar"},
			{DexNumber: 1026, NameZh: "新草主", NameEn: "Gen10Grass"},
			{DexNumber: 1027, NameZh: "新电主", NameEn: "Gen10Electric"},
		},
		details: map[int]*wiki52poke.PokemonPayload{
			500: {
				DexNumber: 500, NameZh: "炎武王", NameEn: "Emboar", IntroducedGeneration: intPtr(5),
				Forms: []wiki52poke.FormPayload{{
					FormType: "default", FormCategory: "default", NameZh: "炎武王", DisplayNameZh: "炎武王",
					NameEn: "Emboar", IsDefault: true, PrimaryType: "火", Abilities: []string{"茂盛"},
				}},
			},
			1026: {
				DexNumber: 1026, NameZh: "新草主", NameEn: "Gen10Grass", IntroducedGeneration: intPtr(10),
				Forms: []wiki52poke.FormPayload{{
					FormType: "default", FormCategory: "default", NameZh: "新草主", DisplayNameZh: "新草主",
					NameEn: "Gen10Grass", IsDefault: true, PrimaryType: "草", Abilities: []string{"茂盛"},
				}},
			},
			1027: {
				DexNumber: 1027, NameZh: "新电主", NameEn: "Gen10Electric", IntroducedGeneration: intPtr(10),
				Forms: []wiki52poke.FormPayload{{
					FormType: "default", FormCategory: "default", NameZh: "新电主", DisplayNameZh: "新电主",
					NameEn: "Gen10Electric", IsDefault: true, PrimaryType: "电", Abilities: []string{"雷霆跃迁"},
				}},
			},
		},
	}

	pokeSvc := NewPokemonSyncWithRepo(mockPokemonRepo{repo}, pokeSrc)

	// missing + startDex=1026 must intersect missing species with StartDex (excluding missing #500).
	sum1, err := pokeSvc.Sync(context.Background(), PokemonSyncRequest{Mode: "missing", StartDex: 1026})
	if err != nil {
		t.Fatalf("missing+startDex sync: %v", err)
	}
	if len(sum1.SyncedDexNumbers) != 2 || sum1.SyncedDexNumbers[0] != 1026 || sum1.SyncedDexNumbers[1] != 1027 {
		t.Fatalf("expected SyncedDexNumbers=[1026 1027], got %v", sum1.SyncedDexNumbers)
	}
	if len(sum1.UnknownAbilities) != 1 || sum1.UnknownAbilities[0] != "雷霆跃迁" {
		t.Fatalf("expected UnknownAbilities=[雷霆跃迁], got %v", sum1.UnknownAbilities)
	}
	if len(sum1.UnknownAbilityDexNumbers) != 1 || sum1.UnknownAbilityDexNumbers[0] != 1027 {
		t.Fatalf("expected UnknownAbilityDexNumbers=[1027], got %v", sum1.UnknownAbilityDexNumbers)
	}
	if _, exists := repo.pokemon[500]; exists {
		t.Fatal("missing mode with startDex=1026 must not sync #500")
	}

	// Re-running in missing mode after #1026/#1027 were inserted matches 0 (confirming why backfill must use targeted).
	abSvc := NewAbilitySyncWithRepo(repo, &mockAbilitySrc{
		details: map[string]*wiki52poke.AbilityPayload{
			"雷霆跃迁": {NameZh: "雷霆跃迁", NameEn: "Volt Surge", IntroducedGeneration: intPtr(10)},
		},
	})
	if _, err := abSvc.Sync(context.Background(), EntitySyncRequest{Mode: "targeted", Names: sum1.UnknownAbilities}); err != nil {
		t.Fatalf("ability backfill: %v", err)
	}
	sumMissingAgain, err := pokeSvc.Sync(context.Background(), PokemonSyncRequest{Mode: "missing", StartDex: 1026})
	if err != nil || sumMissingAgain.Matched != 0 || len(sumMissingAgain.SyncedDexNumbers) != 0 {
		t.Fatalf("expected 0 matched on second missing pass, got %+v err=%v", sumMissingAgain, err)
	}

	// Targeted re-sync of UnknownAbilityDexNumbers links ability_id cleanly.
	sumBackfill, err := pokeSvc.Sync(context.Background(), PokemonSyncRequest{
		Mode:       "targeted",
		DexNumbers: sum1.UnknownAbilityDexNumbers,
	})
	if err != nil || sumBackfill.Upserted != 1 || len(sumBackfill.UnknownAbilities) != 0 {
		t.Fatalf("targeted backfill unexpected: sum=%+v err=%v", sumBackfill, err)
	}
	var linked bool
	for _, f := range repo.forms {
		if f.PokemonID == 1027 {
			abs := repo.formAbs[f.ID]
			if len(abs) == 1 && abs[0].AbilityID != nil && *abs[0].AbilityID > 0 {
				linked = true
			}
		}
	}
	if !linked {
		t.Fatalf("expected #1027 form ability_id linked after targeted backfill, forms=%+v formAbs=%+v", repo.forms, repo.formAbs)
	}
}
