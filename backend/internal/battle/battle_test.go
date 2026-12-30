package battle

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
)

func TestEngineEvalSmokeAndParity(t *testing.T) {
	ctx := context.Background()

	// Basic Gen 9 STAB + super-effective calculation
	res, err := Eval(ctx, EngineRequest{
		Generation:     9,
		AtkNameEn:      "Pikachu",
		AtkDisplayName: "皮卡丘",
		AttackerOpts:   map[string]any{"level": 50, "nature": "Serious"},
		DefNameEn:      "Charizard",
		DefDisplayName: "喷火龙",
		DefenderOpts:   map[string]any{"level": 50, "nature": "Serious"},
		MoveNameEn:     "Thunderbolt",
		MoveOpts:       map[string]any{"species": "Pikachu"},
		FieldOpts:      map[string]any{"gameType": "Singles"},
	})
	if err != nil {
		t.Fatalf("Eval basic failed: %v", err)
	}
	if res.Min <= 0 || res.Max < res.Min || res.DefenderHP <= 0 || len(res.DamageRolls) != 16 {
		t.Fatalf("unexpected basic result: %+v", res)
	}
	if !res.HasStab || res.TypeEffectiveness != 2 {
		t.Fatalf("expected STAB=true and TypeEffectiveness=2, got stab=%v eff=%v", res.HasStab, res.TypeEffectiveness)
	}

	// Doubles spread move reduces damage vs Singles
	surfSingles, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Blastoise",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Surf",
		FieldOpts:    map[string]any{"gameType": "Singles"},
	})
	if err != nil {
		t.Fatalf("Eval Singles Surf failed: %v", err)
	}
	surfDoubles, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Blastoise",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Surf",
		FieldOpts:    map[string]any{"gameType": "Doubles"},
	})
	if err != nil {
		t.Fatalf("Eval Doubles Surf failed: %v", err)
	}
	if surfDoubles.Max >= surfSingles.Max {
		t.Fatalf("expected Doubles Surf (%d) < Singles Surf (%d)", surfDoubles.Max, surfSingles.Max)
	}

	// Champions Gen 0 SP stat calculation
	gen0Res, err := Eval(ctx, EngineRequest{
		Generation:   0,
		AtkNameEn:    "Charizard",
		AttackerOpts: map[string]any{"level": 50, "nature": "Timid", "evs": map[string]int{"spa": 32, "spe": 32}},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"hp": 32}},
		MoveNameEn:   "Flamethrower",
		FieldOpts:    map[string]any{"gameType": "Doubles"},
	})
	if err != nil || gen0Res.Min <= 0 {
		t.Fatalf("Eval Gen 0 Champions failed: res=%+v err=%v", gen0Res, err)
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

	pool := getVMPool()
	warmInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire warm VM failed: %v", err)
	}
	warmRT := warmInst.rt
	pool.release(warmInst, false)

	validReq := EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Thunderbolt",
		FieldOpts:    map[string]any{"gameType": "Singles"},
	}

	// Cancelled context fails fast without leaking a slot.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Eval(canceledCtx, validReq); err == nil {
		t.Fatalf("expected error on cancelled context")
	}

	// Normal JS exceptions must keep the warm VM alive without rebuilding.
	_, err = Eval(context.Background(), EngineRequest{
		Generation:   9,
		AtkNameEn:    "NotARealPokemonNameXYZ",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Thunderbolt",
	})
	if err == nil {
		t.Fatalf("expected JS error for unknown species")
	}
	_, err = Eval(context.Background(), EngineRequest{
		Generation:   0,
		AtkNameEn:    "Charizard",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Bulbasaur",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Flamethrower",
	})
	if err == nil {
		t.Fatalf("expected JS error for unsupported Gen 0 species Bulbasaur")
	}

	afterErrInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire VM after JS exceptions failed: %v", err)
	}
	if afterErrInst.rt != warmRT {
		pool.release(afterErrInst, false)
		t.Fatalf("expected warm VM to be reused after normal JS exception")
	}
	pool.release(afterErrInst, false)

	// Valid eval still works on the reused warm VM.
	res, err := Eval(context.Background(), validReq)
	if err != nil || res == nil || res.Min <= 0 {
		t.Fatalf("expected valid eval after JS exception, got res=%+v err=%v", res, err)
	}

	// Interrupted execution MUST poison & replace the VM.
	payloadBytes, err := json.Marshal(validReq)
	if err != nil {
		t.Fatalf("marshal validReq: %v", err)
	}
	intInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire VM for interrupt test failed: %v", err)
	}
	intInst.rt.Interrupt("simulated timeout")
	_, poisoned, execErr := execCalcInVM(context.Background(), intInst, payloadBytes)
	pool.release(intInst, poisoned)
	if execErr == nil || !poisoned {
		t.Fatalf("expected interrupted eval to fail and poison VM, got poisoned=%v err=%v", poisoned, execErr)
	}

	res, err = Eval(context.Background(), validReq)
	if err != nil || res == nil || res.Min <= 0 {
		t.Fatalf("expected lazy VM recovery after poison, got res=%+v err=%v", res, err)
	}
	recoveredInst, err := pool.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire recovered VM failed: %v", err)
	}
	if recoveredInst.rt == warmRT {
		pool.release(recoveredInst, false)
		t.Fatalf("expected poisoned VM to be replaced with fresh runtime")
	}
	pool.release(recoveredInst, false)

	// Concurrent callers against a 1-slot pool must all succeed without races.
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, calcErr := Eval(context.Background(), validReq)
			if calcErr != nil || r == nil || r.Min <= 0 {
				errCh <- calcErr
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent eval failed: %v", e)
	}
}

