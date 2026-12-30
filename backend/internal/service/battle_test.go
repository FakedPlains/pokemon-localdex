package service

import (
	"context"
	"strings"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

func TestBuildEngineRequestAndAssembleResult(t *testing.T) {
	ctx := context.Background()
	gen9 := 9

	bundle := &battleEntityBundle{
		forms: map[int]battleEntityNames{
			601: {PokemonID: 6, NameEn: "Charizard", NameZh: "喷火龙"},
		},
		defaultPoke: map[int]battleEntityNames{
			25:  {NameEn: "Pikachu", NameZh: "皮卡丘"},
			184: {NameEn: "Azumarill", NameZh: "玛力露丽"},
			9:   {NameEn: "Blastoise", NameZh: "水箭龟"},
		},
		abilities: map[int]battleEntityNames{
			37:  {NameEn: "Huge Power", NameZh: "大力士"},
			47:  {NameEn: "Thick Fat", NameZh: "厚脂肪"},
			181: {NameEn: "Tough Claws", NameZh: "硬爪"},
		},
		items: map[int]battleEntityNames{
			270: {NameEn: "Life Orb", NameZh: "生命宝珠"},
			640: {NameEn: "Assault Vest", NameZh: "突击背心"},
			184: {NameEn: "Occa Berry", NameZh: "巧可果"},
		},
		moves: map[int]battleEntityNames{
			85:  {NameEn: "Thunderbolt", NameZh: "十万伏特"},
			53:  {NameEn: "Flamethrower", NameZh: "喷射火焰"},
			453: {NameEn: "Aqua Jet", NameZh: "水流喷射"},
		},
	}

	// 1. Verify natureId -> Title Case English + ID-only assembly + Chinese description/breakdown
	input := DamageCalcInput{
		Generation: &gen9,
		Attacker: &PokemonCalcInput{
			PokemonID: "25",
			Level:     50,
			NatureID:  16, // 内敛 -> Modest
			ItemID:    "270",
			EVs:       &BattleStatsTable{SpA: intPtrVal(252)},
			TeraType:  4, // Electric (电)
		},
		Defender: &PokemonCalcInput{
			PokemonID: "6",
			FormID:    "601",
			Level:     50,
			NatureID:  13, // 认真 -> Serious
			ItemID:    "640",
		},
		Move: &MoveCalcInput{
			ID:     "85",
			IsCrit: true,
		},
		Field: &FieldCalcInput{
			GameType:     BattleGameTypeDoubles,
			Terrain:      1, // Electric (电气场地)
			AttackerSide: &SideInput{IsHelpingHand: true},
			DefenderSide: &SideInput{IsLightScreen: true},
		},
	}

	engReq, rc, err := buildEngineRequest(input, bundle)
	if err != nil {
		t.Fatalf("buildEngineRequest failed: %v", err)
	}
	if engReq.AtkNameEn != "Pikachu" || engReq.DefNameEn != "Charizard" || engReq.MoveNameEn != "Thunderbolt" {
		t.Fatalf("unexpected resolved engine names: %+v", engReq)
	}
	if engReq.AttackerOpts["nature"] != "Modest" {
		t.Fatalf("nature = %v, want Modest", engReq.AttackerOpts["nature"])
	}
	if engReq.FieldOpts["gameType"] != "Doubles" || engReq.FieldOpts["terrain"] != "Electric" {
		t.Fatalf("unexpected fieldOpts: %+v", engReq.FieldOpts)
	}

	engResp, err := battle.Eval(ctx, engReq)
	if err != nil {
		t.Fatalf("battle.Eval failed: %v", err)
	}

	rc.ItemMods = map[int]*damageModifierInfo{
		270: {Value: 1.3, EffectType: 202},
		640: {Value: 1.5, EffectType: 101, AffectedStat: intPtrVal(5)},
	}
	res := assembleCalcResult(engResp, rc)
	if res.Min <= 0 || res.Max < res.Min || len(res.DamageRolls) != 16 {
		t.Fatalf("unexpected calc result: %+v", res)
	}
	if !strings.Contains(res.DescriptionZh, "皮卡丘") || !strings.Contains(res.DescriptionZh, "喷火龙") || !strings.Contains(res.DescriptionZh, "十万伏特") {
		t.Fatalf("expected Chinese entity names resolved from IDs in descriptionZh, got: %q", res.DescriptionZh)
	}
	if !strings.Contains(res.DescriptionZh, "生命宝珠") || !strings.Contains(res.DescriptionZh, "突击背心") {
		t.Fatalf("expected Chinese item names resolved from IDs in descriptionZh, got: %q", res.DescriptionZh)
	}

	// Verify defender Assault Vest stat-multiply modifier direction is "reduce"
	foundAV := false
	for _, f := range res.Breakdown.Factors {
		if f.Category == "item" && f.Name == "突击背心" {
			foundAV = true
			if f.Effect != "reduce" || f.Value != "特防×1.5" {
				t.Fatalf("unexpected Assault Vest factor: %+v", f)
			}
		}
	}
	if !foundAV {
		t.Fatalf("expected Assault Vest factor in breakdown, got: %+v", res.Breakdown.Factors)
	}

	// 2. Missing entity ID returns clear Chinese error
	_, _, err = buildEngineRequest(DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{PokemonID: "999999"},
		Defender:   &PokemonCalcInput{PokemonID: "25"},
		Move:       &MoveCalcInput{ID: "85"},
	}, bundle)
	if err == nil || !strings.Contains(err.Error(), "未找到攻击方宝可梦") {
		t.Fatalf("expected missing attacker error, got: %v", err)
	}
}

