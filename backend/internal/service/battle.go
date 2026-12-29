package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

const (
	DefaultQuickCalcLimit = 10
	MaxQuickCalcLimit     = 16 // 16 opponents * up to 4 moves = 64 <= battle.MaxBatchSize
	MaxQuickSelfMoves     = 4
)

var ErrBattleInternal = battle.ErrInternal

// FlexID unmarshals JSON string or numeric IDs (e.g. "25" or 25) into a trimmed string.
type FlexID string

func (f *FlexID) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = ""
		return nil
	}
	if strings.HasPrefix(s, "\"") {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		*f = FlexID(strings.TrimSpace(str))
		return nil
	}
	var num json.Number
	if err := json.Unmarshal(data, &num); err == nil {
		*f = FlexID(num.String())
		return nil
	}
	return fmt.Errorf("invalid id: %s", s)
}

// Int parses a strictly positive integer ID.
func (f FlexID) Int() (int, bool) {
	if f == "" {
		return 0, false
	}
	v, err := strconv.Atoi(string(f))
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// ── Single Damage Calculation DTOs (ID-Only Contract) ──

type BattleStatsTable struct {
	HP  *int `json:"hp,omitempty"`
	Atk *int `json:"atk,omitempty"`
	Def *int `json:"def,omitempty"`
	SpA *int `json:"spa,omitempty"`
	SpD *int `json:"spd,omitempty"`
	Spe *int `json:"spe,omitempty"`
}

func (s *BattleStatsTable) toMap() map[string]int {
	if s == nil {
		return nil
	}
	m := make(map[string]int)
	if s.HP != nil {
		m["hp"] = *s.HP
	}
	if s.Atk != nil {
		m["atk"] = *s.Atk
	}
	if s.Def != nil {
		m["def"] = *s.Def
	}
	if s.SpA != nil {
		m["spa"] = *s.SpA
	}
	if s.SpD != nil {
		m["spd"] = *s.SpD
	}
	if s.Spe != nil {
		m["spe"] = *s.Spe
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

type PokemonOverrides struct {
	BaseStats *BattleStatsTable `json:"baseStats,omitempty"`
	Types     []string          `json:"types,omitempty"`
}

type PokemonCalcInput struct {
	PokemonID     FlexID            `json:"pokemonId"`
	FormID        FlexID            `json:"formId,omitempty"`
	Level         int               `json:"level,omitempty"`
	NatureID      int               `json:"natureId,omitempty"`
	AbilityID     FlexID            `json:"abilityId,omitempty"`
	AbilityOn     *bool             `json:"abilityOn,omitempty"`
	ItemID        FlexID            `json:"itemId,omitempty"`
	Gender        string            `json:"gender,omitempty"`
	EVs           *BattleStatsTable `json:"evs,omitempty"`
	IVs           *BattleStatsTable `json:"ivs,omitempty"`
	Boosts        *BattleStatsTable `json:"boosts,omitempty"`
	CurHP         *int              `json:"curHP,omitempty"`
	Status        string            `json:"status,omitempty"`
	ToxicCounter  int               `json:"toxicCounter,omitempty"`
	TeraType      string            `json:"teraType,omitempty"`
	IsDynamaxed   bool              `json:"isDynamaxed,omitempty"`
	AlliesFainted *int              `json:"alliesFainted,omitempty"`
	BoostedStat   string            `json:"boostedStat,omitempty"`
	Overrides     *PokemonOverrides `json:"overrides,omitempty"`
}

type MoveOverrides struct {
	BasePower *int   `json:"basePower,omitempty"`
	Type      string `json:"type,omitempty"`
	Category  string `json:"category,omitempty"`
}

type MoveCalcInput struct {
	ID                     FlexID         `json:"id"`
	IsCrit                 bool           `json:"isCrit,omitempty"`
	Hits                   *int           `json:"hits,omitempty"`
	TimesUsed              *int           `json:"timesUsed,omitempty"`
	TimesUsedWithMetronome *int           `json:"timesUsedWithMetronome,omitempty"`
	UseZ                   bool           `json:"useZ,omitempty"`
	UseMax                 bool           `json:"useMax,omitempty"`
	IsStellarFirstUse      bool           `json:"isStellarFirstUse,omitempty"`
	Overrides              *MoveOverrides `json:"overrides,omitempty"`
}

type SideInput struct {
	IsSR           bool   `json:"isSR,omitempty"`
	Spikes         int    `json:"spikes,omitempty"`
	Steelsurge     bool   `json:"steelsurge,omitempty"`
	IsReflect      bool   `json:"isReflect,omitempty"`
	IsLightScreen  bool   `json:"isLightScreen,omitempty"`
	IsAuroraVeil   bool   `json:"isAuroraVeil,omitempty"`
	IsProtected    bool   `json:"isProtected,omitempty"`
	IsSeeded       bool   `json:"isSeeded,omitempty"`
	IsSaltCured    bool   `json:"isSaltCured,omitempty"`
	IsForesight    bool   `json:"isForesight,omitempty"`
	IsCharge       bool   `json:"isCharge,omitempty"`
	IsFireBoost    bool   `json:"isFireBoost,omitempty"`
	IsTailwind     bool   `json:"isTailwind,omitempty"`
	IsHelpingHand  bool   `json:"isHelpingHand,omitempty"`
	IsFlowerGift   bool   `json:"isFlowerGift,omitempty"`
	IsPowerTrick   bool   `json:"isPowerTrick,omitempty"`
	IsSteelySpirit bool   `json:"isSteelySpirit,omitempty"`
	IsFriendGuard  bool   `json:"isFriendGuard,omitempty"`
	IsBattery      bool   `json:"isBattery,omitempty"`
	IsPowerSpot    bool   `json:"isPowerSpot,omitempty"`
	IsSwitching    string `json:"isSwitching,omitempty"`
}

type FieldCalcInput struct {
	GameType        string     `json:"gameType,omitempty"`
	Weather         string     `json:"weather,omitempty"`
	Terrain         string     `json:"terrain,omitempty"`
	IsGravity       bool       `json:"isGravity,omitempty"`
	IsMagicRoom     bool       `json:"isMagicRoom,omitempty"`
	IsWonderRoom    bool       `json:"isWonderRoom,omitempty"`
	IsBeadsOfRuin   bool       `json:"isBeadsOfRuin,omitempty"`
	IsTabletsOfRuin bool       `json:"isTabletsOfRuin,omitempty"`
	IsSwordOfRuin   bool       `json:"isSwordOfRuin,omitempty"`
	IsVesselOfRuin  bool       `json:"isVesselOfRuin,omitempty"`
	AttackerSide    *SideInput `json:"attackerSide,omitempty"`
	DefenderSide    *SideInput `json:"defenderSide,omitempty"`
}

type DamageCalcInput struct {
	Generation *int              `json:"generation"`
	Attacker   *PokemonCalcInput `json:"attacker"`
	Defender   *PokemonCalcInput `json:"defender"`
	Move       *MoveCalcInput    `json:"move"`
	Field      *FieldCalcInput   `json:"field,omitempty"`
}

type DamageFactor struct {
	Name     string `json:"name"`
	Effect   string `json:"effect"`
	Value    string `json:"value,omitempty"`
	Category string `json:"category"`
}

type DamageBreakdown struct {
	TypeEffectiveness float64        `json:"typeEffectiveness"`
	Stab              bool           `json:"stab"`
	Factors           []DamageFactor `json:"factors"`
}

type DamageCalcResult struct {
	Min           int             `json:"min"`
	Max           int             `json:"max"`
	Average       float64         `json:"average"`
	MinPercent    float64         `json:"minPercent"`
	MaxPercent    float64         `json:"maxPercent"`
	DefenderHP    int             `json:"defenderHp"`
	Description   string          `json:"description"`
	DescriptionZh string          `json:"descriptionZh"`
	DamageRolls   []int           `json:"damageRolls"`
	Breakdown     DamageBreakdown `json:"breakdown"`
}

// ── Quick Meta Damage Calc DTOs (`POST /battle/damage/quick`) ──

type QuickDamageSelfOverrides struct {
	NatureID  *int              `json:"natureId,omitempty"`
	AbilityID *FlexID           `json:"abilityId,omitempty"`
	ItemID    *FlexID           `json:"itemId,omitempty"`
	SPs       *BattleStatsTable `json:"sps,omitempty"`
	MoveIDs   *[]FlexID         `json:"moveIds,omitempty"`
}

type QuickDamageRequest struct {
	Mode      string                    `json:"mode"` // "atk" | "def"
	SeasonID  int                       `json:"seasonId"`
	Format    string                    `json:"format"` // "double" | "single"
	PokemonID FlexID                    `json:"pokemonId"`
	FormID    FlexID                    `json:"formId,omitempty"`
	Limit     int                       `json:"limit,omitempty"`
	Self      *QuickDamageSelfOverrides `json:"self,omitempty"`
}

type QuickDamageKO struct {
	N          int      `json:"n"`
	Guaranteed bool     `json:"guaranteed"`
	Percent    *float64 `json:"percent"`
}

type QuickDamageMoveResult struct {
	MoveID     int            `json:"moveId"`
	MoveName   string         `json:"moveName"`
	MoveType   string         `json:"moveType,omitempty"`
	MinPercent float64        `json:"minPercent"`
	MaxPercent float64        `json:"maxPercent"`
	KoText     string         `json:"koText"`
	KoResult   *QuickDamageKO `json:"koResult"`
}

type QuickDamageOpponentSet struct {
	ItemName    string `json:"itemName,omitempty"`
	AbilityName string `json:"abilityName,omitempty"`
	Nature      string `json:"nature,omitempty"`
}

type QuickDamageRow struct {
	PokemonID   int                     `json:"pokemonId"`
	FormID      int                     `json:"formId,omitempty"`
	NameZh      string                  `json:"nameZh"`
	Rank        int                     `json:"rank,omitempty"`
	ImageURL    string                  `json:"imageUrl,omitempty"`
	OpponentSet *QuickDamageOpponentSet `json:"opponentSet,omitempty"`
	Best        *QuickDamageMoveResult  `json:"best"`
	Moves       []QuickDamageMoveResult `json:"moves"`
	Error       string                  `json:"error,omitempty"`
}

type QuickDamageSummaryCounts struct {
	OHKO     int `json:"ohko"`
	Probable int `json:"probable"`
	Two      int `json:"two"`
	Fatal    int `json:"fatal"`
	Risk     int `json:"risk"`
	Safe     int `json:"safe"`
}

type QuickDamageResult struct {
	Mode    string                   `json:"mode"`
	Format  string                   `json:"format"`
	Rows    []QuickDamageRow         `json:"rows"`
	Summary string                   `json:"summary"`
	Counts  QuickDamageSummaryCounts `json:"counts"`
}

// ── Internal Cache & Entity Resolution Types ──

type battleEntityNames struct {
	NameEn string
	NameZh string
}

type battleEntityBundle struct {
	forms       map[int]battleEntityNames
	defaultPoke map[int]battleEntityNames
	abilities   map[int]battleEntityNames
	items       map[int]battleEntityNames
	moves       map[int]battleEntityNames
}

type metaMoveMeta struct {
	ID       int
	NameZh   string
	Type     string
	Category string
}

type metaOpponentPreset struct {
	PokemonID   int
	FormID      int
	NameZh      string
	Rank        int
	ImageURL    string
	HasUsage    bool
	NatureID    int
	NatureZh    string
	AbilityID   int
	AbilityName string
	ItemID      int
	ItemName    string
	SPs         BattleStatsTable
	Moves       []metaMoveMeta
}

// WarmupBattleEngine pre-compiles and initializes one warm goja runtime in the bounded VM pool.
func (s *Service) WarmupBattleEngine(ctx context.Context) error {
	return battle.Warmup(ctx)
}

// ── Parameter Assembly Helpers (battle.go owns all JS engine payload construction) ──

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
		if mapped, ok := statusMap[poke.Status]; ok && mapped != "" {
			opts["status"] = mapped
		}
		if poke.Status == "tox" || poke.Status == "剧毒" {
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
			if en, ok := typeZhToEn[move.Overrides.Type]; ok {
				mo["type"] = en
			} else {
				mo["type"] = move.Overrides.Type
			}
		}
		if move.Overrides.Category != "" {
			if en, ok := moveCategoryZhToEn[move.Overrides.Category]; ok {
				mo["category"] = en
			} else {
				mo["category"] = move.Overrides.Category
			}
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
	if field != nil {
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

func (s *Service) resolveBattleEntities(ctx context.Context, formIDs, pokemonIDs, abilityIDs, itemIDs, moveIDs []int) (*battleEntityBundle, error) {
	bundle := &battleEntityBundle{
		forms:       make(map[int]battleEntityNames, len(formIDs)),
		defaultPoke: make(map[int]battleEntityNames, len(pokemonIDs)),
		abilities:   make(map[int]battleEntityNames, len(abilityIDs)),
		items:       make(map[int]battleEntityNames, len(itemIDs)),
		moves:       make(map[int]battleEntityNames, len(moveIDs)),
	}

	var missForms, missDefaultPoke, missAbilities, missItems, missMoves []int

	for _, id := range formIDs {
		if id <= 0 {
			continue
		}
		if _, done := bundle.forms[id]; done {
			continue
		}
		if cached, ok := s.nameCache.Get("form:" + strconv.Itoa(id)); ok {
			bundle.forms[id] = cached
			continue
		}
		bundle.forms[id] = battleEntityNames{}
		missForms = append(missForms, id)
	}
	for _, id := range pokemonIDs {
		if id <= 0 {
			continue
		}
		if _, done := bundle.defaultPoke[id]; done {
			continue
		}
		if cached, ok := s.nameCache.Get("pokedef:" + strconv.Itoa(id)); ok {
			bundle.defaultPoke[id] = cached
			continue
		}
		bundle.defaultPoke[id] = battleEntityNames{}
		missDefaultPoke = append(missDefaultPoke, id)
	}
	for _, id := range abilityIDs {
		if id <= 0 {
			continue
		}
		if _, done := bundle.abilities[id]; done {
			continue
		}
		if cached, ok := s.nameCache.Get("ability:" + strconv.Itoa(id)); ok {
			bundle.abilities[id] = cached
			continue
		}
		bundle.abilities[id] = battleEntityNames{}
		missAbilities = append(missAbilities, id)
	}
	for _, id := range itemIDs {
		if id <= 0 {
			continue
		}
		if _, done := bundle.items[id]; done {
			continue
		}
		if cached, ok := s.nameCache.Get("item:" + strconv.Itoa(id)); ok {
			bundle.items[id] = cached
			continue
		}
		bundle.items[id] = battleEntityNames{}
		missItems = append(missItems, id)
	}
	for _, id := range moveIDs {
		if id <= 0 {
			continue
		}
		if _, done := bundle.moves[id]; done {
			continue
		}
		if cached, ok := s.nameCache.Get("move:" + strconv.Itoa(id)); ok {
			bundle.moves[id] = cached
			continue
		}
		bundle.moves[id] = battleEntityNames{}
		missMoves = append(missMoves, id)
	}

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
		nameEn := derefStr(f.NameEn)
		nameZh := derefStr(f.DisplayNameZh)
		if nameZh == "" {
			nameZh = f.NameZh
		}
		if p, ok := pokeMap[f.PokemonID]; ok {
			if nameEn == "" {
				nameEn = p.NameEn
			}
			if f.IsDefault != 0 && p.NameZh != "" {
				nameZh = p.NameZh
			}
		}
		pair := battleEntityNames{NameEn: nameEn, NameZh: nameZh}
		bundle.forms[f.ID] = pair
		if nameEn != "" {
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
		var nameEn, nameZh string
		if f, ok := defFormByPoke[pid]; ok {
			nameEn = derefStr(f.NameEn)
			nameZh = derefStr(f.DisplayNameZh)
			if nameZh == "" {
				nameZh = f.NameZh
			}
		}
		if p, ok := pokeMap[pid]; ok {
			if nameEn == "" {
				nameEn = p.NameEn
			}
			if p.NameZh != "" {
				nameZh = p.NameZh
			}
		}
		pair := battleEntityNames{NameEn: nameEn, NameZh: nameZh}
		bundle.defaultPoke[pid] = pair
		if nameEn != "" {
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
		cacheKey := kind + ":" + strconv.Itoa(id) + "|" + genStr
		if cached, ok := s.modifierCache.Get(cacheKey); ok {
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

// ── Public Service Entrypoints ──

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

	// Only fetch battle effect modifiers when the engine actually reported an ability/item in rawDesc.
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

// ── Quick Meta Damage Calc (进攻速算 / 防守速算) ──

func intPtrVal(v int) *int { return &v }

func fullIVsTable() *BattleStatsTable {
	return &BattleStatsTable{
		HP: intPtrVal(31), Atk: intPtrVal(31), Def: intPtrVal(31),
		SpA: intPtrVal(31), SpD: intPtrVal(31), Spe: intPtrVal(31),
	}
}

func spreadToStatsTable(sp *store.ChampionsUsageEvSpreadModel) BattleStatsTable {
	if sp == nil {
		return BattleStatsTable{
			HP: intPtrVal(0), Atk: intPtrVal(0), Def: intPtrVal(0),
			SpA: intPtrVal(0), SpD: intPtrVal(0), Spe: intPtrVal(0),
		}
	}
	return BattleStatsTable{
		HP: intPtrVal(sp.HP), Atk: intPtrVal(sp.Atk), Def: intPtrVal(sp.Def),
		SpA: intPtrVal(sp.SpA), SpD: intPtrVal(sp.SpD), Spe: intPtrVal(sp.Spe),
	}
}

func normalizeSPsTable(in *BattleStatsTable) BattleStatsTable {
	valOrZero := func(p *int) *int {
		if p == nil {
			return intPtrVal(0)
		}
		v := *p
		return &v
	}
	if in == nil {
		return spreadToStatsTable(nil)
	}
	return BattleStatsTable{
		HP:  valOrZero(in.HP),
		Atk: valOrZero(in.Atk),
		Def: valOrZero(in.Def),
		SpA: valOrZero(in.SpA),
		SpD: valOrZero(in.SpD),
		Spe: valOrZero(in.Spe),
	}
}

func pickDamagingMetaMoves(moves []metaMoveMeta, limit int) []metaMoveMeta {
	damaging := make([]metaMoveMeta, 0, limit)
	for _, m := range moves {
		if m.Category != "变化" {
			damaging = append(damaging, m)
			if len(damaging) >= limit {
				return damaging
			}
		}
	}
	if len(damaging) > 0 {
		return damaging
	}
	if len(moves) > limit {
		return moves[:limit]
	}
	return moves
}

// loadMetaOpponents fetches and caches the top-ranked Champions opponents with their
// TOP 1 mainstream ability/item/nature/spread and TOP 4 damaging moves using batch IN queries.
func (s *Service) loadMetaOpponents(ctx context.Context, seasonID int, format string, fetchLimit int) ([]metaOpponentPreset, error) {
	cacheKey := fmt.Sprintf("meta:%d:%s:%d", seasonID, format, fetchLimit)
	if cached, ok := s.metaOpponentsCache.Get(cacheKey); ok {
		return cached, nil
	}

	topRows, err := s.store.ListChampionsUsagePokemonTop(ctx, seasonID, format, fetchLimit)
	if err != nil {
		return nil, fmt.Errorf("%w: list top usage pokemon: %v", ErrBattleInternal, err)
	}
	if len(topRows) == 0 {
		empty := make([]metaOpponentPreset, 0)
		s.metaOpponentsCache.Set(cacheKey, empty)
		return empty, nil
	}

	usageIDs := make([]int, 0, len(topRows))
	formIDs := make([]int, 0, len(topRows))
	pokeIDs := make([]int, 0, len(topRows))
	for _, r := range topRows {
		usageIDs = append(usageIDs, r.ID)
		if r.FormID > 0 {
			formIDs = append(formIDs, r.FormID)
		}
		if r.PokemonID > 0 {
			pokeIDs = append(pokeIDs, r.PokemonID)
		}
	}

	abRows, err := s.store.ListChampionsUsageAbilitiesByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch usage abilities: %v", ErrBattleInternal, err)
	}
	itRows, err := s.store.ListChampionsUsageItemsByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch usage items: %v", ErrBattleInternal, err)
	}
	natRows, err := s.store.ListChampionsUsageNaturesByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch usage natures: %v", ErrBattleInternal, err)
	}
	mvRows, err := s.store.ListChampionsUsageMovesByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch usage moves: %v", ErrBattleInternal, err)
	}
	spRows, err := s.store.ListChampionsUsageEvSpreadsByUsageIDs(ctx, usageIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch usage spreads: %v", ErrBattleInternal, err)
	}

	topAb := make(map[int]int, len(usageIDs))
	abIDs := make([]int, 0, len(usageIDs))
	for _, r := range abRows {
		if _, exists := topAb[r.UsagePokemonID]; !exists && r.AbilityID > 0 {
			topAb[r.UsagePokemonID] = r.AbilityID
			abIDs = append(abIDs, r.AbilityID)
		}
	}
	topIt := make(map[int]int, len(usageIDs))
	itIDs := make([]int, 0, len(usageIDs))
	for _, r := range itRows {
		if _, exists := topIt[r.UsagePokemonID]; !exists && r.ItemID > 0 {
			topIt[r.UsagePokemonID] = r.ItemID
			itIDs = append(itIDs, r.ItemID)
		}
	}
	topNat := make(map[int]int, len(usageIDs))
	for _, r := range natRows {
		if _, exists := topNat[r.UsagePokemonID]; !exists && r.NatureID > 0 {
			topNat[r.UsagePokemonID] = r.NatureID
		}
	}
	topSpread := make(map[int]*store.ChampionsUsageEvSpreadModel, len(usageIDs))
	for i := range spRows {
		r := spRows[i]
		if _, exists := topSpread[r.UsagePokemonID]; !exists {
			cp := r
			topSpread[r.UsagePokemonID] = &cp
		}
	}
	mvByUsage := make(map[int][]int, len(usageIDs))
	mvIDs := make([]int, 0, len(mvRows))
	for _, r := range mvRows {
		if r.MoveID > 0 {
			mvByUsage[r.UsagePokemonID] = append(mvByUsage[r.UsagePokemonID], r.MoveID)
			mvIDs = append(mvIDs, r.MoveID)
		}
	}

	pokeMap, err := s.pokemonMapByID(ctx, pokeIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch pokemon map: %v", ErrBattleInternal, err)
	}
	formMap, err := s.formMapByID(ctx, formIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch form map: %v", ErrBattleInternal, err)
	}
	imgMap, err := s.officialImagesMap(ctx, formIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch official images: %v", ErrBattleInternal, err)
	}
	abModels, err := s.store.FindAbilitiesByIDs(ctx, abIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch abilities: %v", ErrBattleInternal, err)
	}
	abNameMap := make(map[int]string, len(abModels))
	for _, a := range abModels {
		abNameMap[a.ID] = a.NameZh
	}
	itMap, err := s.itemMapByID(ctx, itIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch items: %v", ErrBattleInternal, err)
	}
	mvModels, err := s.store.FindMovesByIDs(ctx, mvIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch moves: %v", ErrBattleInternal, err)
	}
	mvMetaMap := make(map[int]metaMoveMeta, len(mvModels))
	for _, m := range mvModels {
		mvMetaMap[m.ID] = metaMoveMeta{
			ID:       m.ID,
			NameZh:   m.NameZh,
			Type:     derefStr(m.TypeName),
			Category: derefStr(m.Category),
		}
	}

	presets := make([]metaOpponentPreset, 0, len(topRows))
	for _, row := range topRows {
		nameZh := fmt.Sprintf("宝可梦#%d", row.PokemonID)
		if f, ok := formMap[row.FormID]; ok && !f.IsDefault {
			if f.DisplayNameZh != "" {
				nameZh = f.DisplayNameZh
			} else if f.NameZh != "" {
				nameZh = f.NameZh
			}
		} else if p, ok := pokeMap[row.PokemonID]; ok && p.NameZh != "" {
			nameZh = p.NameZh
		}

		var imageURL string
		if img := imgMap[row.FormID]; img != nil {
			imageURL = img.URL
		}

		natID := topNat[row.ID]
		if natID == 0 {
			natID = 13 // Serious
		}
		aid := topAb[row.ID]
		iid := topIt[row.ID]

		usageMoves := mvByUsage[row.ID]
		metas := make([]metaMoveMeta, 0, len(usageMoves))
		for _, mid := range usageMoves {
			if mm, ok := mvMetaMap[mid]; ok {
				metas = append(metas, mm)
			}
		}
		damagingMoves := pickDamagingMetaMoves(metas, MaxQuickSelfMoves)

		hasUsage := aid > 0 || iid > 0 || topNat[row.ID] > 0 || topSpread[row.ID] != nil || len(metas) > 0
		presets = append(presets, metaOpponentPreset{
			PokemonID:   row.PokemonID,
			FormID:      row.FormID,
			NameZh:      nameZh,
			Rank:        row.Rank,
			ImageURL:    imageURL,
			HasUsage:    hasUsage,
			NatureID:    natID,
			NatureZh:    natureIDToZh(natID),
			AbilityID:   aid,
			AbilityName: abNameMap[aid],
			ItemID:      iid,
			ItemName:    itMap[iid].NameZh,
			SPs:         spreadToStatsTable(topSpread[row.ID]),
			Moves:       damagingMoves,
		})
	}

	s.metaOpponentsCache.Set(cacheKey, presets)
	return presets, nil
}

type resolvedSelfQuickBuild struct {
	PokemonID int
	FormID    int
	NatureID  int
	AbilityID int
	ItemID    int
	SPs       BattleStatsTable
	Moves     []metaMoveMeta
}

// buildSelfQuickBuild resolves the current Pokemon's build from Champions usage (with default-form
// fallback + form-ability compatibility guard for Mega/alternate forms), then overlays any
// explicit ID/numeric overrides provided by the detail workbench.
func (s *Service) buildSelfQuickBuild(ctx context.Context, req QuickDamageRequest, pokemonID, formID int) (*resolvedSelfQuickBuild, error) {
	// Resolve effective formId & required item if formId is omitted or alternate.
	var targetForm *store.PokemonFormModel
	if formID > 0 {
		forms, err := s.store.FindFormsByIDs(ctx, []int{formID})
		if err != nil {
			return nil, fmt.Errorf("%w: find self form: %v", ErrBattleInternal, err)
		}
		if len(forms) > 0 {
			f := forms[0]
			targetForm = &f
		}
	} else {
		defForms, err := s.store.FindDefaultFormsByPokemonIDs(ctx, []int{pokemonID})
		if err != nil {
			return nil, fmt.Errorf("%w: find self default form: %v", ErrBattleInternal, err)
		}
		if len(defForms) > 0 {
			f := defForms[0]
			targetForm = &f
			formID = f.ID
		}
	}

	// Determine whether we need usage data at all (skip DB usage read if caller overrode every needed field).
	needUsageNature := req.Self == nil || req.Self.NatureID == nil
	needUsageAbility := req.Self == nil || req.Self.AbilityID == nil
	needUsageItem := req.Self == nil || req.Self.ItemID == nil
	needUsageSPs := req.Self == nil || req.Self.SPs == nil
	needUsageMoves := req.Mode == "atk" && (req.Self == nil || req.Self.MoveIDs == nil || len(*req.Self.MoveIDs) == 0)
	needUsage := needUsageNature || needUsageAbility || needUsageItem || needUsageSPs || needUsageMoves

	build := &resolvedSelfQuickBuild{
		PokemonID: pokemonID,
		FormID:    formID,
		NatureID:  13,
		SPs:       spreadToStatsTable(nil),
	}

	if needUsage {
		var fidPtr *int
		if formID > 0 {
			fidPtr = &formID
		}
		usageRow, err := s.store.FindChampionsUsagePokemon(ctx, req.SeasonID, req.Format, pokemonID, fidPtr)
		if err != nil {
			return nil, fmt.Errorf("%w: find self usage: %v", ErrBattleInternal, err)
		}
		usedFallback := false
		if usageRow == nil && formID > 0 {
			// Fallback to species' default form usage when an alternate/Mega form has no standalone entry.
			defForms, dErr := s.store.FindDefaultFormsByPokemonIDs(ctx, []int{pokemonID})
			if dErr != nil {
				return nil, fmt.Errorf("%w: find self default form for usage fallback: %v", ErrBattleInternal, dErr)
			}
			if len(defForms) > 0 && defForms[0].ID != formID {
				dfID := defForms[0].ID
				usageRow, err = s.store.FindChampionsUsagePokemon(ctx, req.SeasonID, req.Format, pokemonID, &dfID)
				if err != nil {
					return nil, fmt.Errorf("%w: find self fallback usage: %v", ErrBattleInternal, err)
				}
				if usageRow != nil {
					usedFallback = true
				}
			}
		}

		if usageRow != nil {
			uid := []int{usageRow.ID}
			if needUsageNature {
				if nRows, nErr := s.store.ListChampionsUsageNaturesByUsageIDs(ctx, uid); nErr != nil {
					return nil, fmt.Errorf("%w: load self usage nature: %v", ErrBattleInternal, nErr)
				} else if len(nRows) > 0 && nRows[0].NatureID > 0 {
					build.NatureID = nRows[0].NatureID
				}
			}
			if needUsageSPs {
				if spRows, spErr := s.store.ListChampionsUsageEvSpreadsByUsageIDs(ctx, uid); spErr != nil {
					return nil, fmt.Errorf("%w: load self usage spread: %v", ErrBattleInternal, spErr)
				} else if len(spRows) > 0 {
					build.SPs = spreadToStatsTable(&spRows[0])
				}
			}
			if needUsageItem {
				if targetForm != nil && targetForm.RequiredItemID != nil && *targetForm.RequiredItemID > 0 {
					build.ItemID = *targetForm.RequiredItemID
				} else if itRows, itErr := s.store.ListChampionsUsageItemsByUsageIDs(ctx, uid); itErr != nil {
					return nil, fmt.Errorf("%w: load self usage item: %v", ErrBattleInternal, itErr)
				} else if len(itRows) > 0 && itRows[0].ItemID > 0 {
					build.ItemID = itRows[0].ItemID
				}
			}
			if needUsageAbility {
				abRows, abErr := s.store.ListChampionsUsageAbilitiesByUsageIDs(ctx, uid)
				if abErr != nil {
					return nil, fmt.Errorf("%w: load self usage ability: %v", ErrBattleInternal, abErr)
				}
				if usedFallback && formID > 0 {
					// Ensure fallback usage ability is legal on the target form (e.g. Mega forms).
					formAbs, faErr := s.store.ListFormAbilitiesByFormIDs(ctx, []int{formID}, true)
					if faErr != nil {
						return nil, fmt.Errorf("%w: load self form abilities: %v", ErrBattleInternal, faErr)
					}
					validSet := make(map[int]bool, len(formAbs))
					var firstFormAbID int
					for _, fa := range formAbs {
						if fa.AbilityID != nil && *fa.AbilityID > 0 {
							validSet[*fa.AbilityID] = true
							if firstFormAbID == 0 {
								firstFormAbID = *fa.AbilityID
							}
						}
					}
					for _, ua := range abRows {
						if validSet[ua.AbilityID] {
							build.AbilityID = ua.AbilityID
							break
						}
					}
					if build.AbilityID == 0 {
						build.AbilityID = firstFormAbID
					}
				} else if len(abRows) > 0 && abRows[0].AbilityID > 0 {
					build.AbilityID = abRows[0].AbilityID
				}
			}
			if needUsageMoves {
				mvRows, mvErr := s.store.ListChampionsUsageMovesByUsageIDs(ctx, uid)
				if mvErr != nil {
					return nil, fmt.Errorf("%w: load self usage moves: %v", ErrBattleInternal, mvErr)
				}
				mvIDs := make([]int, 0, len(mvRows))
				for _, r := range mvRows {
					if r.MoveID > 0 {
						mvIDs = append(mvIDs, r.MoveID)
					}
				}
				if len(mvIDs) > 0 {
					mvModels, mErr := s.store.FindMovesByIDs(ctx, mvIDs)
					if mErr != nil {
						return nil, fmt.Errorf("%w: load self move metas: %v", ErrBattleInternal, mErr)
					}
					mvMap := make(map[int]metaMoveMeta, len(mvModels))
					for _, m := range mvModels {
						mvMap[m.ID] = metaMoveMeta{
							ID:       m.ID,
							NameZh:   m.NameZh,
							Type:     derefStr(m.TypeName),
							Category: derefStr(m.Category),
						}
					}
					ordered := make([]metaMoveMeta, 0, len(mvIDs))
					for _, mid := range mvIDs {
						if mm, ok := mvMap[mid]; ok {
							ordered = append(ordered, mm)
						}
					}
					build.Moves = pickDamagingMetaMoves(ordered, MaxQuickSelfMoves)
				}
			}
		} else {
			// No usage record for this species/season: fall back to form's first ability & required item.
			if needUsageItem && targetForm != nil && targetForm.RequiredItemID != nil && *targetForm.RequiredItemID > 0 {
				build.ItemID = *targetForm.RequiredItemID
			}
			if needUsageAbility && formID > 0 {
				if formAbs, faErr := s.store.ListFormAbilitiesByFormIDs(ctx, []int{formID}, true); faErr == nil {
					for _, fa := range formAbs {
						if fa.AbilityID != nil && *fa.AbilityID > 0 {
							build.AbilityID = *fa.AbilityID
							break
						}
					}
				}
			}
		}
	}

	// Overlay explicit workbench overrides (pure IDs & numeric values).
	if req.Self != nil {
		if req.Self.NatureID != nil && *req.Self.NatureID > 0 {
			build.NatureID = *req.Self.NatureID
		}
		if req.Self.AbilityID != nil {
			if aid, ok := req.Self.AbilityID.Int(); ok {
				build.AbilityID = aid
			} else {
				build.AbilityID = 0
			}
		}
		if req.Self.ItemID != nil {
			if iid, ok := req.Self.ItemID.Int(); ok {
				build.ItemID = iid
			} else {
				build.ItemID = 0
			}
		}
		if req.Self.SPs != nil {
			build.SPs = normalizeSPsTable(req.Self.SPs)
		}
		if req.Mode == "atk" && req.Self.MoveIDs != nil && len(*req.Self.MoveIDs) > 0 {
			overrideIDs := make([]int, 0, len(*req.Self.MoveIDs))
			for _, rawID := range *req.Self.MoveIDs {
				if mid, ok := rawID.Int(); ok {
					overrideIDs = append(overrideIDs, mid)
				}
			}
			if len(overrideIDs) > 0 {
				mvModels, mErr := s.store.FindMovesByIDs(ctx, overrideIDs)
				if mErr != nil {
					return nil, fmt.Errorf("%w: load self override moves: %v", ErrBattleInternal, mErr)
				}
				mvMap := make(map[int]metaMoveMeta, len(mvModels))
				for _, m := range mvModels {
					mvMap[m.ID] = metaMoveMeta{
						ID:       m.ID,
						NameZh:   m.NameZh,
						Type:     derefStr(m.TypeName),
						Category: derefStr(m.Category),
					}
				}
				ordered := make([]metaMoveMeta, 0, len(overrideIDs))
				for _, mid := range overrideIDs {
					if mm, ok := mvMap[mid]; ok {
						ordered = append(ordered, mm)
					} else {
						return nil, fmt.Errorf("未找到招式（id=%d）", mid)
					}
				}
				build.Moves = ordered
			}
		}
	}

	return build, nil
}

// CalculateQuickDamage executes the scoped Champions meta quick-calc (进攻速算 / 防守速算)
// in a single backend round-trip: batch-fetches self & top-N opponent builds, evaluates all
// opponent-move pairs on one bounded VM slot via battle.EvalBatch, and returns ranked KO rows.
func (s *Service) CalculateQuickDamage(ctx context.Context, req QuickDamageRequest) (*QuickDamageResult, error) {
	pokemonID, _ := req.PokemonID.Int()
	formID, _ := req.FormID.Int()

	limit := req.Limit
	if limit <= 0 {
		limit = DefaultQuickCalcLimit
	}
	if limit > MaxQuickCalcLimit {
		limit = MaxQuickCalcLimit
	}

	allOpponents, err := s.loadMetaOpponents(ctx, req.SeasonID, req.Format, limit+2)
	if err != nil {
		return nil, err
	}

	// Exclude the current Pokemon (matching exact form when formId is known, else species).
	opponents := make([]metaOpponentPreset, 0, limit)
	for _, opp := range allOpponents {
		if opp.PokemonID == pokemonID && (formID == 0 || opp.FormID == formID) {
			continue
		}
		opponents = append(opponents, opp)
		if len(opponents) >= limit {
			break
		}
	}
	if len(opponents) == 0 {
		return nil, fmt.Errorf("当前赛季没有可对战的主流对手")
	}

	selfBuild, err := s.buildSelfQuickBuild(ctx, req, pokemonID, formID)
	if err != nil {
		return nil, err
	}
	if req.Mode == "atk" && len(selfBuild.Moves) == 0 {
		return nil, fmt.Errorf("当前未配置招式，请在右侧招式表点击 + 添加招式或点击「恢复主流」")
	}

	// Collect all distinct entity IDs across self + all opponents for one batch lookup.
	formIDs := make([]int, 0, len(opponents)+1)
	pokeIDs := make([]int, 0, len(opponents)+1)
	abIDs := make([]int, 0, len(opponents)+1)
	itIDs := make([]int, 0, len(opponents)+1)
	mvIDs := make([]int, 0, len(opponents)*4+4)

	if selfBuild.FormID > 0 {
		formIDs = append(formIDs, selfBuild.FormID)
	}
	pokeIDs = append(pokeIDs, selfBuild.PokemonID)
	if selfBuild.AbilityID > 0 {
		abIDs = append(abIDs, selfBuild.AbilityID)
	}
	if selfBuild.ItemID > 0 {
		itIDs = append(itIDs, selfBuild.ItemID)
	}
	for _, m := range selfBuild.Moves {
		mvIDs = append(mvIDs, m.ID)
	}
	for _, opp := range opponents {
		if opp.FormID > 0 {
			formIDs = append(formIDs, opp.FormID)
		}
		pokeIDs = append(pokeIDs, opp.PokemonID)
		if opp.AbilityID > 0 {
			abIDs = append(abIDs, opp.AbilityID)
		}
		if opp.ItemID > 0 {
			itIDs = append(itIDs, opp.ItemID)
		}
		for _, m := range opp.Moves {
			mvIDs = append(mvIDs, m.ID)
		}
	}

	bundle, err := s.resolveBattleEntities(ctx, formIDs, pokeIDs, abIDs, itIDs, mvIDs)
	if err != nil {
		return nil, err
	}

	gen0 := 0
	gameType := "doubles"
	if req.Format == "single" {
		gameType = "singles"
	}
	ivs := fullIVsTable()

	makeSideInput := func(pid, fid, natID, abID, itID int, sps BattleStatsTable) *PokemonCalcInput {
		side := &PokemonCalcInput{
			PokemonID: FlexID(strconv.Itoa(pid)),
			Level:     50,
			NatureID:  natID,
			EVs:       &sps,
			IVs:       ivs,
		}
		if fid > 0 {
			side.FormID = FlexID(strconv.Itoa(fid))
		}
		if abID > 0 {
			side.AbilityID = FlexID(strconv.Itoa(abID))
		}
		if itID > 0 {
			side.ItemID = FlexID(strconv.Itoa(itID))
		}
		return side
	}

	selfSide := makeSideInput(selfBuild.PokemonID, selfBuild.FormID, selfBuild.NatureID, selfBuild.AbilityID, selfBuild.ItemID, selfBuild.SPs)

	type quickJob struct {
		rowIdx   int
		moveMeta metaMoveMeta
		prepErr  string
		evalIdx  int // index inside evalReqs, or -1 if prepErr != ""
	}

	rows := make([]QuickDamageRow, len(opponents))
	jobs := make([]quickJob, 0, len(opponents)*MaxQuickSelfMoves)
	evalReqs := make([]battle.EngineRequest, 0, len(opponents)*MaxQuickSelfMoves)

	for i, opp := range opponents {
		rows[i] = QuickDamageRow{
			PokemonID: opp.PokemonID,
			FormID:    opp.FormID,
			NameZh:    opp.NameZh,
			Rank:      opp.Rank,
			ImageURL:  opp.ImageURL,
			Moves:     make([]QuickDamageMoveResult, 0, MaxQuickSelfMoves),
		}
		if !opp.HasUsage {
			rows[i].Error = "无使用率配置"
			continue
		}
		rows[i].OpponentSet = &QuickDamageOpponentSet{
			ItemName:    opp.ItemName,
			AbilityName: opp.AbilityName,
			Nature:      opp.NatureZh,
		}

		oppSide := makeSideInput(opp.PokemonID, opp.FormID, opp.NatureID, opp.AbilityID, opp.ItemID, opp.SPs)
		moveList := selfBuild.Moves
		if req.Mode == "def" {
			moveList = opp.Moves
		}

		for _, mv := range moveList {
			var atkSide, defSide *PokemonCalcInput
			if req.Mode == "atk" {
				atkSide, defSide = selfSide, oppSide
			} else {
				atkSide, defSide = oppSide, selfSide
			}
			calcInput := DamageCalcInput{
				Generation: &gen0,
				Attacker:   atkSide,
				Defender:   defSide,
				Move:       &MoveCalcInput{ID: FlexID(strconv.Itoa(mv.ID))},
				Field:      &FieldCalcInput{GameType: gameType},
			}
			engReq, _, prepErr := buildEngineRequest(calcInput, bundle)
			if prepErr != nil {
				jobs = append(jobs, quickJob{rowIdx: i, moveMeta: mv, prepErr: prepErr.Error(), evalIdx: -1})
				continue
			}
			evalIdx := len(evalReqs)
			evalReqs = append(evalReqs, engReq)
			jobs = append(jobs, quickJob{rowIdx: i, moveMeta: mv, evalIdx: evalIdx})
		}
	}

	var evalItems []battle.EngineBatchItem
	if len(evalReqs) > 0 {
		evalItems, err = battle.EvalBatch(ctx, evalReqs)
		if err != nil {
			return nil, err
		}
	}

	for _, job := range jobs {
		row := &rows[job.rowIdx]
		if job.prepErr != "" {
			row.Moves = append(row.Moves, QuickDamageMoveResult{
				MoveID:   job.moveMeta.ID,
				MoveName: job.moveMeta.NameZh,
				MoveType: job.moveMeta.Type,
				KoText:   job.prepErr,
			})
			continue
		}
		item := evalItems[job.evalIdx]
		if item.Err != nil || item.Response == nil {
			errMsg := "计算失败"
			if item.Err != nil {
				errMsg = item.Err.Error()
			}
			row.Moves = append(row.Moves, QuickDamageMoveResult{
				MoveID:   job.moveMeta.ID,
				MoveName: job.moveMeta.NameZh,
				MoveType: job.moveMeta.Type,
				KoText:   errMsg,
			})
			continue
		}
		resp := item.Response
		ko := determineQuickKO(resp.DamageRolls, resp.DefenderHP)
		row.Moves = append(row.Moves, QuickDamageMoveResult{
			MoveID:     job.moveMeta.ID,
			MoveName:   job.moveMeta.NameZh,
			MoveType:   job.moveMeta.Type,
			MinPercent: resp.MinPercent,
			MaxPercent: resp.MaxPercent,
			KoText:     describeQuickKO(ko),
			KoResult:   ko,
		})
	}

	for i := range rows {
		if len(rows[i].Moves) > 0 {
			rows[i].Best = pickBestQuickMove(rows[i].Moves)
		}
	}

	summary, counts := computeQuickSummary(req.Mode, rows)
	return &QuickDamageResult{
		Mode:    req.Mode,
		Format:  req.Format,
		Rows:    rows,
		Summary: summary,
		Counts:  counts,
	}, nil
}
