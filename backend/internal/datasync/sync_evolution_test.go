package datasync

import (
	"context"
	"errors"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

type countingEvolutionSrc struct {
	steps    map[int][]wiki52poke.EvolutionStep
	errs     map[int]error
	onFetch  func(dex int)
	fetchCnt int
}

func (c *countingEvolutionSrc) FetchEvolutionSteps(ctx context.Context, dexNumber int, _, _ string) ([]wiki52poke.EvolutionStep, error) {
	c.fetchCnt++
	if c.onFetch != nil {
		c.onFetch(dexNumber)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := c.errs[dexNumber]; err != nil {
		return nil, err
	}
	return c.steps[dexNumber], nil
}

func TestEvolutionSync_EmptyFilterDoesZeroFetchesAndZeroWrites(t *testing.T) {
	repo := newMockSyncRepo()
	repo.pokemon[6] = store.PokemonModel{ID: 6, NameZh: "喷火龙"}
	repo.forms[601] = store.PokemonFormModel{ID: 601, PokemonID: 6, FormType: "default", FormCategory: "default", NameZh: "喷火龙", IsDefault: 1}
	repo.forms[602] = store.PokemonFormModel{ID: 602, PokemonID: 6, FormType: "mega-x", FormCategory: "mega", NameZh: "超级喷火龙X", IsDefault: 0}

	src := &countingEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			6: {{FromName: "火恐龙", ToName: "喷火龙", Stage: 2}},
		},
	}
	svc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src)

	sum, err := svc.Sync(context.Background(), EvolutionSyncRequest{Names: []string{"不存在的宝可梦"}})
	if err != nil {
		t.Fatalf("Sync unexpected error: %v", err)
	}
	if sum.Matched != 0 || sum.ChainsUpdated != 0 || sum.StepsInserted != 0 {
		t.Fatalf("expected zero summary on empty filter hit, got %+v", sum)
	}
	if src.fetchCnt != 0 {
		t.Fatalf("expected 0 upstream fetches when filter matches 0 species, got %d", src.fetchCnt)
	}
	if repo.txCount != 0 || len(repo.evoChains) != 0 {
		t.Fatalf("expected 0 DB transactions/writes on empty filter hit, txCount=%d chains=%+v", repo.txCount, repo.evoChains)
	}
}

func TestEvolutionSync_CanonicalFamilyMergeAndLegacyCleanup(t *testing.T) {
	repo := newMockSyncRepo()
	repo.pokemon[280] = store.PokemonModel{ID: 280, NameZh: "拉鲁拉丝"}
	repo.pokemon[281] = store.PokemonModel{ID: 281, NameZh: "奇鲁莉安"}
	repo.pokemon[282] = store.PokemonModel{ID: 282, NameZh: "沙奈朵"}
	repo.pokemon[475] = store.PokemonModel{ID: 475, NameZh: "艾路雷朵"}

	repo.forms[2801] = store.PokemonFormModel{ID: 2801, PokemonID: 280, FormType: "default", FormCategory: "default", NameZh: "拉鲁拉丝", IsDefault: 1}
	repo.forms[2811] = store.PokemonFormModel{ID: 2811, PokemonID: 281, FormType: "default", FormCategory: "default", NameZh: "奇鲁莉安", IsDefault: 1}
	repo.forms[2821] = store.PokemonFormModel{ID: 2821, PokemonID: 282, FormType: "default", FormCategory: "default", NameZh: "沙奈朵", IsDefault: 1}
	repo.forms[4751] = store.PokemonFormModel{ID: 4751, PokemonID: 475, FormType: "default", FormCategory: "default", NameZh: "艾路雷朵", IsDefault: 1}

	// Seed legacy per-species duplicate chains under 282 and 475.
	repo.evoChains[282] = []store.EvolutionChainModel{{ChainID: 282, FromPokemonID: intPtr(281), ToPokemonID: 282, Stage: 2}}
	repo.evoChains[475] = []store.EvolutionChainModel{{ChainID: 475, FromPokemonID: intPtr(281), ToPokemonID: 475, Stage: 2}}

	// Sync #282 and #475: #282 returns sparse condition, #475 returns richer condition + full branching family.
	src := &countingEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			282: {
				{FromName: "拉鲁拉丝", ToName: "奇鲁莉安", Stage: 1, Method: "level-up", Level: intPtr(20)},
				{FromName: "奇鲁莉安", ToName: "沙奈朵", Stage: 2, Method: "other"},
				// Self-loop must be filtered out.
				{FromName: "沙奈朵", ToName: "沙奈朵", Stage: 0, Method: "mega"},
			},
			475: {
				{FromName: "拉鲁拉丝", ToName: "奇鲁莉安", Stage: 1, Method: "level-up", Level: intPtr(20), Condition: "等级20以上"},
				{FromName: "奇鲁莉安", ToName: "沙奈朵", Stage: 2, Method: "level-up", Level: intPtr(30), Condition: "等级30以上"},
				{FromName: "奇鲁莉安", ToName: "艾路雷朵", Stage: 2, Method: "item", Item: "觉醒之石", Condition: "雄性使用觉醒之石"},
			},
		},
	}
	svc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src)

	sum, err := svc.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{282, 475}})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if sum.Matched != 2 || sum.ChainsUpdated != 1 || sum.StepsInserted != 3 {
		t.Fatalf("expected 1 canonical family with 3 deduplicated edges, got %+v", sum)
	}
	if repo.txCount != 1 {
		t.Fatalf("expected single atomic transaction for merged family, got txCount=%d", repo.txCount)
	}
	if len(repo.evoChains) != 1 || len(repo.evoChains[280]) != 3 {
		t.Fatalf("expected only canonical chain_id=280 with 3 rows (legacy 282/475 cleaned), got %+v", repo.evoChains)
	}
	// Verify richer condition won deduplication for 281 -> 282.
	for _, r := range repo.evoChains[280] {
		if r.ToPokemonID == 282 && derefStr(r.EvolutionCondition) != "等级30以上" {
			t.Fatalf("expected richer condition retained for 281->282, got %+v", r)
		}
		if r.FromFormID != nil || r.ToFormID != nil {
			t.Fatalf("expected default form IDs normalized to nil, got %+v", r)
		}
	}
}