func TestNatureIDMappingAndQuickKOHighlights(t *testing.T) {
	if got := natureIDToEn(3); got != "Adamant" {
		t.Fatalf("natureIDToEn(3) = %q, want Adamant", got)
	}
	if got := natureIDToEn(0); got != "Serious" {
		t.Fatalf("natureIDToEn(0) = %q, want Serious", got)
	}
	if got := natureIDToZh(11); got != "胆小" {
		t.Fatalf("natureIDToZh(11) = %q, want 胆小", got)
	}

	// Guaranteed OHKO
	rollsOHKO := []int{150, 152, 154, 156, 158, 160, 162, 164, 166, 168, 170, 172, 174, 176, 178, 180}
	ko1 := determineQuickKO(rollsOHKO, 150)
	if ko1 == nil || ko1.N != 1 || !ko1.Guaranteed || describeQuickKO(ko1) != "确定 OHKO" {
		t.Fatalf("unexpected guaranteed OHKO: %+v (%s)", ko1, describeQuickKO(ko1))
	}

	// Roll OHKO (half the rolls >= 166)
	koRoll := determineQuickKO(rollsOHKO, 166)
	if koRoll == nil || koRoll.N != 1 || koRoll.Guaranteed || koRoll.Percent == nil || *koRoll.Percent != 50.0 {
		t.Fatalf("unexpected roll OHKO: %+v", koRoll)
	}

	// Guaranteed 2HKO
	ko2 := determineQuickKO(rollsOHKO, 290)
	if ko2 == nil || ko2.N != 2 || !ko2.Guaranteed || describeQuickKO(ko2) != "确定 2HKO" {
		t.Fatalf("unexpected 2HKO: %+v", ko2)
	}

	// Zero damage -> nil ("无法击杀")
	if koZero := determineQuickKO([]int{0, 0, 0, 0}, 150); koZero != nil || describeQuickKO(koZero) != "无法击杀" {
		t.Fatalf("unexpected zero-damage KO: %+v", koZero)
	}

	// pickBestQuickMove prefers guaranteed OHKO over roll OHKO over 2HKO
	best := pickBestQuickMove([]QuickDamageMoveResult{
		{MoveID: 1, MoveName: "A", MaxPercent: 80, KoResult: ko2},
		{MoveID: 2, MoveName: "B", MaxPercent: 105, KoResult: koRoll},
		{MoveID: 3, MoveName: "C", MaxPercent: 120, KoResult: ko1},
	})
	if best == nil || best.MoveID != 3 {
		t.Fatalf("pickBestQuickMove = %+v, want MoveID 3", best)
	}

	// Summary counts
	rows := []QuickDamageRow{
		{Best: &QuickDamageMoveResult{KoResult: ko1}},
		{Best: &QuickDamageMoveResult{KoResult: koRoll}},
		{Best: &QuickDamageMoveResult{KoResult: ko2}},
		{Best: nil},
	}
	atkSummary, atkCounts := computeQuickSummary("atk", rows)
	if atkCounts.OHKO != 1 || atkCounts.Probable != 1 || atkCounts.Two != 1 || !strings.Contains(atkSummary, "确一 1") {
		t.Fatalf("unexpected atk summary: %q %+v", atkSummary, atkCounts)
	}
	defSummary, defCounts := computeQuickSummary("def", rows)
	if defCounts.Fatal != 1 || defCounts.Risk != 2 || defCounts.Safe != 1 || !strings.Contains(defSummary, "致命 1") {
		t.Fatalf("unexpected def summary: %q %+v", defSummary, defCounts)
	}
}

