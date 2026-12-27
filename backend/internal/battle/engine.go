package battle

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/dop251/goja"
)

//go:embed smogon_bundle.js
var smogonBundleJS string

const (
	defaultVMPoolSize = 1
	maxVMPoolSize     = 8
)

var (
	compiledProgram *goja.Program
	compileOnce     sync.Once
	compileErr      error
)

type vmInstance struct {
	rt   *goja.Runtime
	calc goja.Callable
}

// boundedVMPool maintains a fixed number of warm goja.Runtime slots instead of sync.Pool.
// Why: sync.Pool has no concurrency cap (16 concurrent requests spin up 16 heavy JS runtimes
// simultaneously) and gets evicted on every GC cycle under memory pressure, causing a
// CPU/OOM death spiral on 1C1G hosts. Slots hold nil until lazily initialized or after
// discarding a poisoned runtime.
type boundedVMPool struct {
	slots chan *vmInstance
}

func newBoundedVMPool(size int) *boundedVMPool {
	size = clampPoolSize(size)
	slots := make(chan *vmInstance, size)
	for i := 0; i < size; i++ {
		slots <- nil
	}
	return &boundedVMPool{slots: slots}
}

func clampPoolSize(size int) int {
	if size < 1 {
		return defaultVMPoolSize
	}
	if size > maxVMPoolSize {
		return maxVMPoolSize
	}
	return size
}

func resolveEnvPoolSize() int {
	raw := strings.TrimSpace(os.Getenv("BATTLE_VM_POOL_SIZE"))
	if raw == "" {
		return defaultVMPoolSize
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return defaultVMPoolSize
	}
	return clampPoolSize(n)
}

var (
	vmPoolMu    sync.RWMutex
	activePool  *boundedVMPool
)

func getVMPool() *boundedVMPool {
	vmPoolMu.RLock()
	p := activePool
	vmPoolMu.RUnlock()
	if p != nil {
		return p
	}
	vmPoolMu.Lock()
	defer vmPoolMu.Unlock()
	if activePool == nil {
		activePool = newBoundedVMPool(resolveEnvPoolSize())
	}
	return activePool
}

// ConfigurePool replaces the active bounded goja VM pool with the requested slot count (clamped to 1..8).
// Call during process startup (or in tests) before traffic arrives.
func ConfigurePool(size int) int {
	clamped := clampPoolSize(size)
	vmPoolMu.Lock()
	activePool = newBoundedVMPool(clamped)
	vmPoolMu.Unlock()
	return clamped
}

// PoolSize returns the configured slot capacity of the active goja VM pool.
func PoolSize() int {
	return cap(getVMPool().slots)
}

func (p *boundedVMPool) acquire(ctx context.Context) (*vmInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var inst *vmInstance
	select {
	case inst = <-p.slots:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if inst != nil {
		return inst, nil
	}
	created, err := newVM()
	if err != nil {
		// Always return the slot even if initialization fails so capacity never leaks.
		p.slots <- nil
		return nil, err
	}
	return created, nil
}

func (p *boundedVMPool) release(inst *vmInstance, poisoned bool) {
	if poisoned || inst == nil {
		// Discard poisoned/interrupted VM and return an empty slot for lazy recreation.
		p.slots <- nil
		return
	}
	inst.rt.ClearInterrupt()
	p.slots <- inst
}

// Warmup compiles smogon_bundle.js and initializes one warm goja.Runtime in the active pool
// so the first user request avoids cold-start latency and memory spikes.
func Warmup(ctx context.Context) error {
	pool := getVMPool()
	inst, err := pool.acquire(ctx)
	if err != nil {
		return err
	}
	pool.release(inst, false)
	return nil
}

func getCompiledProgram() (*goja.Program, error) {
	compileOnce.Do(func() {
		compiledProgram, compileErr = goja.Compile("smogon_bundle.js", smogonBundleJS, false)
	})
	return compiledProgram, compileErr
}

func newVM() (*vmInstance, error) {
	prog, err := getCompiledProgram()
	if err != nil {
		return nil, fmt.Errorf("%w: compile smogon bundle: %v", ErrInternal, err)
	}
	rt := goja.New()
	if _, err := rt.RunProgram(prog); err != nil {
		return nil, fmt.Errorf("%w: init smogon bundle: %v", ErrInternal, err)
	}
	fnVal := rt.Get("__localdexCalc")
	fn, ok := goja.AssertFunction(fnVal)
	if !ok {
		return nil, fmt.Errorf("%w: __localdexCalc is not a function", ErrInternal)
	}
	return &vmInstance{rt: rt, calc: fn}, nil
}

// execCalcInVM runs __localdexCalc inside a single VM with ctx cancellation wired to rt.Interrupt
// and panic recovery.
// Why: runCalc is stateless and read-only, so a normal JS *goja.Exception (e.g. unsupported
// species in Gen 0 / Champions) does not corrupt globalThis and must keep the warm VM alive;
// destroying the VM on input errors would turn bad requests into a ~2s rebuild CPU DoS on 1C1G.
// Only cancellation/interruption, Go panics, or unexpected non-JS runtime errors mark the VM
// as poisoned so it is discarded and lazily recreated.
func execCalcInVM(ctx context.Context, inst *vmInstance, payloadBytes []byte) (jsResp *jsCalcResponse, poisoned bool, err error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, false, ctxErr
	}

	if ctx.Done() != nil {
		stopInterrupt := context.AfterFunc(ctx, func() {
			inst.rt.Interrupt("calculation cancelled")
		})
		defer func() {
			// If stopInterrupt returns false, the interrupt callback already ran or is in flight;
			// discard this VM so a late Interrupt call can never bleed into the next borrower.
			if !stopInterrupt() {
				poisoned = true
			}
		}()
	}

	defer func() {
		if r := recover(); r != nil {
			poisoned = true
			err = fmt.Errorf("%w: damage engine panic: %v", ErrInternal, r)
		}
	}()

	val, callErr := inst.calc(goja.Undefined(), inst.rt.ToValue(string(payloadBytes)))
	if callErr != nil {
		var interrupted *goja.InterruptedError
		if errors.As(callErr, &interrupted) {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, true, ctxErr
			}
			return nil, true, fmt.Errorf("伤害计算已中断")
		}
		var jsErr *goja.Exception
		if errors.As(callErr, &jsErr) && ctx.Err() == nil {
			return nil, false, fmt.Errorf("%s", jsErr.Value().String())
		}
		return nil, true, callErr
	}

	var parsed jsCalcResponse
	if uErr := json.Unmarshal([]byte(val.String()), &parsed); uErr != nil {
		return nil, false, fmt.Errorf("unmarshal calc response: %w", uErr)
	}
	return &parsed, false, nil
}