func TestEvalBatchIsolationAndLimit(t *testing.T) {
	ctx := context.Background()

	batchReqs := []EngineRequest{
		{
			Generation:   9,
			AtkNameEn:    "Pikachu",
			AttackerOpts: map[string]any{"level": 50},
			DefNameEn:    "Charizard",
			DefenderOpts: map[string]any{"level": 50},
			MoveNameEn:   "Thunderbolt",
		},
		{
			Generation:   9,
			AtkNameEn:    "UnknownMonXYZ",
			AttackerOpts: map[string]any{"level": 50},
			DefNameEn:    "Charizard",
			DefenderOpts: map[string]any{"level": 50},
			MoveNameEn:   "Thunderbolt",
		},
		{
			Generation:   9,
			AtkNameEn:    "Blastoise",
			AttackerOpts: map[string]any{"level": 50},
			DefNameEn:    "Charizard",
			DefenderOpts: map[string]any{"level": 50},
			MoveNameEn:   "Surf",
			FieldOpts:    map[string]any{"gameType": "Doubles"},
		},
	}

	items, err := EvalBatch(ctx, batchReqs)
	if err != nil {
		t.Fatalf("EvalBatch failed: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("batch len = %d, want 3", len(items))
	}
	if items[0].Err != nil || items[0].Response == nil || items[0].Response.Min <= 0 {
		t.Fatalf("item 0 unexpected: %+v", items[0])
	}
	if items[1].Err == nil || items[1].Response != nil {
		t.Fatalf("item 1 expected error, got: %+v", items[1])
	}
	if items[2].Err != nil || items[2].Response == nil || items[2].Response.Min <= 0 {
		t.Fatalf("item 2 unexpected: %+v", items[2])
	}

	tooMany := make([]EngineRequest, MaxBatchSize+1)
	if _, err := EvalBatch(ctx, tooMany); err == nil {
		t.Fatalf("expected error when batch exceeds MaxBatchSize")
	}
}

func TestBundleEnhancedMetadataAndValidation(t *testing.T) {
	ctx := context.Background()

	// 1. Freeze-Dry vs Water reports 4x typeEffectiveness (Water/Flying) and structured KO fields
	fdRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Iron Bundle",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}},
		DefNameEn:    "Pelipper",
		DefenderOpts: map[string]any{"level": 50, "nature": "Calm"},
		MoveNameEn:   "Freeze-Dry",
		FieldOpts:    map[string]any{"gameType": "Singles"},
	})
	if err != nil {
		t.Fatalf("Freeze-Dry eval failed: %v", err)
	}
	if fdRes.TypeEffectiveness != 4 {
		t.Fatalf("Freeze-Dry vs Pelipper TypeEffectiveness = %v, want 4", fdRes.TypeEffectiveness)
	}
	if fdRes.KoN != 1 || !fdRes.KoGuaranteed {
		t.Fatalf("expected guaranteed OHKO structured fields, got koN=%d koGuaranteed=%v koChance=%v", fdRes.KoN, fdRes.KoGuaranteed, fdRes.KoChance)
	}
	if len(fdRes.AttackerTypes) == 0 || fdRes.MoveCategory != "Special" {
		t.Fatalf("expected attackerTypes and moveCategory populated, got types=%v cat=%q", fdRes.AttackerTypes, fdRes.MoveCategory)
	}

	// 2. Multi-hit move (Surging Strikes) aggregates damageRolls aligned with [min, max]
	ssRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Urshifu-Rapid-Strike",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"atk": 252}},
		DefNameEn:    "Incineroar",
		DefenderOpts: map[string]any{"level": 50, "nature": "Careful", "evs": map[string]int{"hp": 252}},
		MoveNameEn:   "Surging Strikes",
		FieldOpts:    map[string]any{"gameType": "Singles"},
	})
	if err != nil {
		t.Fatalf("Surging Strikes eval failed: %v", err)
	}
	if ssRes.MoveHits != 3 {
		t.Fatalf("Surging Strikes MoveHits = %d, want 3", ssRes.MoveHits)
	}
	if len(ssRes.DamageRolls) == 0 || ssRes.DamageRolls[0] != ssRes.Min || ssRes.DamageRolls[len(ssRes.DamageRolls)-1] != ssRes.Max {
		t.Fatalf("expected multi-hit damageRolls endpoints to match [min=%d, max=%d], got %v", ssRes.Min, ssRes.Max, ssRes.DamageRolls)
	}

	// 3. Unknown move name is rejected instead of silently returning 0 damage
	if _, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "NotARealMoveXYZ",
	}); err == nil {
		t.Fatalf("expected error for unknown move name")
	}
}