func TestBattleOwnershipStrictLookupAndMissingEntities(t *testing.T) {
	gen9 := 9
	bundle := &battleEntityBundle{
		forms: map[int]battleEntityNames{
			601: {PokemonID: 6, NameEn: "Charizard", NameZh: "喷火龙"},
		},
		defaultPoke: map[int]battleEntityNames{
			25: {PokemonID: 25, NameEn: "Pikachu", NameZh: "皮卡丘"},
		},
		abilities: map[int]battleEntityNames{
			37: {NameEn: "Huge Power", NameZh: "大力士"},
		},
		items: map[int]battleEntityNames{
			270: {NameEn: "Life Orb", NameZh: "生命宝珠"},
		},
		moves: map[int]battleEntityNames{
			85: {NameEn: "Thunderbolt", NameZh: "十万伏特"},
		},
	}

	// 1. Invalid formId must NOT silently fallback to defaultPoke
	_, _, err := buildEngineRequest(DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{PokemonID: "25", FormID: "999999"},
		Defender:   &PokemonCalcInput{PokemonID: "6", FormID: "601"},
		Move:       &MoveCalcInput{ID: "85"},
	}, bundle)
	if err == nil || !strings.Contains(err.Error(), "未找到攻击方形态") {
		t.Fatalf("expected invalid formId error without fallback, got: %v", err)
	}

	// 2. Mismatched formId -> pokemonId ownership rejected
	_, _, err = buildEngineRequest(DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{PokemonID: "25", FormID: "601"},
		Defender:   &PokemonCalcInput{PokemonID: "6", FormID: "601"},
		Move:       &MoveCalcInput{ID: "85"},
	}, bundle)
	if err == nil || !strings.Contains(err.Error(), "不属于宝可梦") {
		t.Fatalf("expected formId ownership mismatch error, got: %v", err)
	}

	// 3. Missing abilityId / itemId rejected instead of silently ignored
	_, _, err = buildEngineRequest(DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{PokemonID: "25", AbilityID: "999999"},
		Defender:   &PokemonCalcInput{PokemonID: "6", FormID: "601"},
		Move:       &MoveCalcInput{ID: "85"},
	}, bundle)
	if err == nil || !strings.Contains(err.Error(), "未找到攻击方特性") {
		t.Fatalf("expected missing ability error, got: %v", err)
	}
	_, _, err = buildEngineRequest(DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{PokemonID: "25"},
		Defender:   &PokemonCalcInput{PokemonID: "6", FormID: "601", ItemID: "888888"},
		Move:       &MoveCalcInput{ID: "85"},
	}, bundle)
	if err == nil || !strings.Contains(err.Error(), "未找到防守方道具") {
		t.Fatalf("expected missing item error, got: %v", err)
	}

	// 4. Numeric enum codes map directly to smogon-calc English options without string matching
	engReq, _, err := buildEngineRequest(DamageCalcInput{
		Generation: &gen9,
		Attacker: &PokemonCalcInput{
			PokemonID:   "25",
			Gender:      1,                     // M
			Status:      BattleStatusTox,       // tox
			ToxicCounter: 3,
			TeraType:    BattleTypeStellar,     // Stellar
			BoostedStat: BattleBoostedStatAuto, // auto
		},
		Defender: &PokemonCalcInput{PokemonID: "6", FormID: "601"},
		Move:     &MoveCalcInput{ID: "85", Overrides: &MoveOverrides{Type: 4, Category: 2}},
		Field: &FieldCalcInput{
			GameType:     BattleGameTypeDoubles,
			Weather:      1, // Sun
			Terrain:      1, // Electric
			AttackerSide: &SideInput{IsHelpingHand: true, IsSwitching: BattleSwitchingOut},
			DefenderSide: &SideInput{IsLightScreen: true, Spikes: 2, IsSwitching: BattleSwitchingIn},
		},
	}, bundle)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if engReq.FieldOpts["weather"] != "Sun" || engReq.FieldOpts["terrain"] != "Electric" || engReq.FieldOpts["gameType"] != "Doubles" {
		t.Fatalf("expected numeric weather/terrain/gameType mapping, got %+v", engReq.FieldOpts)
	}
	if engReq.AttackerOpts["status"] != "tox" || engReq.AttackerOpts["toxicCounter"] != 3 ||
		engReq.AttackerOpts["teraType"] != "Stellar" || engReq.AttackerOpts["gender"] != "M" ||
		engReq.AttackerOpts["boostedStat"] != "auto" {
		t.Fatalf("expected numeric pokemon enum mapping, got %+v", engReq.AttackerOpts)
	}
	if _, ok := engReq.FieldOpts["defenderSide"].(map[string]any); !ok {
		t.Fatalf("expected defenderSide to be map[string]any, got %T", engReq.FieldOpts["defenderSide"])
	}
}

