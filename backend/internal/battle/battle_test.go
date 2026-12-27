package battle

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type mockLookup struct {
	withModifiers bool
}

var mockPokemonNames = map[string]string{
	"皮卡丘":  "Pikachu",
	"喷火龙":  "Charizard",
	"暴鲤龙":  "Gyarados",
	"水箭龟":  "Blastoise",
	"妙蛙种子": "Bulbasaur",
	"玛力露丽": "Azumarill",
	"冰鬼护":  "Glalie",
}

var mockEntityNames = map[string]map[string]string{
	"move": {
		"十万伏特": "Thunderbolt",
		"冲浪":   "Surf",
		"火焰放射": "Flamethrower",
		"飞叶快刀": "Razor Leaf",
		"龙爪":   "Dragon Claw",
		"水流喷射": "Aqua Jet",
		"气象球":  "Weather Ball",
	},
	"ability": {
		"硬爪":  "Tough Claws",
		"厚脂肪": "Thick Fat",
		"大力士": "Huge Power",
	},
	"item": {
		"命玉":   "Life Orb",
		"突击背心": "Assault Vest",
		"烛火果":  "Occa Berry",
		"讲究眼镜": "Choice Specs",
	},
}

func intPtr(v int) *int { return &v }

var mockModifiers = map[string]*DamageModifierInfo{
	"ability:硬爪":  {Value: 1.3, EffectType: 201},
	"ability:大力士": {Value: 2, EffectType: 101, AffectedStat: intPtr(2)},
	"ability:厚脂肪": {Value: 0.5, EffectType: 201},
	"item:命玉":     {Value: 1.3, EffectType: 202},
	"item:突击背心":   {Value: 1.5, EffectType: 101, AffectedStat: intPtr(5)},
}

func (m mockLookup) PokemonNameEn(_ context.Context, opts PokemonLookupOpts) (string, error) {
	return mockPokemonNames[opts.Name], nil
}

func (m mockLookup) EntityNameEn(_ context.Context, kind, _ string, nameZh string) (string, error) {
	return mockEntityNames[kind][nameZh], nil
}

func (m mockLookup) GetDamageModifier(_ context.Context, kind, _ string, nameZh string, _ int) (*DamageModifierInfo, error) {
	if !m.withModifiers {
		return nil, nil
	}
	return mockModifiers[kind+":"+nameZh], nil
}

func findFactor(factors []DamageFactor, pred func(DamageFactor) bool) *DamageFactor {
	for i := range factors {
		if pred(factors[i]) {
			return &factors[i]
		}
	}
	return nil
}

