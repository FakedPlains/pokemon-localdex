package service

import (
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

func TestSliceSpeedMetaByRankLimit(t *testing.T) {
	if got := sliceSpeedMetaByRankLimit(nil, 10); got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", got)
	}

	src := []ChampionsSpeedMetaEntry{
		{PokemonID: 1, FormID: 10, NameZh: "A", UsageRank: 1, BaseSpe: 100},
		{PokemonID: 1, FormID: 11, NameZh: "A", FormName: "超级A", UsageRank: 1, BaseSpe: 120, IsSecondaryForm: true},
		{PokemonID: 2, FormID: 20, NameZh: "B", UsageRank: 2, BaseSpe: 90},
		{PokemonID: 3, FormID: 30, NameZh: "C", UsageRank: 3, BaseSpe: 80},
	}

	sub := sliceSpeedMetaByRankLimit(src, 2)
	if len(sub) != 3 || sub[0].FormID != 10 || sub[1].FormID != 11 || sub[2].FormID != 20 {
		t.Fatalf("unexpected rank-limited slice: %#v", sub)
	}

	sub[0].NameZh = "MUTATED"
	if src[0].NameZh != "A" {
		t.Fatalf("sliceSpeedMetaByRankLimit aliased source slice")
	}
}

func TestResolveSpeedMetaForms_PrimaryAndSecondaryMegaSplit(t *testing.T) {
	baseCharizard := store.PokemonFormModel{ID: 600, PokemonID: 6, FormType: "default", NameZh: "喷火龙", IsDefault: 1}
	megaY := store.PokemonFormModel{ID: 601, PokemonID: 6, FormType: "mega-y", FormCategory: "mega", NameZh: "超级喷火龙Y", RequiredItemID: intPtr(701)}
	megaX := store.PokemonFormModel{ID: 602, PokemonID: 6, FormType: "mega-x", FormCategory: "mega", NameZh: "超级喷火龙X", RequiredItemID: intPtr(702)}

	baseGarchomp := store.PokemonFormModel{ID: 4450, PokemonID: 445, FormType: "default", NameZh: "烈咬陆鲨", IsDefault: 1}
	megaGarchomp := store.PokemonFormModel{ID: 4451, PokemonID: 445, FormType: "mega", FormCategory: "mega", NameZh: "超级烈咬陆鲨", RequiredItemID: intPtr(710)}

	itemFormMap := map[itemFormLookupKey][]store.PokemonFormModel{
		{pokemonID: 6, itemID: 701}:   {megaY},
		{pokemonID: 6, itemID: 702}:   {megaX},
		{pokemonID: 445, itemID: 710}: {megaGarchomp},
	}
	itemNames := map[int]string{
		701: "喷火龙进化石Y",
		702: "喷火龙进化石X",
		710: "烈咬陆鲨进化石",
		800: "生命宝珠",
	}

	// Case 1: #1 Mega Y (55%), #2 Mega X (34% >= 30%) -> primary Mega Y + split Mega X
	emitted := map[int]bool{}
	resDual := resolveSpeedMetaForms(
		baseCharizard,
		[]store.ChampionsUsageItemModel{
			{ItemID: 701, Rank: 1, Percentage: 55.2},
			{ItemID: 702, Rank: 2, Percentage: 34.4},
		},
		itemFormMap,
		itemNames,
		map[int]bool{600: true},
		emitted,
	)
	if len(resDual) != 2 || resDual[0].form.ID != 601 || resDual[1].form.ID != 602 || !resDual[1].isSecondary {
		t.Fatalf("unexpected dual mega resolution: %+v", resDual)
	}

	// Case 2: #1 normal item (48%), #2 Mega Stone (33% >= 30%) -> keep base + split Mega
	emitted = map[int]bool{}
	resSplit := resolveSpeedMetaForms(
		baseGarchomp,
		[]store.ChampionsUsageItemModel{
			{ItemID: 800, Rank: 1, Percentage: 48.0},
			{ItemID: 710, Rank: 2, Percentage: 33.1},
		},
		itemFormMap,
		itemNames,
		map[int]bool{4450: true},
		emitted,
	)
	if len(resSplit) != 2 || resSplit[0].form.ID != 4450 || resSplit[1].form.ID != 4451 || !resSplit[1].isSecondary {
		t.Fatalf("unexpected split resolution: %+v", resSplit)
	}

	// Case 3: #2 Mega Stone < 30% -> do NOT split
	emitted = map[int]bool{}
	resNoSplit := resolveSpeedMetaForms(
		baseGarchomp,
		[]store.ChampionsUsageItemModel{
			{ItemID: 800, Rank: 1, Percentage: 60.0},
			{ItemID: 710, Rank: 2, Percentage: 24.9},
		},
		itemFormMap,
		itemNames,
		map[int]bool{4450: true},
		emitted,
	)
	if len(resNoSplit) != 1 || resNoSplit[0].form.ID != 4450 {
		t.Fatalf("expected no split below 30%%, got %+v", resNoSplit)
	}

	// Case 4: Target Mega form already exists as an independent row -> do NOT duplicate
	emitted = map[int]bool{}
	resDedup := resolveSpeedMetaForms(
		baseGarchomp,
		[]store.ChampionsUsageItemModel{
			{ItemID: 710, Rank: 1, Percentage: 75.0},
		},
		itemFormMap,
		itemNames,
		map[int]bool{4450: true, 4451: true},
		emitted,
	)
	if len(resDedup) != 1 || resDedup[0].form.ID != 4450 {
		t.Fatalf("expected dedup to keep base form, got %+v", resDedup)
	}
}