func TestQuickKOStatefulMechanicsRankingAndErrorSummary(t *testing.T) {
	// 1. Focus Sash prevents OHKO -> guaranteed 2HKO
	sashKO := evaluateQuickKO(&battle.EngineResponse{
		Min: 200, Max: 240, DefenderHP: 150,
		DamageRolls: []int{200, 202, 204, 206, 208, 210, 212, 214, 216, 218, 220, 222, 224, 226, 228, 240},
		MoveHits:    1,
	}, quickKOContext{DefItemEn: "Focus Sash", MoveNameEn: "Thunderbolt"})
	if sashKO == nil || sashKO.N != 2 || !sashKO.Guaranteed {
		t.Fatalf("Focus Sash should turn OHKO into guaranteed 2HKO, got: %+v", sashKO)
	}

	// 2. Multiscale halves hit 1 only; hit 2 deals full damage -> guaranteed 2HKO (60 + 120 = 180 >= 160)
	msKO := evaluateQuickKO(&battle.EngineResponse{
		Min: 60, Max: 65, DefenderHP: 160,
		DamageRolls: []int{60, 60, 61, 61, 61, 62, 62, 62, 63, 63, 63, 64, 64, 64, 65, 65},
		MoveHits:    1,
	}, quickKOContext{DefAbilityEn: "Multiscale", MoveNameEn: "Ice Beam"})
	if msKO == nil || msKO.N != 2 || !msKO.Guaranteed {
		t.Fatalf("Multiscale should un-halve hit 2 for guaranteed 2HKO, got: %+v", msKO)
	}

	// 3. Sitrus Berry heals 25% HP once at <=50% -> turns 2HKO (85*2=170 >= 160) into 3HKO (160-85+40=115 > 85)
	sitrusKO := evaluateQuickKO(&battle.EngineResponse{
		Min: 85, Max: 85, DefenderHP: 160,
		DamageRolls: []int{85, 85, 85, 85, 85, 85, 85, 85, 85, 85, 85, 85, 85, 85, 85, 85},
		MoveHits:    1,
	}, quickKOContext{DefItemEn: "Sitrus Berry", MoveNameEn: "Earthquake"})
	if sitrusKO == nil || sitrusKO.N != 3 || !sitrusKO.Guaranteed {
		t.Fatalf("Sitrus Berry should turn 85-dmg vs 160HP into guaranteed 3HKO, got: %+v", sitrusKO)
	}

	// 4. pickBestQuickMove: N=150 damaging move beats immune/error, and higher KO percent wins tie
	pHigh, pLow := 87.5, 12.5
	bestChip := pickBestQuickMove([]QuickDamageMoveResult{
		{MoveID: 1, KoResult: nil, failed: true},
		{MoveID: 2, KoResult: nil},
		{MoveID: 3, MaxPercent: 0.7, KoResult: &QuickDamageKO{N: 150, Guaranteed: false}},
	})
	if bestChip == nil || bestChip.MoveID != 3 {
		t.Fatalf("expected N=150 damaging move to beat nil KoResult, got %+v", bestChip)
	}
	bestPct := pickBestQuickMove([]QuickDamageMoveResult{
		{MoveID: 10, MaxPercent: 55.0, KoResult: &QuickDamageKO{N: 2, Guaranteed: false, Percent: &pLow}},
		{MoveID: 11, MaxPercent: 54.0, KoResult: &QuickDamageKO{N: 2, Guaranteed: false, Percent: &pHigh}},
	})
	if bestPct == nil || bestPct.MoveID != 11 {
		t.Fatalf("expected higher KO percent to win over slightly higher maxPercent, got %+v", bestPct)
	}

	// 5. Failed / missing-usage rows must NOT be counted as Safe in def summary
	_, defCounts := computeQuickSummary("def", []QuickDamageRow{
		{Error: "无使用率配置"},
		{Best: &QuickDamageMoveResult{KoText: "未找到防守方宝可梦", failed: true}},
		{Best: &QuickDamageMoveResult{KoText: "无法击杀", KoResult: nil}}, // genuine immunity -> Safe
	})
	if defCounts.Safe != 1 {
		t.Fatalf("expected only genuine immune row counted as Safe (1), got %+v", defCounts)
	}
}