type jsRawDesc struct {
	AttackBoost         int    `json:"attackBoost,omitempty"`
	AttackEVs           string `json:"attackEVs,omitempty"`
	AttackerItem        string `json:"attackerItem,omitempty"`
	AttackerAbility     string `json:"attackerAbility,omitempty"`
	IsBurned            bool   `json:"isBurned,omitempty"`
	AttackerTera        string `json:"attackerTera,omitempty"`
	AttackerName        string `json:"attackerName,omitempty"`
	IsHelpingHand       bool   `json:"isHelpingHand,omitempty"`
	IsCharge            bool   `json:"isCharge,omitempty"`
	IsFireBoost         bool   `json:"isFireBoost,omitempty"`
	MoveName            string `json:"moveName,omitempty"`
	MoveBP              int    `json:"moveBP,omitempty"`
	MoveType            string `json:"moveType,omitempty"`
	Hits                int    `json:"hits,omitempty"`
	DefenseBoost        int    `json:"defenseBoost,omitempty"`
	HPEVs               string `json:"HPEVs,omitempty"`
	DefenseEVs          string `json:"defenseEVs,omitempty"`
	DefenderItem        string `json:"defenderItem,omitempty"`
	DefenderAbility     string `json:"defenderAbility,omitempty"`
	DefenderTera        string `json:"defenderTera,omitempty"`
	IsDefenderDynamaxed bool   `json:"isDefenderDynamaxed,omitempty"`
	IsProtected         bool   `json:"isProtected,omitempty"`
	DefenderName        string `json:"defenderName,omitempty"`
	Weather             string `json:"weather,omitempty"`
	Terrain             string `json:"terrain,omitempty"`
	IsReflect           bool   `json:"isReflect,omitempty"`
	IsLightScreen       bool   `json:"isLightScreen,omitempty"`
	IsAuroraVeil        bool   `json:"isAuroraVeil,omitempty"`
	IsCritical          bool   `json:"isCritical,omitempty"`
	IsWonderRoom        bool   `json:"isWonderRoom,omitempty"`
	IsBeadsOfRuin       bool   `json:"isBeadsOfRuin,omitempty"`
	IsSwordOfRuin       bool   `json:"isSwordOfRuin,omitempty"`
	IsTabletsOfRuin     bool   `json:"isTabletsOfRuin,omitempty"`
	IsVesselOfRuin      bool   `json:"isVesselOfRuin,omitempty"`
}

type jsCalcResponse struct {
	Min               int       `json:"min"`
	Max               int       `json:"max"`
	Average           float64   `json:"average"`
	MinPercent        float64   `json:"minPercent"`
	MaxPercent        float64   `json:"maxPercent"`
	DefenderHP        int       `json:"defenderHp"`
	Description       string    `json:"description"`
	DamageRolls       []int     `json:"damageRolls"`
	RawDesc           jsRawDesc `json:"rawDesc"`
	MoveType          string    `json:"moveType"`
	DefenderTypes     []string  `json:"defenderTypes"`
	TypeEffectiveness float64   `json:"typeEffectiveness"`
	HasStab           bool      `json:"hasStab"`
	KoText            string    `json:"koText"`
}

func natureZhToEn(natureZh string) string {
	if natureZh == "" {
		return "Serious"
	}
	if en, ok := natureZhToEnMap[natureZh]; ok {
		return en
	}
	// If already English, check if it matches any known English value
	for _, en := range natureZhToEnMap {
		if strings.EqualFold(en, natureZh) {
			return en
		}
	}
	return "Serious"
}

