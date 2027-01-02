package service

import (
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

func TestAssembleEvolutionSteps_SynthesizesMissingStage0RootWithImage(t *testing.T) {
	// Linear 3-stage chain stored as edges only (Bulbasaur -> Ivysaur -> Venusaur -> Mega Venusaur).
	steps := []store.EvolutionChainModel{
		{FromPokemonID: intPtr(1), ToPokemonID: 2, Stage: 1, EvolutionLevel: intPtr(16)},
		{FromPokemonID: intPtr(2), ToPokemonID: 3, Stage: 2, EvolutionLevel: intPtr(32)},
		{FromPokemonID: intPtr(3), FromFormID: intPtr(30), ToPokemonID: 3, ToFormID: intPtr(31), Stage: 0, EvolutionMethod: strPtr("mega")},
	}
	pokeMap := map[int]pokemonBasicRow{
		1: {ID: 1, NameZh: "妙蛙种子"},
		2: {ID: 2, NameZh: "妙蛙草"},
		3: {ID: 3, NameZh: "妙蛙花"},
	}
	defForms := map[int]formBasicRow{
		1: {ID: 10, PokemonID: 1, IsDefault: true},
		2: {ID: 20, PokemonID: 2, IsDefault: true},
		3: {ID: 30, PokemonID: 3, IsDefault: true},
	}
	formMap := map[int]formBasicRow{
		30: {ID: 30, PokemonID: 3, NameZh: "妙蛙花", IsDefault: true},
		31: {ID: 31, PokemonID: 3, NameZh: "超级妙蛙花", DisplayNameZh: "超级妙蛙花", IsDefault: false},
	}
	typeMap := map[int][]string{
		10: {"草", "毒"},
		20: {"草", "毒"},
		30: {"草", "毒"},
		31: {"草", "毒"},
	}
	imgMap := map[int]*ImageAsset{
		10: {URL: "https://example.com/bulbasaur.png"},
		20: {URL: "https://example.com/ivysaur.png"},
		30: {URL: "https://example.com/venusaur.png"},
		31: {URL: "https://example.com/mega-venusaur.png"},
	}

	got := assembleEvolutionSteps(steps, pokeMap, defForms, formMap, typeMap, imgMap)

	// Expect 1 synthesized stage=0 root (Bulbasaur) + 3 original edges (Venusaur Mega must NOT synthesize a second root).
	if len(got) != 4 {
		t.Fatalf("expected 4 steps (1 root + 3 edges), got %d: %+v", len(got), got)
	}

	root := got[0]
	if root.FromPokemonID != nil || root.ToPokemonID != 1 || root.Stage != 0 {
		t.Fatalf("unexpected synthesized root: %+v", root)
	}
	if root.ToNameZh != "妙蛙种子" || root.ToImage == nil || root.ToImage.URL != "https://example.com/bulbasaur.png" {
		t.Fatalf("expected root image and name, got %+v", root)
	}
	if len(root.ToTypes) != 2 || root.ToTypes[0] != "草" {
		t.Fatalf("expected root types [草 毒], got %v", root.ToTypes)
	}

	edge1 := got[1]
	if edge1.FromImage == nil || edge1.FromImage.URL != "https://example.com/bulbasaur.png" {
		t.Fatalf("expected edge1.FromImage populated, got %+v", edge1.FromImage)
	}
	if len(edge1.FromTypes) != 2 || edge1.FromTypes[0] != "草" {
		t.Fatalf("expected edge1.FromTypes populated, got %v", edge1.FromTypes)
	}
}

func TestAssembleEvolutionSteps_DoesNotDuplicateExplicitRootAndPreservesRegionalForm(t *testing.T) {
	// Chain with explicit stage=0 root for Kantonian Vulpix AND an Alolan Vulpix -> Alolan Ninetales edge.
	steps := []store.EvolutionChainModel{
		{FromPokemonID: nil, ToPokemonID: 37, Stage: 0},
		{FromPokemonID: intPtr(37), ToPokemonID: 38, Stage: 1},
		{FromPokemonID: intPtr(37), FromFormID: intPtr(372), ToPokemonID: 38, ToFormID: intPtr(382), Stage: 1},
	}
	pokeMap := map[int]pokemonBasicRow{
		37: {ID: 37, NameZh: "六尾"},
		38: {ID: 38, NameZh: "九尾"},
	}
	defForms := map[int]formBasicRow{
		37: {ID: 371, PokemonID: 37, IsDefault: true},
		38: {ID: 381, PokemonID: 38, IsDefault: true},
	}
	formMap := map[int]formBasicRow{
		372: {ID: 372, PokemonID: 37, NameZh: "阿罗拉六尾", DisplayNameZh: "阿罗拉六尾", IsDefault: false},
		382: {ID: 382, PokemonID: 38, NameZh: "阿罗拉九尾", DisplayNameZh: "阿罗拉九尾", IsDefault: false},
	}
	typeMap := map[int][]string{
		371: {"火"},
		381: {"火"},
		372: {"冰"},
		382: {"冰", "妖精"},
	}
	imgMap := map[int]*ImageAsset{
		371: {URL: "https://example.com/vulpix.png"},
		381: {URL: "https://example.com/ninetales.png"},
		372: {URL: "https://example.com/vulpix-alola.png"},
		382: {URL: "https://example.com/ninetales-alola.png"},
	}

	got := assembleEvolutionSteps(steps, pokeMap, defForms, formMap, typeMap, imgMap)

	// Expect 1 synthesized root for Alolan Vulpix + 3 original steps (no duplicate for Kantonian Vulpix).
	if len(got) != 4 {
		t.Fatalf("expected 4 steps, got %d: %+v", len(got), got)
	}
	alolaRoot := got[0]
	if alolaRoot.FromPokemonID != nil || alolaRoot.ToPokemonID != 37 || alolaRoot.ToFormID == nil || *alolaRoot.ToFormID != 372 {
		t.Fatalf("expected synthesized Alolan Vulpix root, got %+v", alolaRoot)
	}
	if alolaRoot.ToFormName != "阿罗拉六尾" || alolaRoot.ToImage == nil || alolaRoot.ToImage.URL != "https://example.com/vulpix-alola.png" {
		t.Fatalf("expected Alolan Vulpix form metadata, got %+v", alolaRoot)
	}
	alolaEdge := got[3]
	if alolaEdge.FromFormName != "阿罗拉六尾" || alolaEdge.FromImage == nil || alolaEdge.FromImage.URL != "https://example.com/vulpix-alola.png" {
		t.Fatalf("expected Alolan edge fromFormName/fromImage, got %+v", alolaEdge)
	}
}

func TestDeriveDynamicFormChangeSteps_BranchingFamilyMultipleMegas(t *testing.T) {
	// Ralts (280) -> Kirlia (281) -> Gardevoir (282) / Gallade (475)
	// Both Mega Gardevoir and Mega Gallade must appear with bound Mega Stone conditions and stage=3.
	familyPIDs := []int{280, 281, 282, 475}
	speciesSteps := []store.EvolutionChainModel{
		{FromPokemonID: intPtr(280), ToPokemonID: 281, Stage: 1},
		{FromPokemonID: intPtr(281), ToPokemonID: 282, Stage: 2},
		{FromPokemonID: intPtr(281), ToPokemonID: 475, Stage: 2},
	}
	pokeMap := map[int]pokemonBasicRow{
		280: {ID: 280, NameZh: "拉鲁拉丝"},
		281: {ID: 281, NameZh: "奇鲁莉安"},
		282: {ID: 282, NameZh: "沙奈朵"},
		475: {ID: 475, NameZh: "艾路雷朵"},
	}
	defForms := map[int]formBasicRow{
		280: {ID: 2801, PokemonID: 280, IsDefault: true},
		281: {ID: 2811, PokemonID: 281, IsDefault: true},
		282: {ID: 2821, PokemonID: 282, IsDefault: true},
		475: {ID: 4751, PokemonID: 475, IsDefault: true},
	}
	formMap := map[int]formBasicRow{
		2801: defForms[280],
		2811: defForms[281],
		2821: defForms[282],
		2822: {ID: 2822, PokemonID: 282, FormType: "mega", FormCategory: "mega", NameZh: "超级沙奈朵", DisplayNameZh: "超级沙奈朵"},
		4751: defForms[475],
		4752: {ID: 4752, PokemonID: 475, FormType: "mega", FormCategory: "mega", NameZh: "超级艾路雷朵", DisplayNameZh: "超级艾路雷朵"},
	}
	formsByPID := map[int][]store.PokemonFormModel{
		280: {{ID: 2801, PokemonID: 280, FormType: "default", FormCategory: "default", NameZh: "拉鲁拉丝", IsDefault: 1}},
		281: {{ID: 2811, PokemonID: 281, FormType: "default", FormCategory: "default", NameZh: "奇鲁莉安", IsDefault: 1}},
		282: {
			{ID: 2821, PokemonID: 282, FormType: "default", FormCategory: "default", NameZh: "沙奈朵", IsDefault: 1},
			{ID: 2822, PokemonID: 282, FormType: "mega", FormCategory: "mega", NameZh: "超级沙奈朵", DisplayNameZh: strPtr("超级沙奈朵"), RequiredItemID: intPtr(657)},
		},
		475: {
			{ID: 4751, PokemonID: 475, FormType: "default", FormCategory: "default", NameZh: "艾路雷朵", IsDefault: 1},
			{ID: 4752, PokemonID: 475, FormType: "mega", FormCategory: "mega", NameZh: "超级艾路雷朵", DisplayNameZh: strPtr("超级艾路雷朵"), RequiredItemID: intPtr(756)},
		},
	}
	itemMap := map[int]itemBasicRow{
		657: {ID: 657, NameZh: "沙奈朵进化石"},
		756: {ID: 756, NameZh: "艾路雷朵进化石"},
	}

	fc := deriveDynamicFormChangeSteps(familyPIDs, speciesSteps, pokeMap, defForms, formMap, formsByPID, itemMap)
	if len(fc) != 2 {
		t.Fatalf("expected 2 dynamic Mega edges (Gardevoir + Gallade), got %d: %+v", len(fc), fc)
	}
	if fc[0].ToPokemonID != 282 || fc[0].ToFormID == nil || *fc[0].ToFormID != 2822 || fc[0].Stage != 3 || fc[0].FromFormID != nil || derefStr(fc[0].EvolutionItem) != "沙奈朵进化石" {
		t.Fatalf("unexpected Mega Gardevoir edge: %+v", fc[0])
	}
	if fc[1].ToPokemonID != 475 || fc[1].ToFormID == nil || *fc[1].ToFormID != 4752 || fc[1].Stage != 3 || fc[1].FromFormID != nil || derefStr(fc[1].EvolutionItem) != "艾路雷朵进化石" {
		t.Fatalf("unexpected Mega Gallade edge: %+v", fc[1])
	}
}

func TestDeriveDynamicFormChangeSteps_StandaloneSpeciesAndRegionalExclusion(t *testing.T) {
	// Standalone Mewtwo (150) has no evolution_chains rows, only Mega X/Y;
	// Standalone Necrozma (800) has fusion + ultra-burst;
	// Regional / Terastal forms must NOT generate form-change edges.
	pokeMap := map[int]pokemonBasicRow{
		150: {ID: 150, NameZh: "超梦"},
		800: {ID: 800, NameZh: "奈克洛兹玛"},
		132: {ID: 132, NameZh: "百变怪"},
	}
	defForms := map[int]formBasicRow{
		150: {ID: 1501, PokemonID: 150, IsDefault: true},
		800: {ID: 8001, PokemonID: 800, IsDefault: true},
		132: {ID: 1321, PokemonID: 132, IsDefault: true},
	}
	formMap := map[int]formBasicRow{
		1501: defForms[150],
		1502: {ID: 1502, PokemonID: 150, FormType: "mega-x", FormCategory: "mega", NameZh: "超级超梦X", DisplayNameZh: "超级超梦X"},
		1503: {ID: 1503, PokemonID: 150, FormType: "mega-y", FormCategory: "mega", NameZh: "超级超梦Y", DisplayNameZh: "超级超梦Y"},
		8001: defForms[800],
		8002: {ID: 8002, PokemonID: 800, FormType: "dusk-mane", FormCategory: "alternate", NameZh: "奈克洛兹玛(黄昏之鬃)", DisplayNameZh: "黄昏之鬃"},
		8003: {ID: 8003, PokemonID: 800, FormType: "ultra", FormCategory: "alternate", NameZh: "究极奈克洛兹玛", DisplayNameZh: "究极奈克洛兹玛"},
		1321: defForms[132],
	}
	formsByPID := map[int][]store.PokemonFormModel{
		150: {
			{ID: 1501, PokemonID: 150, FormType: "default", FormCategory: "default", NameZh: "超梦", IsDefault: 1},
			{ID: 1502, PokemonID: 150, FormType: "mega-x", FormCategory: "mega", NameZh: "超级超梦X", DisplayNameZh: strPtr("超级超梦X"), RequiredItemID: intPtr(662)},
			{ID: 1503, PokemonID: 150, FormType: "mega-y", FormCategory: "mega", NameZh: "超级超梦Y", DisplayNameZh: strPtr("超级超梦Y"), RequiredItemID: intPtr(663)},
			{ID: 1504, PokemonID: 150, FormType: "alola", FormCategory: "regional-alola", NameZh: "阿罗拉超梦"},
			{ID: 1505, PokemonID: 150, FormType: "tera", FormCategory: "terastal", NameZh: "太晶超梦"},
		},
		800: {
			{ID: 8001, PokemonID: 800, FormType: "default", FormCategory: "default", NameZh: "奈克洛兹玛", IsDefault: 1},
			{ID: 8002, PokemonID: 800, FormType: "dusk-mane", FormCategory: "alternate", NameZh: "奈克洛兹玛(黄昏之鬃)", DisplayNameZh: strPtr("黄昏之鬃")},
			{ID: 8003, PokemonID: 800, FormType: "ultra", FormCategory: "alternate", NameZh: "究极奈克洛兹玛", DisplayNameZh: strPtr("究极奈克洛兹玛")},
		},
		132: {
			{ID: 1321, PokemonID: 132, FormType: "default", FormCategory: "default", NameZh: "百变怪", IsDefault: 1},
		},
	}
	itemMap := map[int]itemBasicRow{
		662: {ID: 662, NameZh: "超梦进化石Ｘ"},
		663: {ID: 663, NameZh: "超梦进化石Ｙ"},
	}

	// Mewtwo: 2 Mega edges at stage=1 -> assembleEvolutionSteps synthesizes stage=0 Mewtwo root + 2 edges.
	mewtwoFC := deriveDynamicFormChangeSteps([]int{150}, nil, pokeMap, defForms, formMap, formsByPID, itemMap)
	if len(mewtwoFC) != 2 {
		t.Fatalf("expected 2 Mega edges for Mewtwo (excluding regional/tera), got %d: %+v", len(mewtwoFC), mewtwoFC)
	}
	assembled := assembleEvolutionSteps(mewtwoFC, pokeMap, defForms, formMap, map[int][]string{}, map[int]*ImageAsset{})
	if len(assembled) != 3 || assembled[0].FromPokemonID != nil || assembled[0].ToPokemonID != 150 || assembled[0].Stage != 0 {
		t.Fatalf("expected synthesized stage=0 root + 2 Mega edges for Mewtwo, got %+v", assembled)
	}
	if assembled[1].Stage != 1 || assembled[2].Stage != 1 {
		t.Fatalf("expected Mega edges at stage=1 for standalone Mewtwo, got %+v", assembled)
	}

	// Necrozma: 1 fusion + 1 ultra-burst.
	necFC := deriveDynamicFormChangeSteps([]int{800}, nil, pokeMap, defForms, formMap, formsByPID, itemMap)
	if len(necFC) != 2 || derefStr(necFC[0].EvolutionMethod) != "fusion" || derefStr(necFC[1].EvolutionMethod) != "ultra-burst" {
		t.Fatalf("expected fusion + ultra-burst for Necrozma, got %+v", necFC)
	}

	// Ditto: 0 form changes.
	dittoFC := deriveDynamicFormChangeSteps([]int{132}, nil, pokeMap, defForms, formMap, formsByPID, itemMap)
	if len(dittoFC) != 0 {
		t.Fatalf("expected 0 form changes for Ditto, got %+v", dittoFC)
	}
}

func TestDeriveDynamicFormChangeSteps_MatchesMultiBaseFormPostures(t *testing.T) {
	// Urshifu (892): Kubfu (891) -> Single Strike (default, stage=1) and Rapid Strike (8922, stage=1).
	// rapid-strike-gmax (8924) must attach to rapid-strike (8922) at stage=2, while gmax (8923) attaches to default (nil) at stage=2.
	familyPIDs := []int{891, 892}
	speciesSteps := []store.EvolutionChainModel{
		{FromPokemonID: intPtr(891), ToPokemonID: 892, Stage: 1},
		{FromPokemonID: intPtr(891), ToPokemonID: 892, ToFormID: intPtr(8922), Stage: 1},
	}
	pokeMap := map[int]pokemonBasicRow{
		891: {ID: 891, NameZh: "熊徒弟"},
		892: {ID: 892, NameZh: "武道熊师"},
	}
	defForms := map[int]formBasicRow{
		891: {ID: 8911, PokemonID: 891, IsDefault: true},
		892: {ID: 8921, PokemonID: 892, IsDefault: true},
	}
	formMap := map[int]formBasicRow{
		8911: defForms[891],
		8921: defForms[892],
		8922: {ID: 8922, PokemonID: 892, FormType: "rapid-strike", FormCategory: "alternate", NameZh: "武道熊师(连击流)", DisplayNameZh: "连击流"},
		8923: {ID: 8923, PokemonID: 892, FormType: "gmax", FormCategory: "gigantamax", NameZh: "武道熊师(超极巨化一击流)", DisplayNameZh: "超极巨化(一击流)"},
		8924: {ID: 8924, PokemonID: 892, FormType: "rapid-strike-gmax", FormCategory: "gigantamax", NameZh: "武道熊师(超极巨化连击流)", DisplayNameZh: "超极巨化(连击流)"},
	}
	formsByPID := map[int][]store.PokemonFormModel{
		891: {{ID: 8911, PokemonID: 891, FormType: "default", FormCategory: "default", NameZh: "熊徒弟", IsDefault: 1}},
		892: {
			{ID: 8921, PokemonID: 892, FormType: "default", FormCategory: "default", NameZh: "武道熊师", IsDefault: 1},
			{ID: 8922, PokemonID: 892, FormType: "rapid-strike", FormCategory: "alternate", NameZh: "武道熊师(连击流)", DisplayNameZh: strPtr("连击流")},
			{ID: 8923, PokemonID: 892, FormType: "gmax", FormCategory: "gigantamax", NameZh: "武道熊师(超极巨化一击流)", DisplayNameZh: strPtr("超极巨化(一击流)")},
			{ID: 8924, PokemonID: 892, FormType: "rapid-strike-gmax", FormCategory: "gigantamax", NameZh: "武道熊师(超极巨化连击流)", DisplayNameZh: strPtr("超极巨化(连击流)")},
		},
	}

	fc := deriveDynamicFormChangeSteps(familyPIDs, speciesSteps, pokeMap, defForms, formMap, formsByPID, nil)
	if len(fc) != 2 {
		t.Fatalf("expected 2 G-Max edges for Urshifu, got %d: %+v", len(fc), fc)
	}
	if fc[0].FromFormID != nil || *fc[0].ToFormID != 8923 || fc[0].Stage != 2 {
		t.Fatalf("expected default G-Max from nil -> 8923 at stage=2, got %+v", fc[0])
	}
	if fc[1].FromFormID == nil || *fc[1].FromFormID != 8922 || *fc[1].ToFormID != 8924 || fc[1].Stage != 2 {
		t.Fatalf("expected rapid-strike-gmax from 8922 -> 8924 at stage=2, got %+v", fc[1])
	}
}