func TestBattleSmokeParity(t *testing.T) {
	ctx := context.Background()
	basic := mockLookup{withModifiers: false}
	withMod := mockLookup{withModifiers: true}
	gen9 := 9

	// Test 1, 2, 3: Basic + STAB + Type effectiveness
	r1, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 1 failed: %v", err)
	}
	if r1.Min <= 0 || r1.Max < r1.Min || r1.DefenderHP <= 0 || len(r1.DamageRolls) != 16 || r1.DescriptionZh == "" {
		t.Fatalf("Test 1 invalid result: %+v", r1)
	}
	stab := findFactor(r1.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "stab" })
	if stab == nil || stab.Effect != "boost" || stab.Value != "×1.5" {
		t.Fatalf("Test 2 STAB mismatch: %+v", stab)
	}
	typeF := findFactor(r1.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "type" })
	if typeF == nil || typeF.Effect != "boost" || typeF.Value != "×2" {
		t.Fatalf("Test 3 Type mismatch: %+v", typeF)
	}

	// Test 4: Sun boosts Fire
	r4, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move:       &MoveCalcInput{Name: "火焰放射"},
		Field:      &FieldCalcInput{Weather: "sun"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 4 failed: %v", err)
	}
	wf4 := findFactor(r4.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "weather" })
	if wf4 == nil || wf4.Effect != "boost" || wf4.Value != "×1.5" {
		t.Fatalf("Test 4 weather mismatch: %+v", wf4)
	}

	// Test 5: Rain reduces Fire
	r5, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move:       &MoveCalcInput{Name: "火焰放射"},
		Field:      &FieldCalcInput{Weather: "rain"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 5 failed: %v", err)
	}
	wf5 := findFactor(r5.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "weather" })
	if wf5 == nil || wf5.Effect != "reduce" || wf5.Value != "×0.5" {
		t.Fatalf("Test 5 weather mismatch: %+v", wf5)
	}

	// Test 6: Neutral terrain omitted
	r6, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
		Field:      &FieldCalcInput{Terrain: "grassy"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 6 failed: %v", err)
	}
	if tf6 := findFactor(r6.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "terrain" }); tf6 != nil {
		t.Fatalf("Test 6 expected no terrain factor, got: %+v", tf6)
	}

	// Test 7: Critical hit
	r7, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特", IsCrit: true},
	}, basic)
	if err != nil {
		t.Fatalf("Test 7 failed: %v", err)
	}
	crit := findFactor(r7.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "critical" })
	if crit == nil || crit.Effect != "boost" || crit.Value != "×1.5" || r7.Min <= r1.Min {
		t.Fatalf("Test 7 crit mismatch: %+v, min=%d vs %d", crit, r7.Min, r1.Min)
	}

	// Test 8: Tough Claws modifier
	r8, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50, Ability: "硬爪"},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move:       &MoveCalcInput{Name: "龙爪"},
	}, withMod)
	if err != nil {
		t.Fatalf("Test 8 failed: %v", err)
	}
	ab8 := findFactor(r8.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "ability" && f.Name == "硬爪" })
	if ab8 == nil || ab8.Value != "×1.3" {
		t.Fatalf("Test 8 Tough Claws mismatch: %+v", ab8)
	}

	// Test 9: Huge Power STAT_MULTIPLY
	r9, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "玛力露丽", Level: 50, Ability: "大力士"},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "水流喷射"},
	}, withMod)
	if err != nil {
		t.Fatalf("Test 9 failed: %v", err)
	}
	ab9 := findFactor(r9.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "ability" && f.Name == "大力士" })
	if ab9 == nil || ab9.Value != "攻击×2" {
		t.Fatalf("Test 9 Huge Power mismatch: %+v", ab9)
	}

	// Test 10: Life Orb
	r10, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50, Item: "命玉"},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, withMod)
	if err != nil {
		t.Fatalf("Test 10 failed: %v", err)
	}
	it10 := findFactor(r10.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "item" && f.Name == "命玉" })
	if it10 == nil || it10.Effect != "boost" || it10.Value != "×1.3" {
		t.Fatalf("Test 10 Life Orb mismatch: %+v", it10)
	}

	// Test 11: Assault Vest
	r11, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50, Item: "突击背心"},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, withMod)
	if err != nil {
		t.Fatalf("Test 11 failed: %v", err)
	}
	it11 := findFactor(r11.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "item" && f.Name == "突击背心" })
	if it11 == nil || it11.Effect != "reduce" || it11.Value != "特防×1.5" {
		t.Fatalf("Test 11 Assault Vest mismatch: %+v", it11)
	}

	// Test 12: Light Screen singles vs doubles
	r12s, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
		Field:      &FieldCalcInput{DefenderSide: &SideInput{IsLightScreen: true}},
	}, basic)
	if err != nil {
		t.Fatalf("Test 12s failed: %v", err)
	}
	if sc := findFactor(r12s.Breakdown.Factors, func(f DamageFactor) bool { return f.Name == "光墙" }); sc == nil || sc.Value != "×0.5" {
		t.Fatalf("Test 12s screen mismatch: %+v", sc)
	}

	r12d, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
		Field:      &FieldCalcInput{GameType: "doubles", DefenderSide: &SideInput{IsLightScreen: true}},
	}, basic)
	if err != nil {
		t.Fatalf("Test 12d failed: %v", err)
	}
	if sc := findFactor(r12d.Breakdown.Factors, func(f DamageFactor) bool { return f.Name == "光墙" }); sc == nil || sc.Value != "×0.67" {
		t.Fatalf("Test 12d screen mismatch: %+v", sc)
	}

	// Test 13: Weather Ball in sun
	r13, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "妙蛙种子", Level: 50},
		Move:       &MoveCalcInput{Name: "气象球"},
		Field:      &FieldCalcInput{Weather: "sun"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 13 failed: %v", err)
	}
	if tf13 := findFactor(r13.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "type" }); tf13 == nil || tf13.Effect != "boost" {
		t.Fatalf("Test 13 type mismatch: %+v", tf13)
	}
	if wf13 := findFactor(r13.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "weather" }); wf13 == nil || wf13.Effect != "boost" {
		t.Fatalf("Test 13 weather mismatch: %+v", wf13)
	}

	// Test 14: Occa Berry
	r14, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "妙蛙种子", Level: 50, Item: "烛火果"},
		Move:       &MoveCalcInput{Name: "火焰放射"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 14 failed: %v", err)
	}
	bf14 := findFactor(r14.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "item" && f.Name == "烛火果" })
	if bf14 == nil || bf14.Effect != "reduce" || bf14.Value != "×0.5" {
		t.Fatalf("Test 14 Occa Berry mismatch: %+v", bf14)
	}

	// Test 15: Defender damage-reducing ability (Thick Fat, effect_type 201, value 0.5) must have Effect == "reduce"
	r15, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50, Ability: "厚脂肪"},
		Move:       &MoveCalcInput{Name: "火焰放射"},
	}, withMod)
	if err != nil {
		t.Fatalf("Test 15 failed: %v", err)
	}
	ab15 := findFactor(r15.Breakdown.Factors, func(f DamageFactor) bool { return f.Category == "ability" && f.Name == "厚脂肪" })
	if ab15 == nil || ab15.Effect != "reduce" || ab15.Value != "×0.5" {
		t.Fatalf("Test 15 Thick Fat mismatch: %+v", ab15)
	}

	// Test 16: Stellar Tera type (星晶) boosts attacker first-use STAB and does not fail on defender
	r16Base, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 16 base failed: %v", err)
	}
	r16Stellar, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50, TeraType: "星晶"},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50, TeraType: "星晶"},
		Move:       &MoveCalcInput{Name: "十万伏特", IsStellarFirstUse: true},
	}, basic)
	if err != nil {
		t.Fatalf("Test 16 stellar failed: %v", err)
	}
	if r16Stellar.Max <= r16Base.Max {
		t.Fatalf("Test 16 expected Stellar first-use boost (%d > %d)", r16Stellar.Max, r16Base.Max)
	}

	// Test 17: Weather hail vs snow distinction on Ice-type physical defense
	r17Snow, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "冰鬼护", Level: 50},
		Move:       &MoveCalcInput{Name: "龙爪"},
		Field:      &FieldCalcInput{Weather: "snow"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 17 snow failed: %v", err)
	}
	r17Hail, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "冰鬼护", Level: 50},
		Move:       &MoveCalcInput{Name: "龙爪"},
		Field:      &FieldCalcInput{Weather: "hail"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 17 hail failed: %v", err)
	}
	if r17Snow.Max >= r17Hail.Max {
		t.Fatalf("Test 17 expected Snow defense boost to reduce damage vs Hail (snow=%d, hail=%d)", r17Snow.Max, r17Hail.Max)
	}

	// Test 18: Move.Overrides.Category maps Chinese category ("物理") to English ("Physical")
	r18Special, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move:       &MoveCalcInput{Name: "火焰放射"},
	}, basic)
	if err != nil {
		t.Fatalf("Test 18 special failed: %v", err)
	}
	r18Physical, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move: &MoveCalcInput{
			Name:      "火焰放射",
			Overrides: &MoveOverrides{Category: "物理"},
		},
	}, basic)
	if err != nil {
		t.Fatalf("Test 18 physical override failed: %v", err)
	}
	if r18Physical.Max == r18Special.Max {
		t.Fatalf("Test 18 expected physical override to change Charizard Flamethrower damage (both %d)", r18Physical.Max)
	}
}