func TestEvolutionSync_ContextCancelMidFetchLeavesExistingChainsUntouched(t *testing.T) {
	repo := newMockSyncRepo()
	repo.pokemon[1] = store.PokemonModel{ID: 1, NameZh: "妙蛙种子"}
	repo.pokemon[2] = store.PokemonModel{ID: 2, NameZh: "妙蛙草"}
	repo.pokemon[3] = store.PokemonModel{ID: 3, NameZh: "妙蛙花"}
	repo.pokemon[4] = store.PokemonModel{ID: 4, NameZh: "小火龙"}
	repo.pokemon[5] = store.PokemonModel{ID: 5, NameZh: "火恐龙"}

	existing := []store.EvolutionChainModel{
		{ChainID: 1, FromPokemonID: intPtr(1), ToPokemonID: 2, Stage: 1},
		{ChainID: 1, FromPokemonID: intPtr(2), ToPokemonID: 3, Stage: 2},
	}
	repo.evoChains[1] = existing

	ctx, cancel := context.WithCancel(context.Background())
	src := &countingEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			1: {{FromName: "妙蛙种子", ToName: "妙蛙草", Stage: 1}},
			4: {{FromName: "小火龙", ToName: "火恐龙", Stage: 1}},
		},
		onFetch: func(dex int) {
			if dex == 1 {
				cancel()
			}
		},
	}
	svc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src)

	_, err := svc.Sync(ctx, EvolutionSyncRequest{DexNumbers: []int{1, 4}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if repo.txCount != 0 {
		t.Fatalf("expected 0 DB writes when canceled during fetch, got txCount=%d", repo.txCount)
	}
	if len(repo.evoChains[1]) != 2 {
		t.Fatalf("expected existing chain 1 preserved intact, got %+v", repo.evoChains[1])
	}
}

func TestEvolutionSync_CrossGenBabyAndDefaultFormNormalization(t *testing.T) {
	// Pichu (#172) -> Pikachu (#25) -> Raichu (#26) / Alolan Raichu (#26, alola)
	// Canonical chain_id must be min(pokemon_id) = 25, default form IDs must become nil,
	// and non-default regional form ID must be preserved.
	repo := newMockSyncRepo()
	repo.pokemon[25] = store.PokemonModel{ID: 25, NameZh: "皮卡丘"}
	repo.pokemon[26] = store.PokemonModel{ID: 26, NameZh: "雷丘"}
	repo.pokemon[172] = store.PokemonModel{ID: 172, NameZh: "皮丘"}

	repo.forms[2501] = store.PokemonFormModel{ID: 2501, PokemonID: 25, FormType: "default", FormCategory: "default", NameZh: "皮卡丘", IsDefault: 1}
	repo.forms[2601] = store.PokemonFormModel{ID: 2601, PokemonID: 26, FormType: "default", FormCategory: "default", NameZh: "雷丘", IsDefault: 1}
	alolaDisplay := "阿罗拉雷丘"
	repo.forms[2602] = store.PokemonFormModel{ID: 2602, PokemonID: 26, FormType: "alola", FormCategory: "regional-alola", NameZh: "雷丘(阿罗拉的样子)", DisplayNameZh: &alolaDisplay, IsDefault: 0}
	repo.forms[1721] = store.PokemonFormModel{ID: 1721, PokemonID: 172, FormType: "default", FormCategory: "default", NameZh: "皮丘", IsDefault: 1}

	src := &countingEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			172: {
				{FromName: "皮丘", FromForm: "default", ToName: "皮卡丘", ToForm: "default", Stage: 0, Method: "friendship"},
				{FromName: "皮卡丘", ToName: "雷丘", Stage: 0, Method: "item", Item: "雷之石"},
				{FromName: "皮卡丘", ToName: "雷丘", ToForm: "阿罗拉的样子", Stage: 0, Method: "item", Item: "雷之石"},
			},
		},
	}
	svc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src)

	sum, err := svc.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{172}})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if sum.ChainsUpdated != 1 || sum.StepsInserted != 3 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	rows := repo.evoChains[25]
	if len(rows) != 3 {
		t.Fatalf("expected canonical chain_id=25 with 3 rows, got %+v", repo.evoChains)
	}

	var sawPichu, sawDefaultRaichu, sawAlolaRaichu bool
	for _, r := range rows {
		switch {
		case *r.FromPokemonID == 172 && r.ToPokemonID == 25:
			sawPichu = true
			if r.Stage != 1 || r.FromFormID != nil || r.ToFormID != nil {
				t.Fatalf("unexpected Pichu->Pikachu edge: %+v", r)
			}
		case *r.FromPokemonID == 25 && r.ToPokemonID == 26 && r.ToFormID == nil:
			sawDefaultRaichu = true
			if r.Stage != 2 {
				t.Fatalf("expected BFS-normalized stage=2 for Pikachu->Raichu, got %+v", r)
			}
		case *r.FromPokemonID == 25 && r.ToPokemonID == 26 && r.ToFormID != nil && *r.ToFormID == 2602:
			sawAlolaRaichu = true
			if r.Stage != 2 {
				t.Fatalf("expected BFS-normalized stage=2 for Pikachu->Alolan Raichu, got %+v", r)
			}
		}
	}
	if !sawPichu || !sawDefaultRaichu || !sawAlolaRaichu {
		t.Fatalf("missing expected edges: pichu=%v defRaichu=%v alolaRaichu=%v rows=%+v", sawPichu, sawDefaultRaichu, sawAlolaRaichu, rows)
	}
}

