package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// WarmupBattleEngine pre-compiles and initializes one warm goja runtime in the bounded VM pool.
func (s *Service) WarmupBattleEngine(ctx context.Context) error {
	return battle.Warmup(ctx)
}

// CalculateDamage resolves all IDs, assembles the JS engine payload, invokes battle.Eval,
// and enriches the raw engine output with Chinese breakdown factors and description.
func (s *Service) CalculateDamage(ctx context.Context, input DamageCalcInput) (*DamageCalcResult, error) {
	var formIDs, pokeIDs, abIDs, itIDs, mvIDs []int
	collectSideIDs := func(p *PokemonCalcInput) {
		if fid, ok := p.FormID.Int(); ok {
			formIDs = append(formIDs, fid)
		}
		if pid, ok := p.PokemonID.Int(); ok {
			pokeIDs = append(pokeIDs, pid)
		}
		if aid, ok := p.AbilityID.Int(); ok {
			abIDs = append(abIDs, aid)
		}
		if iid, ok := p.ItemID.Int(); ok {
			itIDs = append(itIDs, iid)
		}
	}
	collectSideIDs(input.Attacker)
	collectSideIDs(input.Defender)
	if mid, ok := input.Move.ID.Int(); ok {
		mvIDs = append(mvIDs, mid)
	}

	bundle, err := s.resolveBattleEntities(ctx, formIDs, pokeIDs, abIDs, itIDs, mvIDs)
	if err != nil {
		return nil, err
	}

	engineReq, rc, err := buildEngineRequest(input, bundle)
	if err != nil {
		return nil, err
	}

	engineResp, err := battle.Eval(ctx, engineReq)
	if err != nil {
		return nil, err
	}

	// Only fetch battle effect modifiers when smogon-calc actually reported an ability/item in rawDesc.
	// Modifier lookup is best-effort for breakdown display so transient lookup errors do not fail a valid calc.
	gen := *input.Generation
	var needAbIDs, needItIDs []int
	if engineResp.RawDesc.AttackerAbility != "" && rc.AtkAbilityID > 0 {
		needAbIDs = append(needAbIDs, rc.AtkAbilityID)
	}
	if engineResp.RawDesc.DefenderAbility != "" && rc.DefAbilityID > 0 {
		needAbIDs = append(needAbIDs, rc.DefAbilityID)
	}
	if engineResp.RawDesc.AttackerItem != "" && rc.AtkItemID > 0 {
		needItIDs = append(needItIDs, rc.AtkItemID)
	}
	if engineResp.RawDesc.DefenderItem != "" && rc.DefItemID > 0 {
		if _, isBerry := berryResistType[engineResp.RawDesc.DefenderItem]; !isBerry {
			needItIDs = append(needItIDs, rc.DefItemID)
		}
	}
	if len(needAbIDs) > 0 {
		rc.AbilityMods, _ = s.resolveBattleModifiers(ctx, "ability", needAbIDs, gen)
	}
	if len(needItIDs) > 0 {
		rc.ItemMods, _ = s.resolveBattleModifiers(ctx, "item", needItIDs, gen)
	}

	return assembleCalcResult(engineResp, rc), nil
}

// ── Parameter Assembly (battle.go owns all JS engine payload construction) ──

func natureIDToEn(natureID int) string {
	if def, ok := natureDefs[natureID]; ok && def.NameEn != "" {
		// smogon-calc expects Title Case English nature names (e.g. "Adamant", "Timid").
		return strings.ToUpper(def.NameEn[:1]) + def.NameEn[1:]
	}
	return "Serious"
}

