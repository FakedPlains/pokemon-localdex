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
