package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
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
	m := make(map[string]int, 6)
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
	Types     []int             `json:"types,omitempty"`
}

type PokemonCalcInput struct {
	PokemonID     FlexID            `json:"pokemonId"`
	FormID        FlexID            `json:"formId,omitempty"`
	Level         int               `json:"level,omitempty"`
	NatureID      int               `json:"natureId,omitempty"`
	AbilityID     FlexID            `json:"abilityId,omitempty"`
	AbilityOn     *bool             `json:"abilityOn,omitempty"`
	ItemID        FlexID            `json:"itemId,omitempty"`
	Gender        int               `json:"gender,omitempty"`
	EVs           *BattleStatsTable `json:"evs,omitempty"`
	IVs           *BattleStatsTable `json:"ivs,omitempty"`
	Boosts        *BattleStatsTable `json:"boosts,omitempty"`
	CurHP         *int              `json:"curHP,omitempty"`
	Status        int               `json:"status,omitempty"`
	ToxicCounter  int               `json:"toxicCounter,omitempty"`
	TeraType      int               `json:"teraType,omitempty"`
	IsDynamaxed   bool              `json:"isDynamaxed,omitempty"`
	AlliesFainted *int              `json:"alliesFainted,omitempty"`
	BoostedStat   int               `json:"boostedStat,omitempty"`
	Overrides     *PokemonOverrides `json:"overrides,omitempty"`
}

type MoveOverrides struct {
	BasePower *int `json:"basePower,omitempty"`
	Type      int  `json:"type,omitempty"`
	Category  int  `json:"category,omitempty"`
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
	IsSR           bool `json:"isSR,omitempty"`
	Spikes         int  `json:"spikes,omitempty"`
	Steelsurge     bool `json:"steelsurge,omitempty"`
	IsReflect      bool `json:"isReflect,omitempty"`
	IsLightScreen  bool `json:"isLightScreen,omitempty"`
	IsAuroraVeil   bool `json:"isAuroraVeil,omitempty"`
	IsProtected    bool `json:"isProtected,omitempty"`
	IsSeeded       bool `json:"isSeeded,omitempty"`
	IsNightmared   bool `json:"isNightmared,omitempty"`
	IsSaltCured    bool `json:"isSaltCured,omitempty"`
	IsForesight    bool `json:"isForesight,omitempty"`
	IsCharge       bool `json:"isCharge,omitempty"`
	IsFireBoost    bool `json:"isFireBoost,omitempty"`
	IsTailwind     bool `json:"isTailwind,omitempty"`
	IsHelpingHand  bool `json:"isHelpingHand,omitempty"`
	IsFlowerGift   bool `json:"isFlowerGift,omitempty"`
	IsPowerTrick   bool `json:"isPowerTrick,omitempty"`
	IsSteelySpirit bool `json:"isSteelySpirit,omitempty"`
	IsFriendGuard  bool `json:"isFriendGuard,omitempty"`
	IsBattery      bool `json:"isBattery,omitempty"`
	IsPowerSpot    bool `json:"isPowerSpot,omitempty"`
	IsSwitching    int  `json:"isSwitching,omitempty"`
}