func buildPokemonOpts(poke *PokemonCalcInput, abilityEn, itemEn string) map[string]any {
	level := poke.Level
	if level == 0 {
		level = 50
	}
	abilityOn := true
	if poke.AbilityOn != nil {
		abilityOn = *poke.AbilityOn
	}
	opts := map[string]any{
		"level":       level,
		"nature":      natureZhToEn(poke.Nature),
		"abilityOn":   abilityOn,
		"isDynamaxed": poke.IsDynamaxed,
	}
	if abilityEn != "" {
		opts["ability"] = abilityEn
	}
	if itemEn != "" {
		opts["item"] = itemEn
	}
	if poke.Gender != "" {
		opts["gender"] = poke.Gender
	}
	if evs := poke.EVs.toMap(); evs != nil {
		opts["evs"] = evs
	}
	if ivs := poke.IVs.toMap(); ivs != nil {
		opts["ivs"] = ivs
	}
	if boosts := poke.Boosts.toMap(); boosts != nil {
		opts["boosts"] = boosts
	}
	if poke.CurHP != nil {
		opts["curHP"] = *poke.CurHP
	}
	if poke.Status != "" {
		if mapped, ok := statusMap[poke.Status]; ok && mapped != "" {
			opts["status"] = mapped
		}
		if poke.Status == "tox" {
			opts["toxicCounter"] = poke.ToxicCounter
		}
	}
	if poke.TeraType != "" {
		if en, ok := typeZhToEn[poke.TeraType]; ok {
			opts["teraType"] = en
		} else {
			opts["teraType"] = poke.TeraType
		}
	}
	if poke.AlliesFainted != nil {
		opts["alliesFainted"] = *poke.AlliesFainted
	}
	if poke.BoostedStat != "" {
		opts["boostedStat"] = poke.BoostedStat
	}
	if poke.Overrides != nil {
		ov := map[string]any{}
		if bs := poke.Overrides.BaseStats.toMap(); bs != nil {
			ov["baseStats"] = bs
		}
		if len(poke.Overrides.Types) > 0 {
			types := make([]string, 0, len(poke.Overrides.Types))
			for _, t := range poke.Overrides.Types {
				if t == "" {
					continue
				}
				if en, ok := typeZhToEn[t]; ok {
					types = append(types, en)
				} else {
					types = append(types, t)
				}
			}
			if len(types) > 0 {
				ov["types"] = types
			}
		}
		if len(ov) > 0 {
			opts["overrides"] = ov
		}
	}
	return opts
}