func TestChampionsRegMD(t *testing.T) {
	ctx := context.Background()
	basic := mockLookup{withModifiers: false}
	championsGen := 0

	// 1. Choice Specs & Assault Vest work in Champions (Reg M-D)
	baseRes, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &championsGen,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move:       &MoveCalcInput{Name: "火焰放射"},
	}, basic)
	if err != nil {
		t.Fatalf("Champions base calc failed: %v", err)
	}
	specsRes, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &championsGen,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50, Item: "讲究眼镜"},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move:       &MoveCalcInput{Name: "火焰放射"},
	}, basic)
	if err != nil {
		t.Fatalf("Champions Choice Specs calc failed: %v", err)
	}
	if specsRes.Max <= baseRes.Max {
		t.Fatalf("expected Choice Specs to boost damage in Champions: base=%d specs=%d", baseRes.Max, specsRes.Max)
	}
	avRes, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &championsGen,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50, Item: "突击背心"},
		Move:       &MoveCalcInput{Name: "火焰放射"},
	}, basic)
	if err != nil {
		t.Fatalf("Champions Assault Vest calc failed: %v", err)
	}
	if avRes.Max >= baseRes.Max {
		t.Fatalf("expected Assault Vest to reduce special damage in Champions: base=%d av=%d", baseRes.Max, avRes.Max)
	}

	// 2. isFireBoost boosts Fire move in Champions
	fireBoostRes, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &championsGen,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Move:       &MoveCalcInput{Name: "火焰放射"},
		Field:      &FieldCalcInput{AttackerSide: &SideInput{IsFireBoost: true}},
	}, basic)
	if err != nil {
		t.Fatalf("Champions isFireBoost calc failed: %v", err)
	}
	if fireBoostRes.Max <= baseRes.Max {
		t.Fatalf("expected isFireBoost to boost Fire damage in Champions: base=%d boosted=%d", baseRes.Max, fireBoostRes.Max)
	}
	if fb := findFactor(fireBoostRes.Breakdown.Factors, func(f DamageFactor) bool { return f.Name == "引火增益" }); fb == nil {
		t.Fatalf("expected 引火增益 factor in breakdown: %+v", fireBoostRes.Breakdown.Factors)
	}

	// 3. isCharge boosts Electric move in Champions
	baseElec, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &championsGen,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, basic)
	if err != nil {
		t.Fatalf("Champions base electric calc failed: %v", err)
	}
	chargedElec, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &championsGen,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
		Field:      &FieldCalcInput{AttackerSide: &SideInput{IsCharge: true}},
	}, basic)
	if err != nil {
		t.Fatalf("Champions isCharge calc failed: %v", err)
	}
	if chargedElec.Max <= baseElec.Max {
		t.Fatalf("expected isCharge to boost Electric damage in Champions: base=%d charged=%d", baseElec.Max, chargedElec.Max)
	}
	if ch := findFactor(chargedElec.Breakdown.Factors, func(f DamageFactor) bool { return f.Name == "充电" }); ch == nil {
		t.Fatalf("expected 充电 factor in breakdown: %+v", chargedElec.Breakdown.Factors)
	}

	// 4. Unrecognized item does not crash
	if _, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &championsGen,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50, Item: "Unknown Custom Item"},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50, Item: "Another Fake Item"},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, basic); err != nil {
		t.Fatalf("unrecognized item should not crash: %v", err)
	}
}