func natureIDToZh(natureID int) string {
	if def, ok := natureDefs[natureID]; ok && def.NameZh != "" {
		return def.NameZh
	}
	return "认真"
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
		"nature":      natureIDToEn(poke.NatureID),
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
		if mapped := statusMap[poke.Status]; mapped != "" {
			opts["status"] = mapped
		}
		if poke.Status == "tox" || poke.Status == "剧毒" {
			opts["toxicCounter"] = poke.ToxicCounter
		}
	}
	if poke.TeraType != "" {
		opts["teraType"] = mapOrKey(typeZhToEn, poke.TeraType)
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
				if t != "" {
					types = append(types, mapOrKey(typeZhToEn, t))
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

func buildMoveOpts(move *MoveCalcInput, attacker *PokemonCalcInput, atkNameEn, atkAbilityEn, atkItemEn string) map[string]any {
	moveOpts := map[string]any{
		"isCrit":            move.IsCrit,
		"useZ":              move.UseZ,
		"useMax":            attacker.IsDynamaxed || move.UseMax,
		"isStellarFirstUse": move.IsStellarFirstUse,
		"species":           atkNameEn,
	}
	if atkAbilityEn != "" {
		moveOpts["ability"] = atkAbilityEn
	}
	if atkItemEn != "" {
		moveOpts["item"] = atkItemEn
	}
	if move.Hits != nil {
		moveOpts["hits"] = *move.Hits
	}
	if move.TimesUsed != nil {
		moveOpts["timesUsed"] = *move.TimesUsed
	}
	if move.TimesUsedWithMetronome != nil {
		moveOpts["timesUsedWithMetronome"] = *move.TimesUsedWithMetronome
	}
	if move.Overrides != nil {
		mo := map[string]any{}
		if move.Overrides.BasePower != nil {
			mo["basePower"] = *move.Overrides.BasePower
		}
		if move.Overrides.Type != "" {
			mo["type"] = mapOrKey(typeZhToEn, move.Overrides.Type)
		}
		if move.Overrides.Category != "" {
			mo["category"] = mapOrKey(moveCategoryZhToEn, move.Overrides.Category)
		}
		if len(mo) > 0 {
			moveOpts["overrides"] = mo
		}
	}
	return moveOpts
}

func buildFieldOpts(field *FieldCalcInput) (map[string]any, bool) {
	fieldOpts := map[string]any{
		"gameType": "Singles",
	}
	isDoubles := false
	if field == nil {
		return fieldOpts, false
	}
	if strings.EqualFold(field.GameType, "doubles") {
		fieldOpts["gameType"] = "Doubles"
		isDoubles = true
	}
	if w, ok := weatherKeyToEn[field.Weather]; ok {
		fieldOpts["weather"] = w
	}
	if t, ok := terrainKeyToEn[field.Terrain]; ok {
		fieldOpts["terrain"] = t
	}
	fieldOpts["isGravity"] = field.IsGravity
	fieldOpts["isMagicRoom"] = field.IsMagicRoom
	fieldOpts["isWonderRoom"] = field.IsWonderRoom
	fieldOpts["isBeadsOfRuin"] = field.IsBeadsOfRuin
	fieldOpts["isTabletsOfRuin"] = field.IsTabletsOfRuin
	fieldOpts["isSwordOfRuin"] = field.IsSwordOfRuin
	fieldOpts["isVesselOfRuin"] = field.IsVesselOfRuin
	if field.AttackerSide != nil {
		fieldOpts["attackerSide"] = field.AttackerSide
	}
	if field.DefenderSide != nil {
		fieldOpts["defenderSide"] = field.DefenderSide
	}
	return fieldOpts, isDoubles
}

func (b *battleEntityBundle) lookupPokemon(poke *PokemonCalcInput) (battleEntityNames, bool) {
	if fid, ok := poke.FormID.Int(); ok {
		if n, exists := b.forms[fid]; exists && n.NameEn != "" {
			return n, true
		}
	}
	if pid, ok := poke.PokemonID.Int(); ok {
		if n, exists := b.defaultPoke[pid]; exists && n.NameEn != "" {
			return n, true
		}
	}
	return battleEntityNames{}, false
}

// buildEngineRequest assembles the pure JS engine request and resolved display metadata
// from a validated ID-only DamageCalcInput and preloaded entity bundle.
func buildEngineRequest(input DamageCalcInput, bundle *battleEntityBundle) (battle.EngineRequest, resolvedCalcContext, error) {
	atkNames, ok := bundle.lookupPokemon(input.Attacker)
	if !ok {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到攻击方宝可梦（pokemonId=%q, formId=%q）", string(input.Attacker.PokemonID), string(input.Attacker.FormID))
	}
	defNames, ok := bundle.lookupPokemon(input.Defender)
	if !ok {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到防守方宝可梦（pokemonId=%q, formId=%q）", string(input.Defender.PokemonID), string(input.Defender.FormID))
	}
	moveID, _ := input.Move.ID.Int()
	moveNames, ok := bundle.moves[moveID]
	if !ok || moveNames.NameEn == "" {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到招式（id=%q）", string(input.Move.ID))
	}

	var atkAb, defAb, atkIt, defIt battleEntityNames
	atkAbID, hasAtkAb := input.Attacker.AbilityID.Int()
	if hasAtkAb {
		atkAb = bundle.abilities[atkAbID]
	}
	defAbID, hasDefAb := input.Defender.AbilityID.Int()
	if hasDefAb {
		defAb = bundle.abilities[defAbID]
	}
	atkItID, hasAtkIt := input.Attacker.ItemID.Int()
	if hasAtkIt {
		atkIt = bundle.items[atkItID]
	}
	defItID, hasDefIt := input.Defender.ItemID.Int()
	if hasDefIt {
		defIt = bundle.items[defItID]
	}

	fieldOpts, isDoubles := buildFieldOpts(input.Field)
	req := battle.EngineRequest{
		Generation:     *input.Generation,
		AtkNameEn:      atkNames.NameEn,
		AtkDisplayName: atkNames.NameZh,
		AttackerOpts:   buildPokemonOpts(input.Attacker, atkAb.NameEn, atkIt.NameEn),
		DefNameEn:      defNames.NameEn,
		DefDisplayName: defNames.NameZh,
		DefenderOpts:   buildPokemonOpts(input.Defender, defAb.NameEn, defIt.NameEn),
		MoveNameEn:     moveNames.NameEn,
		MoveOpts:       buildMoveOpts(input.Move, input.Attacker, atkNames.NameEn, atkAb.NameEn, atkIt.NameEn),
		FieldOpts:      fieldOpts,
	}
	rc := resolvedCalcContext{
		AtkNameZh:    atkNames.NameZh,
		DefNameZh:    defNames.NameZh,
		MoveNameZh:   moveNames.NameZh,
		AtkAbilityZh: atkAb.NameZh,
		DefAbilityZh: defAb.NameZh,
		AtkItemZh:    atkIt.NameZh,
		DefItemZh:    defIt.NameZh,
		AtkAbilityID: atkAbID,
		DefAbilityID: defAbID,
		AtkItemID:    atkItID,
		DefItemID:    defItID,
		IsDoubles:    isDoubles,
	}
	return req, rc, nil
}

// ── Batch Entity & Modifier Resolution (Zero N+1) ──

// splitCachedEntityIDs populates dst from nameCache for cached IDs and returns deduplicated misses.
func (s *Service) splitCachedEntityIDs(prefix string, ids []int, dst map[int]battleEntityNames) []int {
	var misses []int
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, seen := dst[id]; seen {
			continue
		}
		if cached, ok := s.nameCache.Get(prefix + strconv.Itoa(id)); ok {
			dst[id] = cached
			continue
		}
		dst[id] = battleEntityNames{}
		misses = append(misses, id)
	}
	return misses
}

func (s *Service) resolveBattleEntities(ctx context.Context, formIDs, pokemonIDs, abilityIDs, itemIDs, moveIDs []int) (*battleEntityBundle, error) {
	bundle := &battleEntityBundle{
		forms:       make(map[int]battleEntityNames, len(formIDs)),
		defaultPoke: make(map[int]battleEntityNames, len(pokemonIDs)),
		abilities:   make(map[int]battleEntityNames, len(abilityIDs)),
		items:       make(map[int]battleEntityNames, len(itemIDs)),
		moves:       make(map[int]battleEntityNames, len(moveIDs)),
	}

	missForms := s.splitCachedEntityIDs("form:", formIDs, bundle.forms)
	missDefaultPoke := s.splitCachedEntityIDs("pokedef:", pokemonIDs, bundle.defaultPoke)
	missAbilities := s.splitCachedEntityIDs("ability:", abilityIDs, bundle.abilities)
	missItems := s.splitCachedEntityIDs("item:", itemIDs, bundle.items)
	missMoves := s.splitCachedEntityIDs("move:", moveIDs, bundle.moves)

	var fallbackPokeIDs []int
	var formRows []store.PokemonFormModel
	if len(missForms) > 0 {
		var err error
		formRows, err = s.store.FindFormsByIDs(ctx, missForms)
		if err != nil {
			return nil, fmt.Errorf("%w: resolve forms: %v", ErrBattleInternal, err)
		}
		for _, f := range formRows {
			if derefStr(f.NameEn) == "" || f.IsDefault != 0 {
				fallbackPokeIDs = append(fallbackPokeIDs, f.PokemonID)
			}
		}
	}

	var defFormRows []store.PokemonFormModel
	if len(missDefaultPoke) > 0 {
		var err error
		defFormRows, err = s.store.FindDefaultFormsByPokemonIDs(ctx, missDefaultPoke)
		if err != nil {
			return nil, fmt.Errorf("%w: resolve default forms: %v", ErrBattleInternal, err)
		}
		fallbackPokeIDs = append(fallbackPokeIDs, missDefaultPoke...)
	}

	var pokeMap map[int]pokemonBasicRow
	if len(fallbackPokeIDs) > 0 {
		var err error
		pokeMap, err = s.pokemonMapByID(ctx, fallbackPokeIDs)
		if err != nil {
			return nil, fmt.Errorf("%w: resolve pokemon species: %v", ErrBattleInternal, err)
		}
	}

	for _, f := range formRows {
		species := pokeMap[f.PokemonID]
		pair := battleEntityNames{
			NameEn: firstNonEmpty(derefStr(f.NameEn), species.NameEn),
			NameZh: formDisplayNameZh(f.DisplayNameZh, f.NameZh, f.IsDefault != 0, species.NameZh),
		}
		bundle.forms[f.ID] = pair
		if pair.NameEn != "" {
			s.nameCache.Set("form:"+strconv.Itoa(f.ID), pair)
		}
	}

	defFormByPoke := make(map[int]store.PokemonFormModel, len(defFormRows))
	for _, f := range defFormRows {
		if _, exists := defFormByPoke[f.PokemonID]; !exists {
			defFormByPoke[f.PokemonID] = f
		}
	}
	for _, pid := range missDefaultPoke {
		species := pokeMap[pid]
		var formEn, formZh string
		if f, ok := defFormByPoke[pid]; ok {
			formEn = derefStr(f.NameEn)
			formZh = formDisplayNameZh(f.DisplayNameZh, f.NameZh, true, species.NameZh)
		}
		pair := battleEntityNames{
			NameEn: firstNonEmpty(formEn, species.NameEn),
			NameZh: firstNonEmpty(species.NameZh, formZh),
		}
		bundle.defaultPoke[pid] = pair
		if pair.NameEn != "" {
			s.nameCache.Set("pokedef:"+strconv.Itoa(pid), pair)
		}
	}

	if len(missAbilities) > 0 {
		rows, err := s.store.FindAbilitiesByIDs(ctx, missAbilities)
		if err != nil {
			return nil, fmt.Errorf("%w: resolve abilities: %v", ErrBattleInternal, err)
		}
		for _, a := range rows {
			pair := battleEntityNames{NameEn: derefStr(a.NameEn), NameZh: a.NameZh}
			bundle.abilities[a.ID] = pair
			if pair.NameEn != "" {
				s.nameCache.Set("ability:"+strconv.Itoa(a.ID), pair)
			}
		}
	}

	if len(missItems) > 0 {
		rows, err := s.store.FindItemsByIDs(ctx, missItems)
		if err != nil {
			return nil, fmt.Errorf("%w: resolve items: %v", ErrBattleInternal, err)
		}
		for _, it := range rows {
			pair := battleEntityNames{NameEn: derefStr(it.NameEn), NameZh: it.NameZh}
			bundle.items[it.ID] = pair
			if pair.NameEn != "" {
				s.nameCache.Set("item:"+strconv.Itoa(it.ID), pair)
			}
		}
	}

	if len(missMoves) > 0 {
		rows, err := s.store.FindMovesByIDs(ctx, missMoves)
		if err != nil {
			return nil, fmt.Errorf("%w: resolve moves: %v", ErrBattleInternal, err)
		}
		for _, mv := range rows {
			pair := battleEntityNames{NameEn: derefStr(mv.NameEn), NameZh: mv.NameZh}
			bundle.moves[mv.ID] = pair
			if pair.NameEn != "" {
				s.nameCache.Set("move:"+strconv.Itoa(mv.ID), pair)
			}
		}
	}

	return bundle, nil
}

func (s *Service) resolveBattleModifiers(ctx context.Context, kind string, entityIDs []int, generation int) (map[int]*damageModifierInfo, error) {
	out := make(map[int]*damageModifierInfo, len(entityIDs))
	var missIDs []int
	genStr := strconv.Itoa(generation)

	for _, id := range entityIDs {
		if id <= 0 {
			continue
		}
		if _, done := out[id]; done {
			continue
		}
		if cached, ok := s.modifierCache.Get(kind + ":" + strconv.Itoa(id) + "|" + genStr); ok {
			out[id] = cached
			continue
		}
		out[id] = nil
		missIDs = append(missIDs, id)
	}
	if len(missIDs) == 0 {
		return out, nil
	}

	rows, err := s.store.FindBattleEffectModifiersByIDs(ctx, kind, missIDs, generation)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve %s modifiers: %v", ErrBattleInternal, kind, err)
	}
	for _, id := range missIDs {
		var info *damageModifierInfo
		if row, ok := rows[id]; ok && row.ModifierValue != nil {
			info = &damageModifierInfo{
				Value:        *row.ModifierValue,
				EffectType:   row.EffectType,
				AffectedStat: row.AffectedStat,
			}
		}
		out[id] = info
		s.modifierCache.Set(kind+":"+strconv.Itoa(id)+"|"+genStr, info)
	}
	return out, nil
}