func prepareCalcPayload(ctx context.Context, input DamageCalcInput, lookup NameLookup) ([]byte, error) {
	if input.Generation == nil || input.Attacker == nil || input.Defender == nil || input.Move == nil {
		return nil, fmt.Errorf("缺少必填字段：generation, attacker, defender, move")
	}
	if input.Attacker.PokemonID == "" && strings.TrimSpace(input.Attacker.Name) == "" {
		return nil, fmt.Errorf("attacker 必须提供 pokemonId 或 name")
	}
	if input.Defender.PokemonID == "" && strings.TrimSpace(input.Defender.Name) == "" {
		return nil, fmt.Errorf("defender 必须提供 pokemonId 或 name")
	}
	if input.Move.ID == "" && strings.TrimSpace(input.Move.Name) == "" {
		return nil, fmt.Errorf("move 必须提供 id 或 name")
	}

	gen := *input.Generation

	// Resolve names
	atkNameEn, err := lookup.PokemonNameEn(ctx, PokemonLookupOpts{
		PokemonID: string(input.Attacker.PokemonID),
		FormID:    string(input.Attacker.FormID),
		Name:      input.Attacker.Name,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: resolve attacker pokemon: %v", ErrInternal, err)
	}
	if atkNameEn == "" {
		atkNameEn = strings.TrimSpace(input.Attacker.Name)
	}
	if atkNameEn == "" {
		return nil, fmt.Errorf("未找到攻击方宝可梦（pokemonId=%q, formId=%q）", string(input.Attacker.PokemonID), string(input.Attacker.FormID))
	}

	atkAbilityEn, err := lookup.EntityNameEn(ctx, "ability", string(input.Attacker.AbilityID), input.Attacker.Ability)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve attacker ability: %v", ErrInternal, err)
	}
	if atkAbilityEn == "" {
		atkAbilityEn = input.Attacker.Ability
	}

	atkItemEn, err := lookup.EntityNameEn(ctx, "item", string(input.Attacker.ItemID), input.Attacker.Item)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve attacker item: %v", ErrInternal, err)
	}
	if atkItemEn == "" {
		atkItemEn = input.Attacker.Item
	}

	defNameEn, err := lookup.PokemonNameEn(ctx, PokemonLookupOpts{
		PokemonID: string(input.Defender.PokemonID),
		FormID:    string(input.Defender.FormID),
		Name:      input.Defender.Name,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: resolve defender pokemon: %v", ErrInternal, err)
	}
	if defNameEn == "" {
		defNameEn = strings.TrimSpace(input.Defender.Name)
	}
	if defNameEn == "" {
		return nil, fmt.Errorf("未找到防守方宝可梦（pokemonId=%q, formId=%q）", string(input.Defender.PokemonID), string(input.Defender.FormID))
	}

	defAbilityEn, err := lookup.EntityNameEn(ctx, "ability", string(input.Defender.AbilityID), input.Defender.Ability)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve defender ability: %v", ErrInternal, err)
	}
	if defAbilityEn == "" {
		defAbilityEn = input.Defender.Ability
	}

	defItemEn, err := lookup.EntityNameEn(ctx, "item", string(input.Defender.ItemID), input.Defender.Item)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve defender item: %v", ErrInternal, err)
	}
	if defItemEn == "" {
		defItemEn = input.Defender.Item
	}

	moveNameEn, err := lookup.EntityNameEn(ctx, "move", string(input.Move.ID), input.Move.Name)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve move: %v", ErrInternal, err)
	}
	if moveNameEn == "" {
		moveNameEn = strings.TrimSpace(input.Move.Name)
	}
	if moveNameEn == "" {
		return nil, fmt.Errorf("未找到招式（id=%q）", string(input.Move.ID))
	}

	moveOpts := map[string]any{
		"isCrit":            input.Move.IsCrit,
		"useZ":              input.Move.UseZ,
		"useMax":            input.Attacker.IsDynamaxed || input.Move.UseMax,
		"isStellarFirstUse": input.Move.IsStellarFirstUse,
		"species":           atkNameEn,
	}
	if atkAbilityEn != "" {
		moveOpts["ability"] = atkAbilityEn
	}
	if atkItemEn != "" {
		moveOpts["item"] = atkItemEn
	}
	if input.Move.Hits != nil {
		moveOpts["hits"] = *input.Move.Hits
	}
	if input.Move.TimesUsed != nil {
		moveOpts["timesUsed"] = *input.Move.TimesUsed
	}
	if input.Move.TimesUsedWithMetronome != nil {
		moveOpts["timesUsedWithMetronome"] = *input.Move.TimesUsedWithMetronome
	}
	if input.Move.Overrides != nil {
		mo := map[string]any{}
		if input.Move.Overrides.BasePower != nil {
			mo["basePower"] = *input.Move.Overrides.BasePower
		}
		if input.Move.Overrides.Type != "" {
			if en, ok := typeZhToEn[input.Move.Overrides.Type]; ok {
				mo["type"] = en
			} else {
				mo["type"] = input.Move.Overrides.Type
			}
		}
		if input.Move.Overrides.Category != "" {
			if en, ok := moveCategoryZhToEn[input.Move.Overrides.Category]; ok {
				mo["category"] = en
			} else {
				mo["category"] = input.Move.Overrides.Category
			}
		}
		if len(mo) > 0 {
			moveOpts["overrides"] = mo
		}
	}

	fieldOpts := map[string]any{
		"gameType": "Singles",
	}
	if input.Field != nil {
		if strings.EqualFold(input.Field.GameType, "doubles") {
			fieldOpts["gameType"] = "Doubles"
		}
		if w, ok := weatherKeyToEn[input.Field.Weather]; ok {
			fieldOpts["weather"] = w
		}
		if t, ok := terrainKeyToEn[input.Field.Terrain]; ok {
			fieldOpts["terrain"] = t
		}
		fieldOpts["isGravity"] = input.Field.IsGravity
		fieldOpts["isMagicRoom"] = input.Field.IsMagicRoom
		fieldOpts["isWonderRoom"] = input.Field.IsWonderRoom
		fieldOpts["isBeadsOfRuin"] = input.Field.IsBeadsOfRuin
		fieldOpts["isTabletsOfRuin"] = input.Field.IsTabletsOfRuin
		fieldOpts["isSwordOfRuin"] = input.Field.IsSwordOfRuin
		fieldOpts["isVesselOfRuin"] = input.Field.IsVesselOfRuin
		if input.Field.AttackerSide != nil {
			fieldOpts["attackerSide"] = input.Field.AttackerSide
		}
		if input.Field.DefenderSide != nil {
			fieldOpts["defenderSide"] = input.Field.DefenderSide
		}
	}

	reqPayload := map[string]any{
		"generation":     gen,
		"atkNameEn":      atkNameEn,
		"atkDisplayName": input.Attacker.Name,
		"attackerOpts":   buildPokemonOpts(input.Attacker, atkAbilityEn, atkItemEn),
		"defNameEn":      defNameEn,
		"defDisplayName": input.Defender.Name,
		"defenderOpts":   buildPokemonOpts(input.Defender, defAbilityEn, defItemEn),
		"moveNameEn":     moveNameEn,
		"moveOpts":       moveOpts,
		"fieldOpts":      fieldOpts,
	}

	payloadBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal calc request: %w", err)
	}
	return payloadBytes, nil
}

func assembleCalcResult(ctx context.Context, jsResp *jsCalcResponse, input *DamageCalcInput, lookup NameLookup) *DamageCalcResult {
	breakdown := buildBreakdown(ctx, jsResp, input, lookup)
	descZh := buildChineseDescription(jsResp, input)

	return &DamageCalcResult{
		Min:           jsResp.Min,
		Max:           jsResp.Max,
		Average:       jsResp.Average,
		MinPercent:    jsResp.MinPercent,
		MaxPercent:    jsResp.MaxPercent,
		DefenderHP:    jsResp.DefenderHP,
		Description:   jsResp.Description,
		DescriptionZh: descZh,
		DamageRolls:   jsResp.DamageRolls,
		Breakdown:     breakdown,
	}
}