type FieldCalcInput struct {
	GameType        int        `json:"gameType,omitempty"`
	Weather         int        `json:"weather,omitempty"`
	Terrain         int        `json:"terrain,omitempty"`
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

type DamageRecoveryInfo struct {
	Min        int     `json:"min"`
	Max        int     `json:"max"`
	MinPercent float64 `json:"minPercent"`
	MaxPercent float64 `json:"maxPercent"`
	Text       string  `json:"text"`
	TextZh     string  `json:"textZh"`
}

type DamageRecoilInfo struct {
	Kind       string  `json:"kind"` // "recoil" | "crash" | "struggle"
	Min        int     `json:"min"`
	Max        int     `json:"max"`
	MinPercent float64 `json:"minPercent"`
	MaxPercent float64 `json:"maxPercent"`
	Text       string  `json:"text"`
	TextZh     string  `json:"textZh"`
}

type DamageCalcResult struct {
	Min             int                 `json:"min"`
	Max             int                 `json:"max"`
	Average         float64             `json:"average"`
	MinPercent      float64             `json:"minPercent"`
	MaxPercent      float64             `json:"maxPercent"`
	AttackerHP      int                 `json:"attackerHp,omitempty"`
	DefenderHP      int                 `json:"defenderHp"`
	DefenderCurHP   int                 `json:"defenderCurHp,omitempty"`
	MoveType        string              `json:"moveType,omitempty"`
	MoveCategory    string              `json:"moveCategory,omitempty"`
	MovePower       float64             `json:"movePower,omitempty"`
	MoveHits        int                 `json:"moveHits,omitempty"`
	SurvivesAtOneHP bool                `json:"survivesAtOneHp,omitempty"`
	KoText          string              `json:"koText,omitempty"`
	KoTextZh        string              `json:"koTextZh,omitempty"`
	KoN             int                 `json:"koN,omitempty"`
	KoChance        *float64            `json:"koChance,omitempty"`
	KoGuaranteed    bool                `json:"koGuaranteed,omitempty"`
	Recovery        *DamageRecoveryInfo `json:"recovery,omitempty"`
	Recoil          *DamageRecoilInfo   `json:"recoil,omitempty"`
	HazardDamage    int                 `json:"hazardDamage,omitempty"`
	EotDamage       int                 `json:"eotDamage,omitempty"`
	Description     string              `json:"description"`
	DescriptionZh   string              `json:"descriptionZh"`
	DamageRolls     []int               `json:"damageRolls"`
	Breakdown       DamageBreakdown     `json:"breakdown"`
}

// ── Battle Numeric Enum Codes (aligned 1:1 with frontend/shared-types/src/constants.ts) ──

const (
	BattleTypeStellar     = 99 // Stellar (星晶)
	BattleBoostedStatAuto = 99 // auto-select highest stat

	BattleGameTypeSingles = 1 // Singles (单打)
	BattleGameTypeDoubles = 2 // Doubles (双打)

	BattleSwitchingIn  = 1 // switching in (换入)
	BattleSwitchingOut = 2 // switching out (换出)

	BattleStatusTox = 4 // badly poisoned (剧毒)
)

type battleTypeDef struct {
	en string
	zh string
}

// Single source of truth for numeric type IDs (1..18 + 99 Stellar) -> English/Chinese names.
var battleTypeDefs = map[int]battleTypeDef{
	1:                 {en: "Normal", zh: "一般"},
	2:                 {en: "Fire", zh: "火"},
	3:                 {en: "Water", zh: "水"},
	4:                 {en: "Electric", zh: "电"},
	5:                 {en: "Grass", zh: "草"},
	6:                 {en: "Ice", zh: "冰"},
	7:                 {en: "Fighting", zh: "格斗"},
	8:                 {en: "Poison", zh: "毒"},
	9:                 {en: "Ground", zh: "地面"},
	10:                {en: "Flying", zh: "飞行"},
	11:                {en: "Psychic", zh: "超能力"},
	12:                {en: "Bug", zh: "虫"},
	13:                {en: "Rock", zh: "岩石"},
	14:                {en: "Ghost", zh: "幽灵"},
	15:                {en: "Dragon", zh: "龙"},
	16:                {en: "Dark", zh: "恶"},
	17:                {en: "Steel", zh: "钢"},
	18:                {en: "Fairy", zh: "妖精"},
	BattleTypeStellar: {en: "Stellar", zh: "星晶"},
}

var battleMoveCategoryEn = map[int]string{
	1: "Physical",
	2: "Special",
	3: "Status",
}

var battleWeatherEn = map[int]string{
	1: "Sun",
	2: "Rain",
	3: "Sand",
	4: "Snow",
	5: "Harsh Sunshine",
	6: "Heavy Rain",
	7: "Strong Winds",
	8: "Hail",
}

var battleTerrainEn = map[int]string{
	1: "Electric",
	2: "Grassy",
	3: "Misty",
	4: "Psychic",
}

var battleStatusEn = map[int]string{
	1:               "brn",
	2:               "par",
	3:               "psn",
	BattleStatusTox: "tox",
	5:               "slp",
	6:               "frz",
}

var battleGenderEn = map[int]string{
	1: "M",
	2: "F",
	3: "N",
}

var battleBoostedStatEn = map[int]string{
	2:                     "atk",
	3:                     "def",
	4:                     "spa",
	5:                     "spd",
	6:                     "spe",
	BattleBoostedStatAuto: "auto",
}

var battleSwitchingEn = map[int]string{
	BattleSwitchingIn:  "in",
	BattleSwitchingOut: "out",
}

type battleEntityNames struct {
	PokemonID int // populated for form entries to validate formId -> pokemonId ownership
	NameEn    string
	NameZh    string
}

type battleFormMeta struct {
	ID             int
	PokemonID      int
	NameEn         string
	NameZh         string
	IsDefault      bool
	RequiredItemID int
}

type battleEntityQuery struct {
	formIDs    []int
	pokemonIDs []int
	abilityIDs []int
	itemIDs    []int
	moveIDs    []int
}

type battleEntityBundle struct {
	forms       map[int]battleEntityNames
	defaultPoke map[int]battleEntityNames
	abilities   map[int]battleEntityNames
	items       map[int]battleEntityNames
	moves       map[int]battleEntityNames
}

func mapOrKey(m map[string]string, key string) string {
	if v, ok := m[key]; ok && v != "" {
		return v
	}
	return key
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func formDisplayNameZh(displayNameZh, nameZh string, isDefault bool, speciesNameZh string) string {
	if isDefault && speciesNameZh != "" {
		return speciesNameZh
	}
	if displayNameZh != "" {
		return displayNameZh
	}
	if nameZh != "" {
		return nameZh
	}
	return speciesNameZh
}

// WarmupBattleEngine pre-compiles and initializes one warm goja runtime in the bounded VM pool.
func (s *Service) WarmupBattleEngine(ctx context.Context) error {
	return battle.Warmup(ctx)
}

const battleDamageTimeout = 5 * time.Second

// CalculateDamage resolves all IDs, assembles the JS engine payload, invokes battle.Eval,
// and enriches the raw engine output with Chinese breakdown factors and description.
func (s *Service) CalculateDamage(ctx context.Context, input DamageCalcInput) (*DamageCalcResult, error) {
	// Cap single damage calc duration so a stalled JS evaluation cannot monopolize
	// the bounded Goja VM pool until http.Server.WriteTimeout (60s).
	ctx, cancel := context.WithTimeout(ctx, battleDamageTimeout)
	defer cancel()

	var q battleEntityQuery
	collectSideIDs := func(p *PokemonCalcInput) {
		if fid, ok := p.FormID.Int(); ok {
			q.formIDs = append(q.formIDs, fid)
		} else if pid, ok := p.PokemonID.Int(); ok {
			q.pokemonIDs = append(q.pokemonIDs, pid)
		}
		if aid, ok := p.AbilityID.Int(); ok {
			q.abilityIDs = append(q.abilityIDs, aid)
		}
		if iid, ok := p.ItemID.Int(); ok {
			q.itemIDs = append(q.itemIDs, iid)
		}
	}
	collectSideIDs(input.Attacker)
	collectSideIDs(input.Defender)
	if mid, ok := input.Move.ID.Int(); ok {
		q.moveIDs = append(q.moveIDs, mid)
	}

	bundle, err := s.resolveBattleEntities(ctx, q)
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

// ── JS Engine Payload Assembly ──

func natureIDToEn(natureID int) string {
	if def, ok := utils.NatureDefs[natureID]; ok && def.NameEn != "" {
		// smogon-calc expects Title Case English nature names (e.g. "Adamant", "Timid").
		return strings.ToUpper(def.NameEn[:1]) + def.NameEn[1:]
	}
	return "Serious"
}

func natureIDToZh(natureID int) string {
	if def, ok := utils.NatureDefs[natureID]; ok && def.NameZh != "" {
		return def.NameZh
	}
	return "认真"
}

func buildPokemonOpts(poke *PokemonCalcInput, abilityEn, itemEn string) map[string]any {
	level := poke.Level
	if level == 0 {
		level = 50
	}
	// Default abilityOn to false to match smogon-calc semantics; conditional abilities
	// (Intimidate, Electromorphosis, Analytic, Stakeout, Slow Start, Unburden, Intrepid Sword/Dauntless Shield)
	// must only activate when explicitly toggled on.
	abilityOn := false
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
	if genderEn, ok := battleGenderEn[poke.Gender]; ok {
		opts["gender"] = genderEn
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
	if statusEn, ok := battleStatusEn[poke.Status]; ok {
		opts["status"] = statusEn
		if poke.Status == BattleStatusTox {
			opts["toxicCounter"] = poke.ToxicCounter
		}
	}
	if def, ok := battleTypeDefs[poke.TeraType]; ok {
		opts["teraType"] = def.en
	}
	if poke.AlliesFainted != nil {
		opts["alliesFainted"] = *poke.AlliesFainted
	}
	if bsEn, ok := battleBoostedStatEn[poke.BoostedStat]; ok {
		opts["boostedStat"] = bsEn
	}
	if poke.Overrides != nil {
		ov := map[string]any{}
		if bs := poke.Overrides.BaseStats.toMap(); bs != nil {
			ov["baseStats"] = bs
		}
		if len(poke.Overrides.Types) > 0 {
			types := make([]string, 0, len(poke.Overrides.Types))
			for _, tid := range poke.Overrides.Types {
				if def, ok := battleTypeDefs[tid]; ok && tid != BattleTypeStellar {
					types = append(types, def.en)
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

func buildMoveOpts(move *MoveCalcInput, attacker *PokemonCalcInput, atkAbilityEn, atkItemEn string) map[string]any {
	moveOpts := map[string]any{
		"isCrit":            move.IsCrit,
		"useZ":              move.UseZ,
		"useMax":            attacker.IsDynamaxed || move.UseMax,
		"isStellarFirstUse": move.IsStellarFirstUse,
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
		if def, ok := battleTypeDefs[move.Overrides.Type]; ok {
			mo["type"] = def.en
		}
		if catEn, ok := battleMoveCategoryEn[move.Overrides.Category]; ok {
			mo["category"] = catEn
		}
		if len(mo) > 0 {
			moveOpts["overrides"] = mo
		}
	}
	return moveOpts
}

func buildSideOpts(side *SideInput) map[string]any {
	if side == nil {
		return nil
	}
	m := make(map[string]any, 6)
	if side.IsSR {
		m["isSR"] = true
	}
	if side.Spikes > 0 {
		m["spikes"] = side.Spikes
	}
	if side.Steelsurge {
		m["steelsurge"] = true
	}
	if side.IsReflect {
		m["isReflect"] = true
	}
	if side.IsLightScreen {
		m["isLightScreen"] = true
	}
	if side.IsAuroraVeil {
		m["isAuroraVeil"] = true
	}
	if side.IsProtected {
		m["isProtected"] = true
	}
	if side.IsSeeded {
		m["isSeeded"] = true
	}
	if side.IsNightmared {
		m["isNightmared"] = true
	}
	if side.IsSaltCured {
		m["isSaltCured"] = true
	}
	if side.IsForesight {
		m["isForesight"] = true
	}
	if side.IsCharge {
		m["isCharge"] = true
	}
	if side.IsFireBoost {
		m["isFireBoost"] = true
	}
	if side.IsTailwind {
		m["isTailwind"] = true
	}
	if side.IsHelpingHand {
		m["isHelpingHand"] = true
	}
	if side.IsFlowerGift {
		m["isFlowerGift"] = true
	}
	if side.IsPowerTrick {
		m["isPowerTrick"] = true
	}
	if side.IsSteelySpirit {
		m["isSteelySpirit"] = true
	}
	if side.IsFriendGuard {
		m["isFriendGuard"] = true
	}
	if side.IsBattery {
		m["isBattery"] = true
	}
	if side.IsPowerSpot {
		m["isPowerSpot"] = true
	}
	if swEn, ok := battleSwitchingEn[side.IsSwitching]; ok {
		m["isSwitching"] = swEn
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func buildFieldOpts(field *FieldCalcInput) (map[string]any, bool) {
	fieldOpts := map[string]any{"gameType": "Singles"}
	if field == nil {
		return fieldOpts, false
	}
	isDoubles := field.GameType == BattleGameTypeDoubles
	if isDoubles {
		fieldOpts["gameType"] = "Doubles"
	}
	if w, ok := battleWeatherEn[field.Weather]; ok {
		fieldOpts["weather"] = w
	}
	if t, ok := battleTerrainEn[field.Terrain]; ok {
		fieldOpts["terrain"] = t
	}
	fieldOpts["isGravity"] = field.IsGravity
	fieldOpts["isMagicRoom"] = field.IsMagicRoom
	fieldOpts["isWonderRoom"] = field.IsWonderRoom
	fieldOpts["isBeadsOfRuin"] = field.IsBeadsOfRuin
	fieldOpts["isTabletsOfRuin"] = field.IsTabletsOfRuin
	fieldOpts["isSwordOfRuin"] = field.IsSwordOfRuin
	fieldOpts["isVesselOfRuin"] = field.IsVesselOfRuin
	if side := buildSideOpts(field.AttackerSide); side != nil {
		fieldOpts["attackerSide"] = side
	}
	if side := buildSideOpts(field.DefenderSide); side != nil {
		fieldOpts["defenderSide"] = side
	}
	return fieldOpts, isDoubles
}

// lookupPokemon strictly resolves formId when provided (never silently falling back
// to defaultPoke on an invalid formId) and verifies formId belongs to pokemonId.
func (b *battleEntityBundle) lookupPokemon(label string, poke *PokemonCalcInput) (battleEntityNames, error) {
	pid, hasPID := poke.PokemonID.Int()
	if fid, hasFID := poke.FormID.Int(); hasFID {
		n, exists := b.forms[fid]
		if !exists || n.NameEn == "" {
			return battleEntityNames{}, fmt.Errorf("未找到%s形态（formId=%d）", label, fid)
		}
		if hasPID && n.PokemonID > 0 && n.PokemonID != pid {
			return battleEntityNames{}, fmt.Errorf("%s形态（formId=%d）不属于宝可梦（pokemonId=%d）", label, fid, pid)
		}
		return n, nil
	}
	if hasPID {
		if n, exists := b.defaultPoke[pid]; exists && n.NameEn != "" {
			return n, nil
		}
	}
	return battleEntityNames{}, fmt.Errorf("未找到%s宝可梦（pokemonId=%q）", label, string(poke.PokemonID))
}

func buildEngineRequest(input DamageCalcInput, bundle *battleEntityBundle) (battle.EngineRequest, resolvedCalcContext, error) {
	atkNames, err := bundle.lookupPokemon("攻击方", input.Attacker)
	if err != nil {
		return battle.EngineRequest{}, resolvedCalcContext{}, err
	}
	defNames, err := bundle.lookupPokemon("防守方", input.Defender)
	if err != nil {
		return battle.EngineRequest{}, resolvedCalcContext{}, err
	}
	moveID, _ := input.Move.ID.Int()
	moveNames, ok := bundle.moves[moveID]
	if !ok || moveNames.NameEn == "" {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到招式（id=%q）", string(input.Move.ID))
	}

	atkAbID, _ := input.Attacker.AbilityID.Int()
	defAbID, _ := input.Defender.AbilityID.Int()
	atkItID, _ := input.Attacker.ItemID.Int()
	defItID, _ := input.Defender.ItemID.Int()

	atkAb, defAb := bundle.abilities[atkAbID], bundle.abilities[defAbID]
	atkIt, defIt := bundle.items[atkItID], bundle.items[defItID]
	if atkAbID > 0 && atkAb.NameEn == "" {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到攻击方特性（abilityId=%d）", atkAbID)
	}
	if defAbID > 0 && defAb.NameEn == "" {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到防守方特性（abilityId=%d）", defAbID)
	}
	if atkItID > 0 && atkIt.NameEn == "" {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到攻击方道具（itemId=%d）", atkItID)
	}
	if defItID > 0 && defIt.NameEn == "" {
		return battle.EngineRequest{}, resolvedCalcContext{}, fmt.Errorf("未找到防守方道具（itemId=%d）", defItID)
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
		MoveOpts:       buildMoveOpts(input.Move, input.Attacker, atkAb.NameEn, atkIt.NameEn),
		FieldOpts:      fieldOpts,
	}
	timesUsed := 1
	if input.Move.TimesUsed != nil && *input.Move.TimesUsed > 1 {
		timesUsed = *input.Move.TimesUsed
	}
	rc := resolvedCalcContext{
		Generation:   *input.Generation,
		AtkNameZh:    atkNames.NameZh,
		DefNameZh:    defNames.NameZh,
		MoveNameZh:   moveNames.NameZh,
		MoveNameEn:   moveNames.NameEn,
		AtkAbilityZh: atkAb.NameZh,
		DefAbilityZh: defAb.NameZh,
		AtkAbilityEn: atkAb.NameEn,
		DefAbilityEn: defAb.NameEn,
		AtkItemZh:    atkIt.NameZh,
		DefItemZh:    defIt.NameZh,
		AtkItemEn:    atkIt.NameEn,
		DefItemEn:    defIt.NameEn,
		AtkAbilityID: atkAbID,
		DefAbilityID: defAbID,
		AtkItemID:    atkItID,
		DefItemID:    defItID,
		IsDoubles:    isDoubles,
		IsMagicRoom:  input.Field != nil && input.Field.IsMagicRoom,
		TimesUsed:    timesUsed,
	}
	return req, rc, nil
}

// ── Batch Entity & Modifier Resolution (Zero N+1) ──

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

func (s *Service) resolveBattleEntities(ctx context.Context, q battleEntityQuery) (*battleEntityBundle, error) {
	bundle := &battleEntityBundle{
		forms:       make(map[int]battleEntityNames, len(q.formIDs)),
		defaultPoke: make(map[int]battleEntityNames, len(q.pokemonIDs)),
		abilities:   make(map[int]battleEntityNames, len(q.abilityIDs)),
		items:       make(map[int]battleEntityNames, len(q.itemIDs)),
		moves:       make(map[int]battleEntityNames, len(q.moveIDs)),
	}

	missForms := s.splitCachedEntityIDs("form:", q.formIDs, bundle.forms)
	missDefaultPoke := s.splitCachedEntityIDs("pokedef:", q.pokemonIDs, bundle.defaultPoke)
	missAbilities := s.splitCachedEntityIDs("ability:", q.abilityIDs, bundle.abilities)
	missItems := s.splitCachedEntityIDs("item:", q.itemIDs, bundle.items)
	missMoves := s.splitCachedEntityIDs("move:", q.moveIDs, bundle.moves)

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
			PokemonID: f.PokemonID,
			NameEn:    firstNonEmpty(derefStr(f.NameEn), species.NameEn),
			NameZh:    formDisplayNameZh(derefStr(f.DisplayNameZh), f.NameZh, f.IsDefault != 0, species.NameZh),
		}
		bundle.forms[f.ID] = pair
		if pair.NameEn != "" {
			s.nameCache.Set("form:"+strconv.Itoa(f.ID), pair)
			reqItemID := 0
			if f.RequiredItemID != nil {
				reqItemID = *f.RequiredItemID
			}
			s.formMetaCache.Set("form:"+strconv.Itoa(f.ID), battleFormMeta{
				ID:             f.ID,
				PokemonID:      f.PokemonID,
				NameEn:         pair.NameEn,
				NameZh:         pair.NameZh,
				IsDefault:      f.IsDefault != 0,
				RequiredItemID: reqItemID,
			})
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
			formZh = formDisplayNameZh(derefStr(f.DisplayNameZh), f.NameZh, true, species.NameZh)
		}
		pair := battleEntityNames{
			PokemonID: pid,
			NameEn:    firstNonEmpty(formEn, species.NameEn),
			NameZh:    firstNonEmpty(species.NameZh, formZh),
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