func TestEvolutionSync_TargetedRegionalBranchPreservesSiblingBranches(t *testing.T) {
	// Existing DB already holds Johto branch: Wooper (#194) -> Quagsire (#195) under chain_id=194.
	// Targeted sync for Clodsire (#980) only parses Paldean Wooper (#194, paldea) -> Clodsire (#980).
	// Merge must preserve Wooper -> Quagsire while adding Paldean Wooper -> Clodsire under chain_id=194.
	repo := newMockSyncRepo()
	repo.pokemon[194] = store.PokemonModel{ID: 194, NameZh: "乌波"}
	repo.pokemon[195] = store.PokemonModel{ID: 195, NameZh: "沼王"}
	repo.pokemon[980] = store.PokemonModel{ID: 980, NameZh: "土王"}

	paldeaDisplay := "帕底亚乌波"
	repo.forms[1941] = store.PokemonFormModel{ID: 1941, PokemonID: 194, FormType: "default", FormCategory: "default", NameZh: "乌波", IsDefault: 1}
	repo.forms[1942] = store.PokemonFormModel{ID: 1942, PokemonID: 194, FormType: "paldea", FormCategory: "regional-paldea", NameZh: "乌波(帕底亚的样子)", DisplayNameZh: &paldeaDisplay, IsDefault: 0}
	repo.forms[1951] = store.PokemonFormModel{ID: 1951, PokemonID: 195, FormType: "default", FormCategory: "default", NameZh: "沼王", IsDefault: 1}
	repo.forms[9801] = store.PokemonFormModel{ID: 9801, PokemonID: 980, FormType: "default", FormCategory: "default", NameZh: "土王", IsDefault: 1}

	johtoCond := "等级20以上"
	repo.evoChains[194] = []store.EvolutionChainModel{
		{ChainID: 194, FromPokemonID: intPtr(194), ToPokemonID: 195, Stage: 1, SortOrder: 1, EvolutionCondition: &johtoCond},
	}

	src := &countingEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			980: {{FromName: "乌波", FromForm: "帕底亚的样子", ToName: "土王", Stage: 1, Method: "level-up", Level: intPtr(20), Condition: "等级20以上"}},
		},
	}
	svc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src)

	sum, err := svc.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{980}})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if sum.ChainsUpdated != 1 || sum.StepsInserted != 2 {
		t.Fatalf("expected merged chain with 2 edges, got %+v", sum)
	}
	rows := repo.evoChains[194]
	if len(repo.evoChains) != 1 || len(rows) != 2 {
		t.Fatalf("expected single canonical chain_id=194 with both Johto and Paldea branches, got %+v", repo.evoChains)
	}
	var sawQuagsire, sawClodsire bool
	for _, r := range rows {
		if *r.FromPokemonID == 194 && r.FromFormID == nil && r.ToPokemonID == 195 {
			sawQuagsire = true
		}
		if *r.FromPokemonID == 194 && r.FromFormID != nil && *r.FromFormID == 1942 && r.ToPokemonID == 980 {
			sawClodsire = true
		}
	}
	if !sawQuagsire || !sawClodsire {
		t.Fatalf("expected both Quagsire and Clodsire branches preserved, got %+v", rows)
	}
}