func CalculateDamage(ctx context.Context, input DamageCalcInput, lookup NameLookup) (*DamageCalcResult, error) {
	payloadBytes, err := prepareCalcPayload(ctx, input, lookup)
	if err != nil {
		return nil, err
	}

	pool := getVMPool()
	inst, err := pool.acquire(ctx)
	if err != nil {
		return nil, err
	}
	jsResp, poisoned, err := execCalcInVM(ctx, inst, payloadBytes)
	pool.release(inst, poisoned)
	if err != nil {
		return nil, err
	}

	return assembleCalcResult(ctx, jsResp, &input, lookup), nil
}

// CalculateDamageBatch evaluates up to MaxBatchSize damage calculations sequentially
// while holding a single warm VM slot, isolating per-item errors so one invalid item
// never aborts the batch and discarding/recreating the VM if an item poisons it.
func CalculateDamageBatch(ctx context.Context, inputs []DamageCalcInput, lookup NameLookup) ([]DamageCalcBatchItemResult, error) {
	if len(inputs) == 0 {
		return make([]DamageCalcBatchItemResult, 0), nil
	}
	if len(inputs) > MaxBatchSize {
		return nil, fmt.Errorf("单次批量计算最多支持 %d 条", MaxBatchSize)
	}

	results := make([]DamageCalcBatchItemResult, len(inputs))
	pool := getVMPool()
	inst, err := pool.acquire(ctx)
	if err != nil {
		return nil, err
	}
	poisoned := false
	defer func() {
		if inst != nil {
			pool.release(inst, poisoned)
		}
	}()

	for i := range inputs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		payloadBytes, prepErr := prepareCalcPayload(ctx, inputs[i], lookup)
		if prepErr != nil {
			results[i] = DamageCalcBatchItemResult{Error: prepErr.Error()}
			continue
		}

		if inst == nil {
			inst, err = pool.acquire(ctx)
			if err != nil {
				return nil, err
			}
			poisoned = false
		}

		jsResp, itemPoisoned, calcErr := execCalcInVM(ctx, inst, payloadBytes)
		if itemPoisoned {
			pool.release(inst, true)
			inst = nil
			poisoned = false
		}
		if calcErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			results[i] = DamageCalcBatchItemResult{Error: calcErr.Error()}
			continue
		}
		results[i] = DamageCalcBatchItemResult{
			Data: assembleCalcResult(ctx, jsResp, &inputs[i], lookup),
		}
	}

	return results, nil
}