func TestBattleConcurrent(t *testing.T) {
	ctx := context.Background()
	basic := mockLookup{withModifiers: false}
	gen9 := 9
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := CalculateDamage(ctx, DamageCalcInput{
				Generation: &gen9,
				Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
				Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
				Move:       &MoveCalcInput{Name: "十万伏特"},
			}, basic)
			if err != nil || res.Min <= 0 {
				t.Errorf("concurrent calc failed: err=%v res=%+v", err, res)
			}
		}()
	}
	wg.Wait()
}

func TestInvalidPokemonAndMoveRejected(t *testing.T) {
	ctx := context.Background()
	basic := mockLookup{withModifiers: false}
	gen9 := 9

	cases := []struct {
		name  string
		input DamageCalcInput
	}{
		{
			name: "invalid attacker pokemonId without name",
			input: DamageCalcInput{
				Generation: &gen9,
				Attacker:   &PokemonCalcInput{PokemonID: "999999", Level: 50},
				Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
				Move:       &MoveCalcInput{Name: "十万伏特"},
			},
		},
		{
			name: "invalid defender pokemonId without name",
			input: DamageCalcInput{
				Generation: &gen9,
				Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
				Defender:   &PokemonCalcInput{PokemonID: "999999", Level: 50},
				Move:       &MoveCalcInput{Name: "十万伏特"},
			},
		},
		{
			name: "empty move id and name",
			input: DamageCalcInput{
				Generation: &gen9,
				Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
				Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
				Move:       &MoveCalcInput{},
			},
		},
		{
			name: "invalid move id without name",
			input: DamageCalcInput{
				Generation: &gen9,
				Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
				Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
				Move:       &MoveCalcInput{ID: "999999"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := CalculateDamage(ctx, tc.input, basic)
			if err == nil {
				t.Fatalf("expected error for %s, got result: %+v", tc.name, res)
			}
		})
	}
}

func TestBoundedPoolWarmupCancelAndRecovery(t *testing.T) {
	origSize := PoolSize()
	t.Cleanup(func() { ConfigurePool(origSize) })

	if got := ConfigurePool(1); got != 1 {
		t.Fatalf("ConfigurePool(1) = %d, want 1", got)
	}
	if err := Warmup(context.Background()); err != nil {
		t.Fatalf("Warmup failed: %v", err)
	}

	// Capture the warm VM pointer to verify normal JS business exceptions reuse it without rebuilding.
	pool := getVMPool()
	warmInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire warm VM failed: %v", err)
	}
	warmRT := warmInst.rt
	pool.release(warmInst, false)

	// Cancelled context should fail fast without consuming or leaking a slot.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	gen9 := 9
	_, err = CalculateDamage(canceledCtx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, mockLookup{})
	if err == nil {
		t.Fatalf("expected error on cancelled context")
	}

	// Normal JS exceptions (unknown species or unsupported Champions Gen 0 species) must NOT
	// poison/destroy the warm VM; the exact same goja.Runtime instance should stay in the pool.
	_, err = CalculateDamage(context.Background(), DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "NotARealPokemonNameXYZ", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, mockLookup{})
	if err == nil {
		t.Fatalf("expected JS error for unknown species")
	}
	gen0 := 0
	_, err = CalculateDamage(context.Background(), DamageCalcInput{
		Generation: &gen0,
		Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Defender:   &PokemonCalcInput{Name: "妙蛙种子", Level: 50},
		Move:       &MoveCalcInput{Name: "火焰放射"},
	}, mockLookup{})
	if err == nil {
		t.Fatalf("expected JS error for unsupported Gen 0 species Bulbasaur")
	}

	afterErrInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire VM after JS exceptions failed: %v", err)
	}
	if afterErrInst.rt != warmRT {
		pool.release(afterErrInst, false)
		t.Fatalf("expected warm VM to be reused after normal JS exception, but runtime was rebuilt")
	}
	pool.release(afterErrInst, false)

	// Subsequent valid calculation must still succeed on the reused warm VM.
	res, err := CalculateDamage(context.Background(), DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, mockLookup{})
	if err != nil || res == nil || res.Min <= 0 {
		t.Fatalf("expected valid calc after JS exception, got res=%+v err=%v", res, err)
	}

	// Interrupted execution (goja.InterruptedError) MUST poison and discard the VM, then recover.
	payloadBytes, err := prepareCalcPayload(context.Background(), DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, mockLookup{})
	if err != nil {
		t.Fatalf("prepareCalcPayload failed: %v", err)
	}
	intInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire VM for interrupt test failed: %v", err)
	}
	intInst.rt.Interrupt("simulated timeout")
	_, poisoned, execErr := execCalcInVM(context.Background(), intInst, payloadBytes)
	pool.release(intInst, poisoned)
	if execErr == nil || !poisoned {
		t.Fatalf("expected interrupted calc to fail and poison VM, got poisoned=%v err=%v", poisoned, execErr)
	}

	// Next request must lazily recreate a fresh VM and succeed without leaking a slot.
	res, err = CalculateDamage(context.Background(), DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "十万伏特"},
	}, mockLookup{})
	if err != nil || res == nil || res.Min <= 0 {
		t.Fatalf("expected lazy VM recovery after interrupt poison, got res=%+v err=%v", res, err)
	}
	recoveredInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire recovered VM failed: %v", err)
	}
	if recoveredInst.rt == warmRT {
		pool.release(recoveredInst, false)
		t.Fatalf("expected poisoned VM to be replaced with a fresh runtime")
	}
	pool.release(recoveredInst, false)

	// Concurrent callers against a 1-slot pool must all succeed without races.
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, calcErr := CalculateDamage(context.Background(), DamageCalcInput{
				Generation: &gen9,
				Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
				Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
				Move:       &MoveCalcInput{Name: "十万伏特"},
			}, mockLookup{})
			if calcErr != nil || r == nil || r.Min <= 0 {
				errCh <- calcErr
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent calc failed: %v", e)
	}
}