func TestChineseDescriptionAndBreakdownAccuracy(t *testing.T) {
	// 1. Negative EV ("0- Atk"), KO after clauses, and digit-containing entity names stay intact
	if got := evDescToZh("0- Atk"); got != "0- 攻击" {
		t.Fatalf("evDescToZh(0- Atk) = %q, want %q", got, "0- 攻击")
	}
	if got := translateKoChance("guaranteed OHKO after Stealth Rock"); got != "确定一击必杀（计入隐形岩后）" {
		t.Fatalf("translateKoChance(OHKO after SR) = %q", got)
	}
	if got := translateKoChance("68.8% chance to 2HKO after Leftovers recovery"); got != "68.8%概率两次击杀（计入吃剩的东西回复后）" {
		t.Fatalf("translateKoChance(2HKO after Leftovers) = %q", got)
	}

	desc := buildChineseDescription(&battle.EngineResponse{
		Min: 80, Max: 95, MinPercent: 50, MaxPercent: 59.4,
		KoText: "guaranteed 2HKO after Stealth Rock",
		RawDesc: battle.RawDesc{
			AttackEVs:    "0- Atk",
			MoveBP:       100,
			MoveType:     "Electric",
			DefenderTera: "Ground",
		},
	}, resolvedCalcContext{
		AtkNameZh:  "多边兽2",
		DefNameZh:  "基格尔德-10%形态",
		MoveNameZh: "1000万伏特",
	}, translateKoChance("guaranteed 2HKO after Stealth Rock"))
	if !strings.Contains(desc, "多边兽2") || !strings.Contains(desc, "基格尔德-10%形态") || !strings.Contains(desc, "1000万伏特") {
		t.Fatalf("entity names were mangled in Chinese description: %q", desc)
	}
	if !strings.Contains(desc, "0- 攻击") || !strings.Contains(desc, "确定两次击杀（计入隐形岩后）") {
		t.Fatalf("expected translated negative EV and KO clause, got: %q", desc)
	}

	// 2. Breakdown mechanics: Tera STAB + Adaptability (x2.25), Harsh Sunshine vs Water (x0),
	//    Gen 7 Terrain (x1.5), Grassy Terrain does NOT halve Earth Power, Gen 5 Crit (x2), DefenderTera
	bd1 := buildBreakdown(&battle.EngineResponse{
		MoveType:          "Water",
		MoveCategory:      "Special",
		AttackerTypes:     []string{"Water"},
		DefenderTypes:     []string{"Fire"},
		TypeEffectiveness: 2,
		HasStab:           true,
		RawDesc: battle.RawDesc{
			AttackerTera:    "Water",
			DefenderTera:    "Grass",
			AttackerAbility: "Adaptability",
			Weather:         "Harsh Sunshine",
			IsCritical:      true,
			IsBeadsOfRuin:   true,
		},
	}, resolvedCalcContext{Generation: 9, AtkAbilityEn: "Adaptability"})

	findFactor := func(bd DamageBreakdown, name string) *DamageFactor {
		for i := range bd.Factors {
			if bd.Factors[i].Name == name {
				return &bd.Factors[i]
			}
		}
		return nil
	}
	if f := findFactor(bd1, "本属性加成"); f == nil || f.Value != "×2.25" {
		t.Fatalf("expected Tera+Adaptability STAB ×2.25, got %+v", f)
	}
	if f := findFactor(bd1, "大日照"); f == nil || f.Value != "×0" {
		t.Fatalf("expected Harsh Sunshine vs Water ×0, got %+v", f)
	}
	if f := findFactor(bd1, "灾祸之珠"); f == nil || f.Value != "特防×0.75" {
		t.Fatalf("expected Beads of Ruin value 特防×0.75, got %+v", f)
	}
	if f := findFactor(bd1, "防守太晶(草)"); f == nil {
		t.Fatalf("expected DefenderTera factor, got %+v", bd1.Factors)
	}

	bdGen7 := buildBreakdown(&battle.EngineResponse{
		MoveType: "Ground",
		RawDesc:  battle.RawDesc{Terrain: "Grassy", IsCritical: true},
	}, resolvedCalcContext{Generation: 5, MoveNameEn: "Earth Power"})
	if f := findFactor(bdGen7, "青草场地"); f != nil {
		t.Fatalf("Grassy Terrain must NOT mark Earth Power as halved, got %+v", f)
	}
	if f := findFactor(bdGen7, "暴击"); f == nil || f.Value != "×2" {
		t.Fatalf("Gen 5 Crit should be ×2, got %+v", f)
	}

	// 3. evDescToZh handles non-31 IVs and Wonder Room/Power Trick swapped stats; koAfter handles Nightmare
	if got := evDescToZh("0- Atk 0 IVs"); got != "0- 攻击 0个体" {
		t.Fatalf("evDescToZh(0- Atk 0 IVs) = %q", got)
	}
	if got := evDescToZh("252+ Def (SpD)"); got != "252+ 防御(特防)" {
		t.Fatalf("evDescToZh(252+ Def (SpD)) = %q", got)
	}
	if got := evDescToZh("252+ Def (SpD) 0 IVs"); got != "252+ 防御(特防) 0个体" {
		t.Fatalf("evDescToZh(252+ Def (SpD) 0 IVs) = %q", got)
	}
	if got := translateKoChance("guaranteed 2HKO after Nightmare damage"); got != "确定两次击杀（计入噩梦伤害后）" {
		t.Fatalf("translateKoChance(Nightmare) = %q", got)
	}

	// 4. assembleCalcResult exposes Chinese runtime MoveType, MoveCategory, and structured KO fields
	koChance := 0.875
	assembled := assembleCalcResult(&battle.EngineResponse{
		Min: 120, Max: 145, DefenderHP: 160,
		MoveType: "Fairy", MoveCategory: "Special",
		KoText: "87.5% chance to OHKO after Stealth Rock", KoN: 1, KoChance: &koChance,
		RawDesc: battle.RawDesc{
			IsFriendGuard:       true,
			IsBattery:           true,
			IsDefenderDynamaxed: "gmax",
		},
	}, resolvedCalcContext{AtkNameZh: "仙子伊布", DefNameZh: "喷火龙", MoveNameZh: "巨声"})
	if assembled.MoveType != "妖精" || assembled.MoveCategory != "special" {
		t.Fatalf("expected MoveType=妖精 MoveCategory=special, got %q / %q", assembled.MoveType, assembled.MoveCategory)
	}
	if assembled.KoN != 1 || assembled.KoChance == nil || *assembled.KoChance != 0.875 || !strings.Contains(assembled.KoTextZh, "隐形岩") {
		t.Fatalf("expected structured KO fields populated, got n=%d chance=%v textZh=%q", assembled.KoN, assembled.KoChance, assembled.KoTextZh)
	}
	if !strings.Contains(assembled.DescriptionZh, "超极巨化") || !strings.Contains(assembled.DescriptionZh, "友情防守") {
		t.Fatalf("expected Gmax and Friend Guard in descriptionZh, got %q", assembled.DescriptionZh)
	}
	if f := findFactor(assembled.Breakdown, "友情防守"); f == nil || f.Value != "×0.75" {
		t.Fatalf("expected Friend Guard breakdown factor, got %+v", assembled.Breakdown.Factors)
	}
	if f := findFactor(assembled.Breakdown, "蓄电池"); f == nil || f.Value != "×1.3" {
		t.Fatalf("expected Battery breakdown factor, got %+v", assembled.Breakdown.Factors)
	}

	// 5. buildPokemonOpts defaults abilityOn to false (matching smogon-calc) unless explicitly enabled
	optsDefault := buildPokemonOpts(&PokemonCalcInput{PokemonID: "25"}, "Electromorphosis", "")
	if optsDefault["abilityOn"] != false {
		t.Fatalf("expected default abilityOn=false, got %v", optsDefault["abilityOn"])
	}
	onTrue := true
	optsOn := buildPokemonOpts(&PokemonCalcInput{PokemonID: "25", AbilityOn: &onTrue}, "Electromorphosis", "")
	if optsOn["abilityOn"] != true {
		t.Fatalf("expected explicit abilityOn=true, got %v", optsOn["abilityOn"])
	}

	// 6. Multiscale + 3-hit move scales turn 2 by 3/2.5 (1.2x), NOT 2.0x
	// Turn 1 total = 100 (0.5+1+1 = 2.5 hits); Turn 2 = 120 (3 hits); total 220 < 250 HP -> 3HKO (not 2HKO!)
	msMultiKO := evaluateQuickKO(&battle.EngineResponse{
		Min: 100, Max: 100, DefenderHP: 250,
		DamageRolls: []int{100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100},
		MoveHits:    3,
	}, quickKOContext{DefAbilityEn: "Multiscale", MoveNameEn: "Surging Strikes"})
	if msMultiKO == nil || msMultiKO.N != 3 || !msMultiKO.Guaranteed {
		t.Fatalf("Multiscale + 3-hit (100 dmg vs 250 HP) should be guaranteed 3HKO (100+120=220<250), got %+v", msMultiKO)
	}
}