func formatFloatCompact(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func getWeatherEffect(weather, moveType string) string {
	if (weather == "Sun" || weather == "Harsh Sunshine") && moveType == "Fire" {
		return "boost"
	}
	if (weather == "Sun" || weather == "Harsh Sunshine") && moveType == "Water" {
		return "reduce"
	}
	if (weather == "Rain" || weather == "Heavy Rain") && moveType == "Water" {
		return "boost"
	}
	if (weather == "Rain" || weather == "Heavy Rain") && moveType == "Fire" {
		return "reduce"
	}
	return "neutral"
}

func getTerrainEffect(terrain, moveType string) string {
	if terrain == "Electric" && moveType == "Electric" {
		return "boost"
	}
	if terrain == "Grassy" && moveType == "Grass" {
		return "boost"
	}
	if terrain == "Psychic" && moveType == "Psychic" {
		return "boost"
	}
	if terrain == "Misty" && moveType == "Dragon" {
		return "reduce"
	}
	if terrain == "Grassy" && moveType == "Ground" {
		return "reduce"
	}
	return "neutral"
}

func formatModifierValue(mod *DamageModifierInfo) string {
	if mod.EffectType == effectTypeStatMultiply && mod.AffectedStat != nil {
		label := battleStatLabels[*mod.AffectedStat]
		if label == "" {
			label = "能力"
		}
		return fmt.Sprintf("%s×%s", label, formatFloatCompact(mod.Value))
	}
	return fmt.Sprintf("×%s", formatFloatCompact(mod.Value))
}

func pushModifierFactor(factors *[]DamageFactor, mod *DamageModifierInfo, name, defaultEffect, category, side string) {
	var value string
	effect := defaultEffect
	if mod != nil && mod.Value != 1 {
		value = formatModifierValue(mod)
		if side == "defender" && mod.EffectType == effectTypeStatMultiply {
			// Defense/SpD stat multiplier on defender: >1 reduces damage taken, <1 increases it.
			if mod.Value > 1 {
				effect = "reduce"
			} else {
				effect = "boost"
			}
		} else {
			// Direct damage/power multiplier (either side) or attacker stat multiplier: >1 boosts damage, <1 reduces it.
			if mod.Value > 1 {
				effect = "boost"
			} else {
				effect = "reduce"
			}
		}
	}
	*factors = append(*factors, DamageFactor{
		Name:     name,
		Effect:   effect,
		Value:    value,
		Category: category,
	})
}

func buildBreakdown(ctx context.Context, resp *jsCalcResponse, input *DamageCalcInput, lookup NameLookup) DamageBreakdown {
	rawDesc := resp.RawDesc
	factors := make([]DamageFactor, 0, 8)
	moveType := resp.MoveType
	gen := *input.Generation

	// 1. Type effectiveness
	if resp.TypeEffectiveness != 1 {
		name := "效果不佳"
		effect := "reduce"
		if resp.TypeEffectiveness > 1 {
			name = "效果拔群"
			effect = "boost"
		}
		factors = append(factors, DamageFactor{
			Name:     name,
			Effect:   effect,
			Value:    "×" + formatFloatCompact(resp.TypeEffectiveness),
			Category: "type",
		})
	}

	// 2. STAB
	if resp.HasStab {
		factors = append(factors, DamageFactor{
			Name:     "本属性加成",
			Effect:   "boost",
			Value:    stabMultiplier,
			Category: "stab",
		})
	}

	// 3. Weather
	if rawDesc.Weather != "" {
		wZh := weatherEnToZh[rawDesc.Weather]
		if wZh == "" {
			wZh = rawDesc.Weather
		}
		if we := getWeatherEffect(rawDesc.Weather, moveType); we != "neutral" {
			val := weatherReduce
			if we == "boost" {
				val = weatherBoost
			}
			factors = append(factors, DamageFactor{
				Name:     wZh,
				Effect:   we,
				Value:    val,
				Category: "weather",
			})
		}
	}

	// 4. Terrain
	if rawDesc.Terrain != "" {
		tZh := terrainEnToZh[rawDesc.Terrain]
		if tZh == "" {
			tZh = rawDesc.Terrain
		}
		if te := getTerrainEffect(rawDesc.Terrain, moveType); te != "neutral" {
			val := terrainReduce
			if te == "boost" {
				val = terrainBoost
			}
			factors = append(factors, DamageFactor{
				Name:     tZh,
				Effect:   te,
				Value:    val,
				Category: "terrain",
			})
		}
	}

	// 5. Attacker ability
	if rawDesc.AttackerAbility != "" {
		mod, _ := lookup.GetDamageModifier(ctx, "ability", string(input.Attacker.AbilityID), input.Attacker.Ability, gen)
		name := input.Attacker.Ability
		if name == "" {
			name = rawDesc.AttackerAbility
		}
		pushModifierFactor(&factors, mod, name, "boost", "ability", "attacker")
	}

	// 6. Defender ability
	if rawDesc.DefenderAbility != "" {
		mod, _ := lookup.GetDamageModifier(ctx, "ability", string(input.Defender.AbilityID), input.Defender.Ability, gen)
		name := input.Defender.Ability
		if name == "" {
			name = rawDesc.DefenderAbility
		}
		pushModifierFactor(&factors, mod, name, "reduce", "ability", "defender")
	}

	// 7. Attacker item
	if rawDesc.AttackerItem != "" {
		mod, _ := lookup.GetDamageModifier(ctx, "item", string(input.Attacker.ItemID), input.Attacker.Item, gen)
		name := input.Attacker.Item
		if name == "" {
			name = rawDesc.AttackerItem
		}
		pushModifierFactor(&factors, mod, name, "boost", "item", "attacker")
	}

	// 8. Defender item
	if rawDesc.DefenderItem != "" {
		name := input.Defender.Item
		if name == "" {
			name = rawDesc.DefenderItem
		}
		if _, isBerry := berryResistType[rawDesc.DefenderItem]; isBerry {
			val := "×0.5"
			if rawDesc.DefenderAbility == "Ripen" {
				val = "×0.25"
			}
			factors = append(factors, DamageFactor{
				Name:     name,
				Effect:   "reduce",
				Value:    val,
				Category: "item",
			})
		} else {
			mod, _ := lookup.GetDamageModifier(ctx, "item", string(input.Defender.ItemID), input.Defender.Item, gen)
			pushModifierFactor(&factors, mod, name, "reduce", "item", "defender")
		}
	}

	// 9. Burn
	if rawDesc.IsBurned {
		factors = append(factors, DamageFactor{
			Name:     "烧伤",
			Effect:   "reduce",
			Value:    burnMultiplier,
			Category: "status",
		})
	}

	// 10. Critical
	if rawDesc.IsCritical {
		factors = append(factors, DamageFactor{
			Name:     "暴击",
			Effect:   "boost",
			Value:    criticalMultiplier,
			Category: "critical",
		})
	}

	// 11. Screens
	screenVal := screenSingles
	if input.Field != nil && strings.EqualFold(input.Field.GameType, "doubles") {
		screenVal = screenDoubles
	}
	if rawDesc.IsReflect {
		factors = append(factors, DamageFactor{Name: "反射壁", Effect: "reduce", Value: screenVal, Category: "field"})
	}
	if rawDesc.IsLightScreen {
		factors = append(factors, DamageFactor{Name: "光墙", Effect: "reduce", Value: screenVal, Category: "field"})
	}
	if rawDesc.IsAuroraVeil {
		factors = append(factors, DamageFactor{Name: "极光幕", Effect: "reduce", Value: screenVal, Category: "field"})
	}

	// 12. Helping Hand / Charge / Fire Boost
	if rawDesc.IsHelpingHand {
		factors = append(factors, DamageFactor{Name: "帮助", Effect: "boost", Value: helpingHandMultiplier, Category: "field"})
	}
	if rawDesc.IsCharge {
		factors = append(factors, DamageFactor{Name: "充电", Effect: "boost", Value: "×2", Category: "field"})
	}
	if rawDesc.IsFireBoost {
		factors = append(factors, DamageFactor{Name: "引火增益", Effect: "boost", Value: "×1.5", Category: "field"})
	}

	// 13. Ruin abilities
	if rawDesc.IsBeadsOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之珠", Effect: "boost", Category: "field"})
	}
	if rawDesc.IsSwordOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之剑", Effect: "boost", Category: "field"})
	}
	if rawDesc.IsTabletsOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之碑", Effect: "reduce", Category: "field"})
	}
	if rawDesc.IsVesselOfRuin {
		factors = append(factors, DamageFactor{Name: "灾祸之鼎", Effect: "reduce", Category: "field"})
	}

	// 14. Protect
	if rawDesc.IsProtected {
		factors = append(factors, DamageFactor{Name: "守住", Effect: "reduce", Value: protectMultiplier, Category: "field"})
	}

	// 15. Tera
	if rawDesc.AttackerTera != "" {
		tZh := typeEnToZh[rawDesc.AttackerTera]
		if tZh == "" {
			tZh = rawDesc.AttackerTera
		}
		factors = append(factors, DamageFactor{
			Name:     fmt.Sprintf("太晶(%s)", tZh),
			Effect:   "boost",
			Category: "type",
		})
	}

	return DamageBreakdown{
		TypeEffectiveness: resp.TypeEffectiveness,
		Stab:              resp.HasStab,
		Factors:           factors,
	}
}