func TestCalculateDamageBatchAndDoublesCaseInsensitive(t *testing.T) {
	ctx := context.Background()
	gen9 := 9

	// Surf is a spread move: Doubles (capitalized) must apply 0.75 spread multiplier just like lowercase "doubles".
	surfDoublesLower, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "冲浪"},
		Field:      &FieldCalcInput{GameType: "doubles"},
	}, mockLookup{})
	if err != nil {
		t.Fatalf("doubles lower calc failed: %v", err)
	}
	surfDoublesUpper, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "冲浪"},
		Field:      &FieldCalcInput{GameType: "Doubles"},
	}, mockLookup{})
	if err != nil {
		t.Fatalf("Doubles upper calc failed: %v", err)
	}
	surfSingles, err := CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
		Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
		Move:       &MoveCalcInput{Name: "冲浪"},
		Field:      &FieldCalcInput{GameType: "Singles"},
	}, mockLookup{})
	if err != nil {
		t.Fatalf("Singles calc failed: %v", err)
	}
	if surfDoublesUpper.Max != surfDoublesLower.Max || surfDoublesUpper.Max >= surfSingles.Max {
		t.Fatalf("expected Doubles(%d) == doubles(%d) < Singles(%d)", surfDoublesUpper.Max, surfDoublesLower.Max, surfSingles.Max)
	}

	// Batch calculation isolates invalid entries without aborting valid ones.
	batchInputs := []DamageCalcInput{
		{
			Generation: &gen9,
			Attacker:   &PokemonCalcInput{Name: "皮卡丘", Level: 50},
			Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
			Move:       &MoveCalcInput{Name: "十万伏特"},
		},
		{
			Generation: &gen9,
			Attacker:   &PokemonCalcInput{Name: "UnknownMonXYZ", Level: 50},
			Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
			Move:       &MoveCalcInput{Name: "十万伏特"},
		},
		{
			Generation: &gen9,
			Attacker:   &PokemonCalcInput{Name: "水箭龟", Level: 50},
			Defender:   &PokemonCalcInput{Name: "喷火龙", Level: 50},
			Move:       &MoveCalcInput{Name: "冲浪"},
			Field:      &FieldCalcInput{GameType: "Doubles"},
		},
	}
	batchRes, err := CalculateDamageBatch(ctx, batchInputs, mockLookup{})
	if err != nil {
		t.Fatalf("CalculateDamageBatch failed: %v", err)
	}
	if len(batchRes) != 3 {
		t.Fatalf("batch len = %d, want 3", len(batchRes))
	}
	if batchRes[0].Error != "" || batchRes[0].Data == nil || batchRes[0].Data.Min <= 0 {
		t.Fatalf("item 0 unexpected: %+v", batchRes[0])
	}
	if batchRes[1].Error == "" || batchRes[1].Data != nil {
		t.Fatalf("item 1 expected error, got: %+v", batchRes[1])
	}
	if batchRes[2].Error != "" || batchRes[2].Data == nil || batchRes[2].Data.Max != surfDoublesUpper.Max {
		t.Fatalf("item 2 unexpected: %+v", batchRes[2])
	}

	// Batch exceeding MaxBatchSize must fail cleanly.
	tooMany := make([]DamageCalcInput, MaxBatchSize+1)
	if _, err := CalculateDamageBatch(ctx, tooMany, mockLookup{}); err == nil {
		t.Fatalf("expected error when batch exceeds MaxBatchSize")
	}
}

type failingLookup struct {
	mockLookup
	failKind string
}

func (f failingLookup) EntityNameEn(ctx context.Context, kind, id, nameZh string) (string, error) {
	if kind == f.failKind {
		return "", errors.New("simulated db timeout")
	}
	return f.mockLookup.EntityNameEn(ctx, kind, id, nameZh)
}

func TestBattlePropagatesLookupErrorsAsInternal(t *testing.T) {
	ctx := context.Background()
	gen9 := 9
	for _, kind := range []string{"ability", "item", "move"} {
		_, err := CalculateDamage(ctx, DamageCalcInput{
			Generation: &gen9,
			Attacker:   &PokemonCalcInput{Name: "喷火龙", Level: 50, Ability: "硬爪", Item: "命玉"},
			Defender:   &PokemonCalcInput{Name: "水箭龟", Level: 50, Ability: "厚脂肪", Item: "突击背心"},
			Move:       &MoveCalcInput{Name: "火焰放射"},
		}, failingLookup{failKind: kind})
		if err == nil || !errors.Is(err, ErrInternal) {
			t.Fatalf("expected ErrInternal when %s lookup fails, got: %v", kind, err)
		}
	}
}