func TestSingleCalcFocusSashAndSturdySurvival(t *testing.T) {
	ctx := context.Background()

	evalAndAssemble := func(req battle.EngineRequest, rc resolvedCalcContext) *DamageCalcResult {
		t.Helper()
		resp, err := battle.Eval(ctx, req)
		if err != nil {
			t.Fatalf("battle.Eval failed: %v", err)
		}
		return assembleCalcResult(resp, rc)
	}

	// 1. Full HP + Focus Sash turns guaranteed OHKO into guaranteed 2HKO while preserving overflow damage rolls
	sashRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}, "item": "Light Ball"},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash"},
		MoveNameEn:   "Thunderbolt",
	}, resolvedCalcContext{
		Generation: 9, AtkNameZh: "皮卡丘", DefNameZh: "暴鲤龙", MoveNameZh: "十万伏特", MoveNameEn: "Thunderbolt",
		AtkItemZh: "电气球", AtkItemEn: "Light Ball", DefItemZh: "气势披带", DefItemEn: "Focus Sash",
	})
	if !sashRes.SurvivesAtOneHP || sashRes.KoN != 2 || !sashRes.KoGuaranteed {
		t.Fatalf("expected Focus Sash 2HKO survival, got survives=%v koN=%d guar=%v koTextZh=%q",
			sashRes.SurvivesAtOneHP, sashRes.KoN, sashRes.KoGuaranteed, sashRes.KoTextZh)
	}
	if sashRes.Min <= sashRes.DefenderHP {
		t.Fatalf("expected overflow damage preserved (min=%d > defHP=%d)", sashRes.Min, sashRes.DefenderHP)
	}
	if !strings.Contains(sashRes.KoTextZh, "确定两次击杀") || !strings.Contains(sashRes.KoTextZh, "气势披带保留 1 HP") {
		t.Fatalf("unexpected Focus Sash koTextZh: %q", sashRes.KoTextZh)
	}
	if !strings.Contains(sashRes.DescriptionZh, "确定两次击杀") {
		t.Fatalf("expected descriptionZh to reflect Focus Sash 2HKO, got %q", sashRes.DescriptionZh)
	}
	foundSashFactor := false
	for _, f := range sashRes.Breakdown.Factors {
		if f.Category == "item" && f.Name == "气势披带" && f.Value == "满血留1HP" {
			foundSashFactor = true
		}
	}
	if !foundSashFactor {
		t.Fatalf("expected Focus Sash factor in breakdown, got %+v", sashRes.Breakdown.Factors)
	}

	// 2. Focus Sash + Sandstorm finishes off the 1 HP defender on turn 1 (still OHKO)
	sashSandRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}, "item": "Light Ball"},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash"},
		MoveNameEn:   "Thunderbolt",
		FieldOpts:    map[string]any{"weather": "Sand"},
	}, resolvedCalcContext{
		Generation: 9, AtkNameZh: "皮卡丘", DefNameZh: "暴鲤龙", MoveNameZh: "十万伏特", MoveNameEn: "Thunderbolt",
		DefItemZh: "气势披带", DefItemEn: "Focus Sash",
	})
	if !sashSandRes.SurvivesAtOneHP || sashSandRes.KoN != 1 || !sashSandRes.KoGuaranteed {
		t.Fatalf("expected Focus Sash + Sandstorm OHKO, got survives=%v koN=%d guar=%v koTextZh=%q",
			sashSandRes.SurvivesAtOneHP, sashSandRes.KoN, sashSandRes.KoGuaranteed, sashSandRes.KoTextZh)
	}
	if !strings.Contains(sashSandRes.KoTextZh, "确定一击必杀") || !strings.Contains(sashSandRes.KoTextZh, "沙暴伤害") {
		t.Fatalf("expected Sandstorm finish-off text, got %q", sashSandRes.KoTextZh)
	}

	// 3. Partial HP, Stealth Rock, Magic Room, Klutz, and multi-hit moves all prevent Focus Sash survival
	partialRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}, "item": "Light Ball"},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash", "curHP": 160},
		MoveNameEn:   "Thunderbolt",
	}, resolvedCalcContext{Generation: 9, DefItemZh: "气势披带", DefItemEn: "Focus Sash"})
	if partialRes.SurvivesAtOneHP || partialRes.KoN != 1 {
		t.Fatalf("partial HP must not trigger Focus Sash, got survives=%v koN=%d", partialRes.SurvivesAtOneHP, partialRes.KoN)
	}

	srRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}, "item": "Light Ball"},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash"},
		MoveNameEn:   "Thunderbolt",
		FieldOpts:    map[string]any{"defenderSide": map[string]any{"isSR": true}},
	}, resolvedCalcContext{Generation: 9, DefItemZh: "气势披带", DefItemEn: "Focus Sash"})
	if srRes.SurvivesAtOneHP || srRes.KoN != 1 || srRes.HazardDamage <= 0 {
		t.Fatalf("Stealth Rock must break Focus Sash, got survives=%v koN=%d hazard=%d", srRes.SurvivesAtOneHP, srRes.KoN, srRes.HazardDamage)
	}

	magicRoomRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}, "item": "Light Ball"},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash"},
		MoveNameEn:   "Thunderbolt",
		FieldOpts:    map[string]any{"isMagicRoom": true},
	}, resolvedCalcContext{Generation: 9, DefItemZh: "气势披带", DefItemEn: "Focus Sash", IsMagicRoom: true})
	if magicRoomRes.SurvivesAtOneHP || magicRoomRes.KoN != 1 {
		t.Fatalf("Magic Room must suppress Focus Sash, got survives=%v koN=%d", magicRoomRes.SurvivesAtOneHP, magicRoomRes.KoN)
	}

	multiHitRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Urshifu-Rapid-Strike",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"atk": 252}},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash"},
		MoveNameEn:   "Surging Strikes",
	}, resolvedCalcContext{Generation: 9, MoveNameEn: "Surging Strikes", DefItemZh: "气势披带", DefItemEn: "Focus Sash"})
	if multiHitRes.SurvivesAtOneHP || multiHitRes.MoveHits != 3 {
		t.Fatalf("Surging Strikes (3 hits) must break Focus Sash, got survives=%v hits=%d", multiHitRes.SurvivesAtOneHP, multiHitRes.MoveHits)
	}

	// 4. Knock Off removes item AFTER dealing damage, so Focus Sash still activates on hit 1
	knockOffSash := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Weavile",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"atk": 252}},
		DefNameEn:    "Alakazam",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash"},
		MoveNameEn:   "Knock Off",
	}, resolvedCalcContext{Generation: 9, MoveNameEn: "Knock Off", DefItemZh: "气势披带", DefItemEn: "Focus Sash"})
	if !knockOffSash.SurvivesAtOneHP || knockOffSash.KoN != 2 {
		t.Fatalf("Knock Off must still allow Focus Sash on hit 1, got survives=%v koN=%d", knockOffSash.SurvivesAtOneHP, knockOffSash.KoN)
	}

	// 5. Sturdy + Heavy-Duty Boots survives even with Stealth Rock, while Mold Breaker bypasses Sturdy
	sturdyBoots := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Garchomp",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"atk": 252}},
		DefNameEn:    "Magnezone",
		DefenderOpts: map[string]any{"level": 50, "ability": "Sturdy", "item": "Heavy-Duty Boots"},
		MoveNameEn:   "Earthquake",
		FieldOpts:    map[string]any{"defenderSide": map[string]any{"isSR": true}},
	}, resolvedCalcContext{Generation: 9, DefAbilityZh: "结实", DefAbilityEn: "Sturdy", DefItemEn: "Heavy-Duty Boots"})
	if !sturdyBoots.SurvivesAtOneHP || sturdyBoots.KoN != 2 || !strings.Contains(sturdyBoots.KoTextZh, "结实保留 1 HP") {
		t.Fatalf("expected Sturdy + Heavy-Duty Boots survival, got survives=%v koN=%d koTextZh=%q",
			sturdyBoots.SurvivesAtOneHP, sturdyBoots.KoN, sturdyBoots.KoTextZh)
	}

	moldBreakerVsSturdy := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Excadrill",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"atk": 252}, "ability": "Mold Breaker"},
		DefNameEn:    "Magnezone",
		DefenderOpts: map[string]any{"level": 50, "ability": "Sturdy"},
		MoveNameEn:   "Earthquake",
	}, resolvedCalcContext{Generation: 9, AtkAbilityEn: "Mold Breaker", DefAbilityZh: "结实", DefAbilityEn: "Sturdy"})
	if moldBreakerVsSturdy.SurvivesAtOneHP || moldBreakerVsSturdy.KoN != 1 {
		t.Fatalf("Mold Breaker must bypass Sturdy, got survives=%v koN=%d", moldBreakerVsSturdy.SurvivesAtOneHP, moldBreakerVsSturdy.KoN)
	}

	// 6. Recovery & Recoil formatting on DamageCalcResult
	drainRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Venusaur",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}},
		DefNameEn:    "Blastoise",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Giga Drain",
	}, resolvedCalcContext{Generation: 9, AtkNameZh: "妙蛙花", DefNameZh: "水箭龟", MoveNameZh: "终极吸取", MoveNameEn: "Giga Drain"})
	if drainRes.Recovery == nil || !strings.HasPrefix(drainRes.Recovery.TextZh, "回复 ") || drainRes.MovePower != 75 || drainRes.AttackerHP <= 0 {
		t.Fatalf("expected formatted Recovery + MovePower + AttackerHP, got rec=%+v bp=%v atkHP=%d",
			drainRes.Recovery, drainRes.MovePower, drainRes.AttackerHP)
	}

	recoilRes := evalAndAssemble(battle.EngineRequest{
		Generation:   9,
		AtkNameEn:    "Charizard",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"atk": 252}},
		DefNameEn:    "Blastoise",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Flare Blitz",
	}, resolvedCalcContext{Generation: 9, AtkNameZh: "喷火龙", DefNameZh: "水箭龟", MoveNameZh: "闪焰冲锋", MoveNameEn: "Flare Blitz"})
	if recoilRes.Recoil == nil || !strings.HasPrefix(recoilRes.Recoil.TextZh, "反伤 ") {
		t.Fatalf("expected formatted Recoil, got %+v", recoilRes.Recoil)
	}
}