func TestEvolutionSync_IncrementalNewGenSubBranchKeepsCanonicalChainID(t *testing.T) {
	// Existing DB holds Ralts(280) -> Kirlia(281) -> Gardevoir(282) / Gallade(475) under chain_id=280.
	// Incremental sync only fetches new Gen 10 branch #1050 whose page only emits Kirlia(281) -> #1050.
	// Post-merge canonical chain_id MUST stay 280 (NOT shift to 281) and preserve all 3 existing edges.
	repo := newMockSyncRepo()
	repo.pokemon[280] = store.PokemonModel{ID: 280, NameZh: "拉鲁拉丝"}
	repo.pokemon[281] = store.PokemonModel{ID: 281, NameZh: "奇鲁莉安"}
	repo.pokemon[282] = store.PokemonModel{ID: 282, NameZh: "沙奈朵"}
	repo.pokemon[475] = store.PokemonModel{ID: 475, NameZh: "艾路雷朵"}
	repo.pokemon[1050] = store.PokemonModel{ID: 1050, NameZh: "新分支进化"}

	repo.evoChains[280] = []store.EvolutionChainModel{
		{ChainID: 280, FromPokemonID: intPtr(280), ToPokemonID: 281, Stage: 1},
		{ChainID: 280, FromPokemonID: intPtr(281), ToPokemonID: 282, Stage: 2},
		{ChainID: 280, FromPokemonID: intPtr(281), ToPokemonID: 475, Stage: 2},
	}

	src := &countingEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			1050: {{FromName: "奇鲁莉安", ToName: "新分支进化", Stage: 2, Method: "item", Item: "月之石"}},
		},
	}
	svc := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src)

	sum, err := svc.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{1050}})
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if sum.ChainsUpdated != 1 || sum.StepsInserted != 4 {
		t.Fatalf("expected merged family with 4 edges, got %+v", sum)
	}
	if len(repo.evoChains) != 1 || len(repo.evoChains[280]) != 4 {
		t.Fatalf("expected canonical chain_id=280 preserved with all 4 edges, got %+v", repo.evoChains)
	}
}