func TestUpstreamSyncChampionsGmaxCurHPAndImmunity(t *testing.T) {
	ctx := context.Background()

	// 1. Champions M-D Mega species + Last Respects 5050 cap + isCharge / isFireBoost
	mdRes, err := Eval(ctx, EngineRequest{
		Generation:   0,
		AtkNameEn:    "Garchomp-Mega-Z",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 32}},
		DefNameEn:    "Lucario-Mega-Z",
		DefenderOpts: map[string]any{"level": 50, "nature": "Timid", "evs": map[string]int{"hp": 32}},
		MoveNameEn:   "Draco Meteor",
		FieldOpts:    map[string]any{"gameType": "Doubles"},
	})
	if err != nil || mdRes.Min <= 0 {
		t.Fatalf("Champions M-D Mega eval failed: res=%+v err=%v", mdRes, err)
	}

	lrBase, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Houndstone",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "alliesFainted": 0},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Last Respects",
	})
	if err != nil {
		t.Fatalf("Last Respects base eval failed: %v", err)
	}
	lrFive, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Houndstone",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "alliesFainted": 5},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Last Respects",
	})
	if err != nil || lrFive.RawDesc.MoveBP != 300 || lrFive.Max <= lrBase.Max {
		t.Fatalf("Last Respects 5 allies fainted expected 300 BP > base, got bp=%v max=%d (base=%d) err=%v", lrFive.RawDesc.MoveBP, lrFive.Max, lrBase.Max, err)
	}

	// 2. Partial curHP must keep defenderHp == maxHP (not originalCurHP) so percentages match fullDesc()
	fullHPRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Thunderbolt",
	})
	if err != nil {
		t.Fatalf("full HP eval failed: %v", err)
	}
	lowHPRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50, "curHP": 50},
		MoveNameEn:   "Thunderbolt",
	})
	if err != nil {
		t.Fatalf("low HP eval failed: %v", err)
	}
	if lowHPRes.DefenderHP != fullHPRes.DefenderHP || lowHPRes.MaxPercent != fullHPRes.MaxPercent {
		t.Fatalf("partial curHP distorted defenderHp/percent: low=(hp=%d maxPct=%v) full=(hp=%d maxPct=%v)",
			lowHPRes.DefenderHP, lowHPRes.MaxPercent, fullHPRes.DefenderHP, fullHPRes.MaxPercent)
	}

	// 3. Gmax species names (from DB pokemon_forms) normalize cleanly to base species + gmax flag without JSON error
	gmaxRes, err := Eval(ctx, EngineRequest{
		Generation:   8,
		AtkNameEn:    "Charizard-Gmax",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Blastoise-Gmax",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Flamethrower",
	})
	if err != nil {
		t.Fatalf("Gmax normalization eval failed: %v", err)
	}
	if !gmaxRes.RawDesc.IsDefenderDynamaxed.IsGmax() || gmaxRes.RawDesc.MoveName != "G-Max Wildfire" {
		t.Fatalf("expected G-Max Wildfire & defender gmax flag, got move=%q dmax=%q", gmaxRes.RawDesc.MoveName, gmaxRes.RawDesc.IsDefenderDynamaxed)
	}
	if gmaxRes.DefenderHP <= 250 {
		t.Fatalf("expected Dynamax/Gmax defenderHp to use doubled maxHP, got %d", gmaxRes.DefenderHP)
	}

	// 4. Ability immunity (Levitate) reports TypeEffectiveness == 0 instead of 2
	levRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Garchomp",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Rotom-Wash",
		DefenderOpts: map[string]any{"level": 50, "ability": "Levitate"},
		MoveNameEn:   "Earthquake",
	})
	if err != nil {
		t.Fatalf("Levitate eval failed: %v", err)
	}
	if levRes.Max != 0 || levRes.TypeEffectiveness != 0 {
		t.Fatalf("Earthquake vs Levitate Rotom-Wash expected max=0 eff=0, got max=%d eff=%v", levRes.Max, levRes.TypeEffectiveness)
	}

	// 5. isCharge & isFireBoost active in Champions (Gen 0)
	baseElec, err := Eval(ctx, EngineRequest{
		Generation:   0,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Thunderbolt",
	})
	if err != nil {
		t.Fatalf("base Charge eval failed: %v", err)
	}
	chargedElec, err := Eval(ctx, EngineRequest{
		Generation:   0,
		AtkNameEn:    "Pikachu",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Gyarados",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Thunderbolt",
		FieldOpts:    map[string]any{"attackerSide": map[string]any{"isCharge": true}},
	})
	if err != nil || !chargedElec.RawDesc.IsCharge || chargedElec.Max <= baseElec.Max {
		t.Fatalf("Charged Thunderbolt expected isCharge=true and higher damage, got isCharge=%v max=%d base=%d err=%v",
			chargedElec.RawDesc.IsCharge, chargedElec.Max, baseElec.Max, err)
	}
}