var (
	reEvDesc       = regexp.MustCompile(`^(\d+\+?)\s*(\w+)$`)
	reGuarNHKO     = regexp.MustCompile(`^guaranteed (\d)HKO`)
	reGuarKOTurns  = regexp.MustCompile(`^guaranteed KO in (\d+) turns`)
	reChanceOHKO   = regexp.MustCompile(`^(?:approx\. )?(\d+\.?\d*)% chance to OHKO`)
	reChanceNHKO   = regexp.MustCompile(`^(?:approx\. )?(\d+\.?\d*)% chance to (\d)HKO`)
	rePossibleNHKO = regexp.MustCompile(`possible (\d)HKO`)
	reMultiSpace   = regexp.MustCompile(` +`)
	reNumBeforeZh  = regexp.MustCompile(`([\d%+])([\p{Han}])`)
	reZhBeforeNum  = regexp.MustCompile(`([\p{Han}])(\d)`)
)

func evDescToZh(evDesc string) string {
	if evDesc == "" {
		return ""
	}
	m := reEvDesc.FindStringSubmatch(evDesc)
	if len(m) != 3 {
		return evDesc
	}
	statZh := statZhMap[m[2]]
	if statZh == "" {
		statZh = m[2]
	}
	return m[1] + " " + statZh
}

func nToZh(n int) string {
	switch n {
	case 1:
		return "一"
	case 2:
		return "两"
	case 3:
		return "三"
	case 4:
		return "四"
	case 5:
		return "五"
	case 6:
		return "六"
	default:
		return strconv.Itoa(n)
	}
}

func translateKoChance(text string) string {
	if text == "" {
		return ""
	}
	if text == "guaranteed OHKO" {
		return "确定一击必杀"
	}
	if m := reGuarNHKO.FindStringSubmatch(text); len(m) == 2 {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("确定%s次击杀", nToZh(n))
	}
	if m := reGuarKOTurns.FindStringSubmatch(text); len(m) == 2 {
		return fmt.Sprintf("确定%s回合击杀", m[1])
	}
	if m := reChanceOHKO.FindStringSubmatch(text); len(m) == 2 {
		return fmt.Sprintf("%s%%概率一击必杀", m[1])
	}
	if m := reChanceNHKO.FindStringSubmatch(text); len(m) == 3 {
		n, _ := strconv.Atoi(m[2])
		return fmt.Sprintf("%s%%概率%s次击杀", m[1], nToZh(n))
	}
	if m := rePossibleNHKO.FindStringSubmatch(text); len(m) == 2 {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("可能%s次击杀", nToZh(n))
	}
	if strings.Contains(text, "not a KO") {
		return "无法击杀"
	}
	return text
}

