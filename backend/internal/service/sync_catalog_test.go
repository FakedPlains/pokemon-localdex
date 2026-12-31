package service

import (
	"context"
	"strings"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Shared In-Memory Catalog Sync Repo Mock ──

type mockCatalogSyncRepo struct {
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
	formChanges []store.EvolutionChainModel
	learnsets   map[int]map[int][]store.PokemonMoveModel // pokemonID -> gen -> rows

	nextItemID    int
	nextFieldID   int
	nextFormID    int
	nextUnnumAbID int
	nextUnnumMvID int
	nextStubMvID  int
	txCount       int
}

func newMockCatalogSyncRepo() *mockCatalogSyncRepo {
	return &mockCatalogSyncRepo{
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
func (m *mockCatalogSyncRepo) WithTx(_ context.Context, fn func(tx AbilitySyncRepo) error) error {
	m.txCount++
	return fn(m)
}

func (m *mockCatalogSyncRepo) ListAllAbilitiesForResolve(_ context.Context) ([]store.AbilityModel, error) {
	out := make([]store.AbilityModel, 0, len(m.abilities))
	for _, a := range m.abilities {
		out = append(out, a)
	}
	return out, nil
}

func (m *mockCatalogSyncRepo) UpsertAbility(_ context.Context, row *store.AbilityModel) (int, error) {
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
	row.ID = cp.ID
	return cp.ID, nil
}

func (m *mockCatalogSyncRepo) UpsertAbilityGenerationRecords(_ context.Context, abilityID int, rows []store.GenerationRecordUpsert) error {
	m.abilityGen[abilityID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// ItemSyncRepo adapter
type mockItemRepo struct{ *mockCatalogSyncRepo }

func (r mockItemRepo) WithTx(_ context.Context, fn func(tx ItemSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockCatalogSyncRepo) ListAllItemsForResolve(_ context.Context) ([]store.ItemModel, error) {
	out := make([]store.ItemModel, 0, len(m.items))
	for _, it := range m.items {
		out = append(out, it)
	}
	return out, nil
}

func (m *mockCatalogSyncRepo) UpsertItem(_ context.Context, row *store.ItemModel) (int, error) {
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

func (m *mockCatalogSyncRepo) UpsertItemGenerationRecords(_ context.Context, itemID int, rows []store.GenerationRecordUpsert) error {
	m.itemGen[itemID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// MoveSyncRepo adapter
type mockMoveRepo struct{ *mockCatalogSyncRepo }

func (r mockMoveRepo) WithTx(_ context.Context, fn func(tx MoveSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockCatalogSyncRepo) ListAllMovesForResolve(_ context.Context) ([]store.MoveModel, error) {
	out := make([]store.MoveModel, 0, len(m.moves))
	for _, mv := range m.moves {
		out = append(out, mv)
	}
	return out, nil
}

func (m *mockCatalogSyncRepo) UpsertMove(_ context.Context, row *store.MoveModel) (int, error) {
	cp := *row
	if cp.ID <= 0 {
		for _, mv := range m.moves {
			if mv.NameZh == cp.NameZh {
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
	row.ID = cp.ID
	return cp.ID, nil
}

func (m *mockCatalogSyncRepo) UpsertMoveGenerationRecords(_ context.Context, moveID int, rows []store.GenerationRecordUpsert) error {
	m.moveGen[moveID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// FieldEffectSyncRepo adapter
type mockFieldEffectRepo struct{ *mockCatalogSyncRepo }

func (r mockFieldEffectRepo) WithTx(_ context.Context, fn func(tx FieldEffectSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockCatalogSyncRepo) ListFieldEffects(_ context.Context, _ *int, _ string) ([]store.FieldEffectModel, error) {
	out := make([]store.FieldEffectModel, 0, len(m.fieldEffs))
	for _, f := range m.fieldEffs {
		out = append(out, f)
	}
	return out, nil
}

func (m *mockCatalogSyncRepo) UpsertFieldEffect(_ context.Context, row *store.FieldEffectModel) (int, error) {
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

func (m *mockCatalogSyncRepo) UpsertFieldEffectGenerationRecords(_ context.Context, feID int, rows []store.GenerationRecordUpsert) error {
	m.fieldEffGen[feID] = append([]store.GenerationRecordUpsert(nil), rows...)
	return nil
}

// PokemonSyncRepo adapter
type mockPokemonRepo struct{ *mockCatalogSyncRepo }

func (r mockPokemonRepo) WithTx(_ context.Context, fn func(tx PokemonSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockCatalogSyncRepo) ListAllPokemonForResolve(_ context.Context) ([]store.PokemonModel, error) {
	out := make([]store.PokemonModel, 0, len(m.pokemon))
	for _, p := range m.pokemon {
		out = append(out, p)
	}
	return out, nil
}

func (m *mockCatalogSyncRepo) ListFormsByPokemonID(_ context.Context, pokemonID int, _ bool) ([]store.PokemonFormModel, error) {
	var out []store.PokemonFormModel
	for _, f := range m.forms {
		if f.PokemonID == pokemonID {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *mockCatalogSyncRepo) BatchFindAbilityIDsByNameZh(_ context.Context, names []string) (map[string]int, error) {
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

func (m *mockCatalogSyncRepo) UpsertPokemon(_ context.Context, row *store.PokemonModel) (int, error) {
	m.pokemon[row.ID] = *row
	return row.ID, nil
}

func (m *mockCatalogSyncRepo) UpsertPokemonForm(_ context.Context, row *store.PokemonFormModel) (int, error) {
	cp := *row
	if cp.ID > 0 {
		prev := m.forms[cp.ID]
		// Preserve non-empty NameEn and RequiredItemID just like store.UpsertPokemonForm.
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

func (m *mockCatalogSyncRepo) UpsertPokemonFormStats(_ context.Context, rows []store.PokemonFormStatModel) error {
	for _, r := range rows {
		m.formStats[r.FormID] = append(m.formStats[r.FormID], r)
	}
	return nil
}

func (m *mockCatalogSyncRepo) UpsertPokemonFormTypes(_ context.Context, formID, gen int, gv string, rows []store.PokemonFormTypeModel) error {
	m.formTypes[formID] = append([]store.PokemonFormTypeModel(nil), rows...)
	return nil
}

func (m *mockCatalogSyncRepo) ReplacePokemonFormMainlineAbilities(_ context.Context, formID int, rows []store.PokemonFormAbilityModel) error {
	m.formAbs[formID] = append([]store.PokemonFormAbilityModel(nil), rows...)
	return nil
}

func (m *mockCatalogSyncRepo) UpsertPokemonFormImages(_ context.Context, rows []store.PokemonFormImageModel) error {
	for _, r := range rows {
		m.formImgs[r.FormID] = append(m.formImgs[r.FormID], r)
	}
	return nil
}

// FormItemSyncRepo adapter
type mockFormItemRepo struct{ *mockCatalogSyncRepo }

func (r mockFormItemRepo) WithTx(_ context.Context, fn func(tx FormItemSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockCatalogSyncRepo) ListAllPokemonFormsWithMeta(_ context.Context) ([]store.PokemonFormModel, error) {
	out := make([]store.PokemonFormModel, 0, len(m.forms))
	for _, f := range m.forms {
		out = append(out, f)
	}
	return out, nil
}

func (m *mockCatalogSyncRepo) UpdatePokemonFormRequiredItem(_ context.Context, formID, itemID int) error {
	f := m.forms[formID]
	v := itemID
	f.RequiredItemID = &v
	m.forms[formID] = f
	return nil
}

// EvolutionSyncRepo adapter
type mockEvolutionRepo struct{ *mockCatalogSyncRepo }

func (r mockEvolutionRepo) WithTx(_ context.Context, fn func(tx EvolutionSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockCatalogSyncRepo) ReplaceEvolutionChain(_ context.Context, chainID int, rows []store.EvolutionChainModel) (int, error) {
	m.evoChains[chainID] = append([]store.EvolutionChainModel(nil), rows...)
	return len(rows), nil
}

func (m *mockCatalogSyncRepo) UpsertFormChangeChainRow(_ context.Context, row *store.EvolutionChainModel) error {
	m.formChanges = append(m.formChanges, *row)
	return nil
}

// LearnsetSyncRepo adapter
type mockLearnsetRepo struct{ *mockCatalogSyncRepo }

func (r mockLearnsetRepo) WithTx(_ context.Context, fn func(tx LearnsetSyncRepo) error) error {
	r.txCount++
	return fn(r)
}

func (m *mockCatalogSyncRepo) ListAllPokemonFormsForResolve(_ context.Context) ([]store.PokemonFormModel, error) {
	return m.ListAllPokemonFormsWithMeta(context.Background())
}

func (m *mockCatalogSyncRepo) EnsureMovesByNameZh(_ context.Context, names []string) (map[string]int, error) {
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

func (m *mockCatalogSyncRepo) ReplacePokemonMovesForGeneration(_ context.Context, pokemonID, generation int, rows []store.PokemonMoveModel) (int, error) {
	if m.learnsets[pokemonID] == nil {
		m.learnsets[pokemonID] = map[int][]store.PokemonMoveModel{}
	}
	m.learnsets[pokemonID][generation] = append([]store.PokemonMoveModel(nil), rows...)
	return len(rows), nil
}

// ── Mock Sources ──

type mockAbilitySrc struct {
	list    []AbilitySeedInput
	details map[string]*AbilityDetailInput
}

func (s *mockAbilitySrc) FetchAbilityList(_ context.Context) ([]AbilitySeedInput, error) {
	return s.list, nil
}
func (s *mockAbilitySrc) FetchAbilityDetail(_ context.Context, seed AbilitySeedInput) (*AbilityDetailInput, error) {
	return s.details[seed.NameZh], nil
}

type mockItemSrc struct {
	list    []ItemSeedInput
	details map[string]*ItemDetailInput
}

func (s *mockItemSrc) FetchItemList(_ context.Context) ([]ItemSeedInput, error) { return s.list, nil }
func (s *mockItemSrc) FetchItemDetail(_ context.Context, seed ItemSeedInput) (*ItemDetailInput, error) {
	return s.details[seed.NameZh], nil
}

type mockMoveSrc struct {
	list    []MoveSeedInput
	details map[string]*MoveDetailInput
}

func (s *mockMoveSrc) FetchMoveList(_ context.Context) ([]MoveSeedInput, error) { return s.list, nil }
func (s *mockMoveSrc) FetchMoveDetail(_ context.Context, seed MoveSeedInput) (*MoveDetailInput, error) {
	return s.details[seed.NameZh], nil
}

type mockFieldEffectSrc struct {
	seeds   []FieldEffectSeedInput
	details map[string]*FieldEffectDetailInput
}

func (s *mockFieldEffectSrc) ListFieldEffectSeeds() []FieldEffectSeedInput { return s.seeds }
func (s *mockFieldEffectSrc) FetchFieldEffectDetail(_ context.Context, seed FieldEffectSeedInput) (*FieldEffectDetailInput, error) {
	return s.details[seed.Key], nil
}

type mockPokemonSrc struct {
	list    []PokemonSeedInput
	details map[int]*PokemonDetailInput
}

func (s *mockPokemonSrc) FetchPokemonList(_ context.Context) ([]PokemonSeedInput, error) {
	return s.list, nil
}
func (s *mockPokemonSrc) FetchPokemonDetail(_ context.Context, seed PokemonSeedInput, _ map[string]string) (*PokemonDetailInput, error) {
	return s.details[seed.DexNumber], nil
}

type mockFormItemSrc struct{ bindings []FormItemBindingInput }

func (s *mockFormItemSrc) FetchFormItemBindings(_ context.Context) ([]FormItemBindingInput, error) {
	return s.bindings, nil
}

type mockEvolutionSrc struct{ steps map[int][]EvolutionStepInput }

func (s *mockEvolutionSrc) FetchEvolutionSteps(_ context.Context, dex int, _, _ string) ([]EvolutionStepInput, error) {
	return s.steps[dex], nil
}

type mockLearnsetSrc struct {
	byDexGen map[int]map[int]map[string][]LearnsetEntryInput
}

func (s *mockLearnsetSrc) FetchLearnset(_ context.Context, dex int, _ string, gen int) (map[string][]LearnsetEntryInput, error) {
	if m := s.byDexGen[dex]; m != nil {
		return m[gen], nil
	}
	return nil, nil
}

// ── Unit Tests Covering All 8 Atomic Services ──

func TestAbilityItemMoveFieldEffectSyncServices(t *testing.T) {
	repo := newMockCatalogSyncRepo()
	repo.abilities[1] = store.AbilityModel{ID: 1, NameZh: "静电"}
	repo.items[501] = store.ItemModel{ID: 501, NameZh: "气势披带"}
	repo.moves[85] = store.MoveModel{ID: 85, NameZh: "十万伏特"}

	// 1. AbilitySync: missing mode inserts unnumbered Champions ability (>= 10001) + targeted fallback fetches unlisted ability.
	abSrc := &mockAbilitySrc{
		list: []AbilitySeedInput{
			{Number: intPtr(1), NameZh: "静电", IntroducedGeneration: intPtr(3)},
			{Number: nil, NameZh: "冠军之力", IntroducedGeneration: intPtr(99)},
		},
		details: map[string]*AbilityDetailInput{
			"冠军之力": {
				NameZh: "冠军之力", NameEn: "Champion Power", IntroducedGeneration: intPtr(99),
				Generations: []GenerationRecordInput{{Generation: 99, GameVersionCode: "CHAMP", Description: "Champions专属"}},
			},
			"未入表新特性": {
				NameZh: "未入表新特性", NameEn: "Unlisted Trait", IntroducedGeneration: intPtr(99),
			},
		},
	}
	abSvc := NewAbilitySyncWithRepo(repo, abSrc)
	abSum, err := abSvc.Sync(context.Background(), CatalogEntitySyncRequest{Mode: "missing"})
	if err != nil || abSum.Upserted != 1 || repo.abilities[store.UnnumberedAbilityIDBase].NameZh != "冠军之力" {
		t.Fatalf("AbilitySync missing unexpected: sum=%+v err=%v abilities=%+v", abSum, err, repo.abilities)
	}
	if len(repo.abilityGen[store.UnnumberedAbilityIDBase]) != 1 {
		t.Fatalf("expected Champions generation record persisted")
	}
	abSum2, err := abSvc.Sync(context.Background(), CatalogEntitySyncRequest{Names: []string{"未入表新特性"}})
	if err != nil || abSum2.Upserted != 1 || repo.abilities[store.UnnumberedAbilityIDBase+1].NameZh != "未入表新特性" {
		t.Fatalf("AbilitySync targeted fallback unexpected: sum=%+v err=%v", abSum2, err)
	}

	// 2. ItemSync: targeted fallback fetches brand-new Mega Stone not yet on item list page.
	itSrc := &mockItemSrc{
		list: []ItemSeedInput{{NameZh: "气势披带"}},
		details: map[string]*ItemDetailInput{
			"雷丘进化石Ｘ": {NameZh: "雷丘进化石Ｘ", NameEn: "Raichunite X", Category: "超级石"},
		},
	}
	itSvc := NewItemSyncWithRepo(mockItemRepo{repo}, itSrc)
	itSum, err := itSvc.Sync(context.Background(), CatalogEntitySyncRequest{Names: []string{"雷丘进化石Ｘ"}})
	if err != nil || itSum.Upserted != 1 || len(repo.items) != 2 {
		t.Fatalf("ItemSync targeted unexpected: sum=%+v err=%v items=%+v", itSum, err, repo.items)
	}

	// 3. MoveSync: refreshGen=10 syncs Gen 10 move + DryRun does zero writes.
	mvSrc := &mockMoveSrc{
		list: []MoveSeedInput{
			{Number: intPtr(85), NameZh: "十万伏特", IntroducedGeneration: intPtr(1)},
			{Number: intPtr(950), NameZh: "十代新招", IntroducedGeneration: intPtr(10)},
		},
		details: map[string]*MoveDetailInput{
			"十代新招": {Number: intPtr(950), NameZh: "十代新招", NameEn: "Gen10 Move", Type: "电", Category: "特殊", IntroducedGeneration: intPtr(10)},
		},
	}
	mvSvc := NewMoveSyncWithRepo(mockMoveRepo{repo}, mvSrc)
	beforeTx := repo.txCount
	drySum, err := mvSvc.Sync(context.Background(), CatalogEntitySyncRequest{RefreshGen: 10, DryRun: true})
	if err != nil || drySum.Upserted != 1 || repo.txCount != beforeTx {
		t.Fatalf("MoveSync dryRun unexpected: sum=%+v err=%v tx=%d->%d", drySum, err, beforeTx, repo.txCount)
	}
	mvSum, err := mvSvc.Sync(context.Background(), CatalogEntitySyncRequest{RefreshGen: 10})
	if err != nil || mvSum.Upserted != 1 || repo.moves[950].NameZh != "十代新招" {
		t.Fatalf("MoveSync refreshGen unexpected: sum=%+v err=%v moves=%+v", mvSum, err, repo.moves)
	}

	// 4. FieldEffectSync: missing mode inserts sun weather + generation records.
	feSrc := &mockFieldEffectSrc{
		seeds: []FieldEffectSeedInput{{Kind: 1, Key: "sun", NameZh: "大晴天", IntroducedGeneration: 2}},
		details: map[string]*FieldEffectDetailInput{
			"sun": {Kind: 1, Key: "sun", NameZh: "大晴天", NameEn: "Harsh Sunlight", Generations: []GenerationRecordInput{{Generation: 9, Description: "晴天描述"}}},
		},
	}
	feSvc := NewFieldEffectSyncWithRepo(mockFieldEffectRepo{repo}, feSrc)
	feSum, err := feSvc.Sync(context.Background(), CatalogEntitySyncRequest{Mode: "missing"})
	if err != nil || feSum.Upserted != 1 || len(repo.fieldEffs) != 1 || len(repo.fieldEffGen[1]) != 1 {
		t.Fatalf("FieldEffectSync unexpected: sum=%+v err=%v", feSum, err)
	}
}

func TestPokemonFormItemEvolutionLearnsetOrderedPipeline(t *testing.T) {
	repo := newMockCatalogSyncRepo()
	// Pre-seed existing Raichu with custom NameEn and RequiredItemID to verify non-destructive upsert.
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
	// Because PokemonSyncService stays single-responsibility, it reports UnknownAbilities instead of calling AbilitySource.
	pokeSrc := &mockPokemonSrc{
		list: []PokemonSeedInput{
			{DexNumber: 26, NameZh: "雷丘", NameEn: "Raichu"},
		},
		details: map[int]*PokemonDetailInput{
			26: {
				DexNumber: 26, NameZh: "雷丘", NameEn: "Raichu", IntroducedGeneration: intPtr(1),
				Forms: []PokemonFormInput{
					{
						FormType: "default", FormCategory: "default", NameZh: "雷丘", DisplayNameZh: "雷丘", NameEn: "",
						IsDefault: true, PrimaryType: "电", Abilities: []string{"静电"},
						StatVariants: []PokemonStatVariantInput{{Generation: 0, HP: 60, Atk: 90, Def: 55, SpA: 90, SpD: 80, Spe: 110}},
					},
					{
						FormType: "mega-x", FormCategory: "mega", NameZh: "超级雷丘X", DisplayNameZh: "超级雷丘X", NameEn: "Raichu-Mega-X",
						IsDefault: false, SortOrder: 1, PrimaryType: "电", Abilities: []string{"雷霆跃迁"},
						StatVariants: []PokemonStatVariantInput{{Generation: 99, GameVersionCode: "CHAMP", HP: 60, Atk: 130, Def: 75, SpA: 110, SpD: 90, Spe: 120}},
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
	// Existing default form preserved ID=2601, NameEn="Raichu", and RequiredItemID=501.
	if def := repo.forms[2601]; derefStr(def.NameEn) != "Raichu" || def.RequiredItemID == nil || *def.RequiredItemID != 501 {
		t.Fatalf("existing default form metadata was not preserved: %+v", def)
	}

	// Orchestrator runs AbilitySync for unknownAbilities, then re-runs PokemonSync to link ability_id cleanly.
	abSvc := NewAbilitySyncWithRepo(repo, &mockAbilitySrc{
		details: map[string]*AbilityDetailInput{
			"雷霆跃迁": {NameZh: "雷霆跃迁", NameEn: "Volt Surge", IntroducedGeneration: intPtr(99)},
		},
	})
	if _, err := abSvc.Sync(context.Background(), CatalogEntitySyncRequest{Names: pokeSum.UnknownAbilities}); err != nil {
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

	// Step 3: EvolutionSync writes Pikachu -> Raichu chain + Mega form-change row with bound item.
	evoSvc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, &mockEvolutionSrc{
		steps: map[int][]EvolutionStepInput{
			26: {{FromName: "皮卡丘", ToName: "雷丘", Stage: 1, Method: "item", Item: "雷之石"}},
		},
	})
	evoSum, err := evoSvc.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{26}})
	if err != nil || evoSum.ChainsUpdated != 1 || evoSum.StepsInserted != 1 || evoSum.FormChangesUpdated != 1 {
		t.Fatalf("EvolutionSync unexpected: sum=%+v err=%v", evoSum, err)
	}
	if len(repo.formChanges) != 1 || !strings.Contains(derefStr(repo.formChanges[0].EvolutionCondition), "雷丘进化石Ｘ") {
		t.Fatalf("expected Mega form change referencing bound item, got %+v", repo.formChanges)
	}

	// Step 4: LearnsetSync writes gen=99 Champions learnset, deduplicates identical alternate form, and creates move stub for new move.
	lsSvc := NewLearnsetSyncWithRepo(mockLearnsetRepo{repo}, &mockLearnsetSrc{
		byDexGen: map[int]map[int]map[string][]LearnsetEntryInput{
			26: {
				99: {
					"雷丘": {
						{MoveNameZh: "十万伏特", LearnMethod: "level-up", Level: intPtr(1)},
						{MoveNameZh: "冠军专属招式", LearnMethod: "tm", TMNumber: "TM999"},
					},
					// Identical to default -> must be deduplicated out.
					"超级雷丘X": {
						{MoveNameZh: "十万伏特", LearnMethod: "level-up", Level: intPtr(1)},
						{MoveNameZh: "冠军专属招式", LearnMethod: "tm", TMNumber: "TM999"},
					},
				},
			},
		},
	})
	lsSum, err := lsSvc.Sync(context.Background(), LearnsetSyncRequest{DexNumbers: []int{26}, Generations: []int{99}})
	if err != nil || lsSum.RowsWritten != 2 {
		t.Fatalf("LearnsetSync unexpected: sum=%+v err=%v", lsSum, err)
	}
	if stub := repo.moves[store.StubMoveIDBase]; stub.NameZh != "冠军专属招式" {
		t.Fatalf("expected stub move created at %d, got %+v", store.StubMoveIDBase, repo.moves)
	}
}
