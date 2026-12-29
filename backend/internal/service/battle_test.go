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
			601: {NameEn: "Charizard", NameZh: "喷火龙"},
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
			TeraType:  "电",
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
			GameType:     "Doubles",
			Terrain:      "electric",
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