func buildChineseDescription(resp *jsCalcResponse, input *DamageCalcInput) string {
	rawDesc := resp.RawDesc
	parts := make([]string, 0, 24)

	// Attacker
	if rawDesc.AttackBoost != 0 {
		prefix := ""
		if rawDesc.AttackBoost > 0 {
			prefix = "+"
		}
		parts = append(parts, fmt.Sprintf("%s%d", prefix, rawDesc.AttackBoost))
	}
	if ev := evDescToZh(rawDesc.AttackEVs); ev != "" {
		parts = append(parts, ev)
	}
	if rawDesc.AttackerItem != "" {
		if input.Attacker.Item != "" {
			parts = append(parts, input.Attacker.Item)
		} else {
			parts = append(parts, rawDesc.AttackerItem)
		}
	}
	if rawDesc.AttackerAbility != "" {
		if input.Attacker.Ability != "" {
			parts = append(parts, input.Attacker.Ability)
		} else {
			parts = append(parts, rawDesc.AttackerAbility)
		}
	}
	if rawDesc.IsBurned {
		parts = append(parts, "烧伤")
	}
	if rawDesc.AttackerTera != "" {
		tZh := typeEnToZh[rawDesc.AttackerTera]
		if tZh == "" {
			tZh = rawDesc.AttackerTera
		}
		parts = append(parts, "太晶"+tZh)
	}
	atkName := input.Attacker.Name
	if atkName == "" {
		atkName = rawDesc.AttackerName
	}
	parts = append(parts, atkName)

	if rawDesc.IsHelpingHand {
		parts = append(parts, "(帮助)")
	}
	if rawDesc.IsCharge {
		parts = append(parts, "(充电)")
	}
	if rawDesc.IsFireBoost {
		parts = append(parts, "(引火)")
	}

	moveName := input.Move.Name
	if moveName == "" {
		moveName = rawDesc.MoveName
	}
	parts = append(parts, "的", moveName)

	moveDetails := make([]string, 0, 2)
	if rawDesc.MoveBP != 0 {
		moveDetails = append(moveDetails, fmt.Sprintf("%d威力", rawDesc.MoveBP))
	}
	if rawDesc.MoveType != "" {
		tZh := typeEnToZh[rawDesc.MoveType]
		if tZh == "" {
			tZh = rawDesc.MoveType
		}
		moveDetails = append(moveDetails, tZh)
	}
	if len(moveDetails) > 0 {
		parts = append(parts, fmt.Sprintf("(%s)", strings.Join(moveDetails, " ")))
	}
	if rawDesc.Hits != 0 {
		parts = append(parts, fmt.Sprintf("(%d次)", rawDesc.Hits))
	}

	parts = append(parts, "对")

	// Defender
	if rawDesc.DefenseBoost != 0 {
		prefix := ""
		if rawDesc.DefenseBoost > 0 {
			prefix = "+"
		}
		parts = append(parts, fmt.Sprintf("%s%d", prefix, rawDesc.DefenseBoost))
	}
	if hpEv := evDescToZh(rawDesc.HPEVs); hpEv != "" {
		parts = append(parts, hpEv)
	}
	if defEv := evDescToZh(rawDesc.DefenseEVs); defEv != "" {
		parts = append(parts, "/ "+defEv)
	}
	if rawDesc.DefenderItem != "" {
		if input.Defender.Item != "" {
			parts = append(parts, input.Defender.Item)
		} else {
			parts = append(parts, rawDesc.DefenderItem)
		}
	}
	if rawDesc.DefenderAbility != "" {
		if input.Defender.Ability != "" {
			parts = append(parts, input.Defender.Ability)
		} else {
			parts = append(parts, rawDesc.DefenderAbility)
		}
	}
	if rawDesc.DefenderTera != "" {
		tZh := typeEnToZh[rawDesc.DefenderTera]
		if tZh == "" {
			tZh = rawDesc.DefenderTera
		}
		parts = append(parts, "太晶"+tZh)
	}
	if rawDesc.IsDefenderDynamaxed {
		parts = append(parts, "极巨化")
	}
	if rawDesc.IsProtected {
		parts = append(parts, "守住中")
	}
	defName := input.Defender.Name
	if defName == "" {
		defName = rawDesc.DefenderName
	}
	parts = append(parts, defName)

	// Field conditions
	conditions := make([]string, 0, 5)
	if rawDesc.Weather != "" {
		wZh := weatherEnToZh[rawDesc.Weather]
		if wZh == "" {
			wZh = rawDesc.Weather
		}
		conditions = append(conditions, wZh)
	}
	if rawDesc.Terrain != "" {
		tZh := terrainEnToZh[rawDesc.Terrain]
		if tZh == "" {
			tZh = rawDesc.Terrain
		}
		conditions = append(conditions, tZh)
	}
	if rawDesc.IsReflect {
		conditions = append(conditions, "反射壁")
	}
	if rawDesc.IsLightScreen {
		conditions = append(conditions, "光墙")
	}
	if rawDesc.IsAuroraVeil {
		conditions = append(conditions, "极光幕")
	}
	if rawDesc.IsCritical {
		conditions = append(conditions, "暴击")
	}
	if rawDesc.IsWonderRoom {
		conditions = append(conditions, "奇妙空间")
	}
	if len(conditions) > 0 {
		parts = append(parts, fmt.Sprintf("(%s)", strings.Join(conditions, "/")))
	}

	parts = append(parts, ":", fmt.Sprintf("%d-%d", resp.Min, resp.Max),
		fmt.Sprintf("(%s%% - %s%%)", formatFloatCompact(resp.MinPercent), formatFloatCompact(resp.MaxPercent)))

	if koText := translateKoChance(resp.KoText); koText != "" {
		parts = append(parts, "--", koText)
	}

	s := strings.Join(parts, " ")
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, " : ", ": ")
	s = strings.ReplaceAll(s, " 的 ", "的")
	s = reNumBeforeZh.ReplaceAllString(s, "$1 $2")
	s = reZhBeforeNum.ReplaceAllString(s, "$1 $2")
	return s
}