func TestResolveSpeedMetaForms_MultiFormSharedMegaStone(t *testing.T) {
	// Floette Eternal Flower (non-default, no required_item_id) -> Mega Floette
	floetteEternal := store.PokemonFormModel{ID: 6701, PokemonID: 670, FormType: "eternal", NameZh: "花叶蒂（永恒之花）", IsDefault: 0}
	floetteMega := store.PokemonFormModel{ID: 6702, PokemonID: 670, FormType: "mega", FormCategory: "mega", NameZh: "超级花叶蒂", RequiredItemID: intPtr(2501)}

	// Tatsugiri: 3 postures share one Mega Stone
	tatCurly := store.PokemonFormModel{ID: 9780, PokemonID: 978, FormType: "default", NameZh: "米立龙（上弓姿势）", IsDefault: 1}
	tatDroopy := store.PokemonFormModel{ID: 9781, PokemonID: 978, FormType: "droopy", NameZh: "米立龙（下垂姿势）", IsDefault: 0}
	tatStretchy := store.PokemonFormModel{ID: 9782, PokemonID: 978, FormType: "stretchy", NameZh: "米立龙（平挺姿势）", IsDefault: 0}
	tatMegaCurly := store.PokemonFormModel{ID: 9783, PokemonID: 978, FormType: "curly-mega", FormCategory: "mega", NameZh: "超级米立龙（上弓姿势）", RequiredItemID: intPtr(2510)}
	tatMegaDroopy := store.PokemonFormModel{ID: 9784, PokemonID: 978, FormType: "droopy-mega", FormCategory: "mega", NameZh: "超级米立龙（下垂姿势）", RequiredItemID: intPtr(2510)}
	tatMegaStretchy := store.PokemonFormModel{ID: 9785, PokemonID: 978, FormType: "stretchy-mega", FormCategory: "mega", NameZh: "超级米立龙（平挺姿势）", RequiredItemID: intPtr(2510)}

	itemFormMap := map[itemFormLookupKey][]store.PokemonFormModel{
		{pokemonID: 670, itemID: 2501}: {floetteMega},
		{pokemonID: 978, itemID: 2510}: {tatMegaCurly, tatMegaDroopy, tatMegaStretchy},
	}
	itemNames := map[int]string{
		2501: "花叶蒂进化石",
		2510: "米立龙进化石",
	}

	resFloette := resolveSpeedMetaForms(
		floetteEternal,
		[]store.ChampionsUsageItemModel{{ItemID: 2501, Rank: 1, Percentage: 92.0}},
		itemFormMap,
		itemNames,
		map[int]bool{6701: true},
		map[int]bool{},
	)
	if len(resFloette) != 1 || resFloette[0].form.ID != 6702 {
		t.Fatalf("expected Eternal Floette -> Mega Floette (6702), got %+v", resFloette)
	}

	emittedTat := map[int]bool{}
	existingTat := map[int]bool{9780: true, 9781: true, 9782: true}
	stoneItems := []store.ChampionsUsageItemModel{{ItemID: 2510, Rank: 1, Percentage: 80.0}}

	rCurly := resolveSpeedMetaForms(tatCurly, stoneItems, itemFormMap, itemNames, existingTat, emittedTat)
	rDroopy := resolveSpeedMetaForms(tatDroopy, stoneItems, itemFormMap, itemNames, existingTat, emittedTat)
	rStretchy := resolveSpeedMetaForms(tatStretchy, stoneItems, itemFormMap, itemNames, existingTat, emittedTat)

	if len(rCurly) != 1 || rCurly[0].form.ID != 9783 {
		t.Fatalf("expected Curly -> Curly-Mega (9783), got %+v", rCurly)
	}
	if len(rDroopy) != 1 || rDroopy[0].form.ID != 9784 {
		t.Fatalf("expected Droopy -> Droopy-Mega (9784), got %+v", rDroopy)
	}
	if len(rStretchy) != 1 || rStretchy[0].form.ID != 9785 {
		t.Fatalf("expected Stretchy -> Stretchy-Mega (9785), got %+v", rStretchy)
	}
}

func TestRoundUsagePct(t *testing.T) {
	if got := roundUsagePct(68.44); got != 68.4 {
		t.Fatalf("roundUsagePct(68.44) = %v, want 68.4", got)
	}
	if got := roundUsagePct(68.46); got != 68.5 {
		t.Fatalf("roundUsagePct(68.46) = %v, want 68.5", got)
	}
}