func TestEngineExtendedResultFields(t *testing.T) {
	ctx := context.Background()

	// 1. Drain move exposes Recovery, AttackerHP, DefenderCurHP, DefenderAtFullHP, MovePower
	drainRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Venusaur",
		AttackerOpts: map[string]any{"level": 50, "nature": "Modest", "evs": map[string]int{"spa": 252}},
		DefNameEn:    "Blastoise",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Giga Drain",
	})
	if err != nil {
		t.Fatalf("Giga Drain eval failed: %v", err)
	}
	if drainRes.AttackerHP <= 0 || drainRes.DefenderCurHP != drainRes.DefenderHP || !drainRes.DefenderAtFullHP {
		t.Fatalf("unexpected HP metadata: atkHP=%d defHP=%d defCurHP=%d full=%v",
			drainRes.AttackerHP, drainRes.DefenderHP, drainRes.DefenderCurHP, drainRes.DefenderAtFullHP)
	}
	if drainRes.MovePower != 75 {
		t.Fatalf("expected Giga Drain movePower=75, got %v", drainRes.MovePower)
	}
	if drainRes.Recovery == nil || drainRes.Recovery.Min <= 0 || drainRes.Recovery.Max < drainRes.Recovery.Min || drainRes.Recovery.MinPercent <= 0 {
		t.Fatalf("expected positive Recovery for Giga Drain, got %+v", drainRes.Recovery)
	}

	// 2. Recoil move exposes Recoil, suppressed by Rock Head
	recoilRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Charizard",
		AttackerOpts: map[string]any{"level": 50, "nature": "Adamant", "evs": map[string]int{"atk": 252}},
		DefNameEn:    "Blastoise",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Flare Blitz",
	})
	if err != nil {
		t.Fatalf("Flare Blitz eval failed: %v", err)
	}
	if recoilRes.Recoil == nil || recoilRes.Recoil.Kind != "recoil" || recoilRes.Recoil.Min <= 0 || recoilRes.Recoil.MinPercent <= 0 {
		t.Fatalf("expected positive Recoil for Flare Blitz, got %+v", recoilRes.Recoil)
	}
	rockHeadRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Aerodactyl",
		AttackerOpts: map[string]any{"level": 50, "ability": "Rock Head"},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "Double-Edge",
	})
	if err != nil {
		t.Fatalf("Rock Head eval failed: %v", err)
	}
	if rockHeadRes.Recoil != nil {
		t.Fatalf("expected nil Recoil with Rock Head, got %+v", rockHeadRes.Recoil)
	}

	// 3. Crash damage normalizes accurately to 50% (working around upstream desc.ts 24/50 swap)
	crashRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Medicham",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Blastoise",
		DefenderOpts: map[string]any{"level": 50},
		MoveNameEn:   "High Jump Kick",
	})
	if err != nil {
		t.Fatalf("High Jump Kick eval failed: %v", err)
	}
	if crashRes.Recoil == nil || crashRes.Recoil.Kind != "crash" || crashRes.Recoil.MinPercent != 50 || crashRes.Recoil.MaxPercent != 50 {
		t.Fatalf("expected 50%% crash Recoil, got %+v", crashRes.Recoil)
	}

	// 4. Dynamic movePower (Knock Off vs item = 97 BP), Hazards, EOT, and partial curHP
	knockRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Weavile",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50, "item": "Focus Sash", "curHP": 100},
		MoveNameEn:   "Knock Off",
		FieldOpts: map[string]any{
			"weather":      "Sand",
			"defenderSide": map[string]any{"isSR": true},
		},
	})
	if err != nil {
		t.Fatalf("Knock Off hazard/EOT eval failed: %v", err)
	}
	if knockRes.MovePower != 97.5 {
		t.Fatalf("expected Knock Off boosted movePower=97.5, got %v", knockRes.MovePower)
	}
	if knockRes.DefenderCurHP != 100 || knockRes.DefenderAtFullHP {
		t.Fatalf("expected partial curHP=100 atFull=false, got curHP=%d full=%v", knockRes.DefenderCurHP, knockRes.DefenderAtFullHP)
	}
	if knockRes.HazardDamage <= 0 || knockRes.EotDamage >= 0 {
		t.Fatalf("expected SR HazardDamage>0 and Sand EotDamage<0, got hazard=%d eot=%d", knockRes.HazardDamage, knockRes.EotDamage)
	}

	// Heavy-Duty Boots negates Stealth Rock hazard damage
	bootsRes, err := Eval(ctx, EngineRequest{
		Generation:   9,
		AtkNameEn:    "Weavile",
		AttackerOpts: map[string]any{"level": 50},
		DefNameEn:    "Charizard",
		DefenderOpts: map[string]any{"level": 50, "item": "Heavy-Duty Boots"},
		MoveNameEn:   "Ice Shard",
		FieldOpts:    map[string]any{"defenderSide": map[string]any{"isSR": true}},
	})
	if err != nil {
		t.Fatalf("Heavy-Duty Boots eval failed: %v", err)
	}
	if bootsRes.HazardDamage != 0 {
		t.Fatalf("expected Heavy-Duty Boots HazardDamage=0, got %d", bootsRes.HazardDamage)
	}
}