func TestEvolutionSync_PartialFetchErrorAndEdgeMetadataRefresh(t *testing.T) {
	// Batch sync [194, 980]: #194 fails with a transient upstream error, #980 succeeds with only
	// Paldean Wooper -> Clodsire. Existing Wooper -> Quagsire must remain intact.
	// Then a subsequent sync of #194 refreshes Wooper -> Quagsire condition while keeping Clodsire.
	repo := newMockSyncRepo()
	repo.pokemon[194] = store.PokemonModel{ID: 194, NameZh: "乌波"}
	repo.pokemon[195] = store.PokemonModel{ID: 195, NameZh: "沼王"}
	repo.pokemon[980] = store.PokemonModel{ID: 980, NameZh: "土王"}

	paldeaDisplay := "帕底亚乌波"
	repo.forms[1941] = store.PokemonFormModel{ID: 1941, PokemonID: 194, FormType: "default", FormCategory: "default", NameZh: "乌波", IsDefault: 1}
	repo.forms[1942] = store.PokemonFormModel{ID: 1942, PokemonID: 194, FormType: "paldea", FormCategory: "regional-paldea", NameZh: "乌波(帕底亚的样子)", DisplayNameZh: &paldeaDisplay, IsDefault: 0}

	oldCond := "旧条件"
	repo.evoChains[194] = []store.EvolutionChainModel{
		{ChainID: 194, FromPokemonID: intPtr(194), ToPokemonID: 195, Stage: 1, EvolutionCondition: &oldCond},
	}

	src1 := &countingEvolutionSrc{
		errs: map[int]error{194: errors.New("503 upstream timeout")},
		steps: map[int][]wiki52poke.EvolutionStep{
			980: {{FromName: "乌波", FromForm: "帕底亚的样子", ToName: "土王", Stage: 1, Method: "level-up", Level: intPtr(20), Condition: "等级20以上"}},
		},
	}
	svc1 := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src1)
	sum1, err := svc1.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{194, 980}})
	if err != nil {
		t.Fatalf("Sync1 unexpected fatal err: %v", err)
	}
	if len(sum1.Errors) != 1 || len(repo.evoChains[194]) != 2 {
		t.Fatalf("expected 1 fetch error and both branches intact in chain 194, sum=%+v chains=%+v", sum1, repo.evoChains)
	}

	// Now refresh #194 with updated condition for Wooper -> Quagsire: must update 194->195 and keep 194(paldea)->980.
	src2 := &countingEvolutionSrc{
		steps: map[int][]wiki52poke.EvolutionStep{
			194: {{FromName: "乌波", ToName: "沼王", Stage: 1, Method: "level-up", Level: intPtr(20), Condition: "新条件：等级20以上"}},
		},
	}
	svc2 := NewEvolutionSyncWithRepo(mockEvolutionRepo{repo}, src2)
	if _, err := svc2.Sync(context.Background(), EvolutionSyncRequest{DexNumbers: []int{194}}); err != nil {
		t.Fatalf("Sync2 failed: %v", err)
	}
	if len(repo.evoChains[194]) != 2 {
		t.Fatalf("expected both branches retained after refreshing #194, got %+v", repo.evoChains[194])
	}
	for _, r := range repo.evoChains[194] {
		if r.ToPokemonID == 195 && derefStr(r.EvolutionCondition) != "新条件：等级20以上" {
			t.Fatalf("expected refreshed condition on 194->195, got %+v", r)
		}
	}
}

func TestFilterPokemonModelsFailsClosedOnInvalidNonEmptyFilters(t *testing.T) {
	pokes := []store.PokemonModel{
		{ID: 1, NameZh: "妙蛙种子"},
		{ID: 25, NameZh: "皮卡丘"},
	}

	if got := filterPokemonModels(pokes, []int{0, -5}, nil, 0, 0, 0); len(got) != 0 {
		t.Fatalf("expected 0 matches for all-invalid dexNumbers, got %+v", got)
	}
	if got := filterPokemonModels(pokes, nil, []string{"  ", "\t"}, 0, 0, 0); len(got) != 0 {
		t.Fatalf("expected 0 matches for blank-only names, got %+v", got)
	}
	if got := filterPokemonModels(pokes, nil, nil, 0, 0, 0); len(got) != 2 {
		t.Fatalf("expected all 2 species when truly unfiltered, got %+v", got)
	}
}
