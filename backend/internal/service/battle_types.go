package service

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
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

// ── Battle Domain Lookup Tables & Internal Types ──

const (
	stabMultiplier        = "×1.5"
	weatherBoost          = "×1.5"
	weatherReduce         = "×0.5"
	terrainBoost          = "×1.3"
	terrainReduce         = "×0.5"
	criticalMultiplier    = "×1.5"
	screenSingles         = "×0.5"
	screenDoubles         = "×0.67"
	burnMultiplier        = "×0.5"
	protectMultiplier     = "×0.25"
	helpingHandMultiplier = "×1.5"

	effectTypeStatMultiply = 101
)

var typeZhToEn = map[string]string{
	"一般": "Normal", "火": "Fire", "水": "Water", "电": "Electric",
	"草": "Grass", "冰": "Ice", "格斗": "Fighting", "毒": "Poison",
	"地面": "Ground", "飞行": "Flying", "超能力": "Psychic", "虫": "Bug",
	"岩石": "Rock", "幽灵": "Ghost", "龙": "Dragon", "恶": "Dark",
	"钢": "Steel", "妖精": "Fairy", "星晶": "Stellar",
}

// Derived from typeZhToEn so the 19-entry type table stays single-source-of-truth.
var typeEnToZh = func() map[string]string {
	m := make(map[string]string, len(typeZhToEn))
	for zh, en := range typeZhToEn {
		m[en] = zh
	}
	return m
}()

var moveCategoryZhToEn = map[string]string{
	"物理": "Physical",
	"特殊": "Special",
	"变化": "Status",
}

var weatherKeyToEn = map[string]string{
	"sun":           "Sun",
	"rain":          "Rain",
	"sand":          "Sand",
	"snow":          "Snow",
	"hail":          "Hail",
	"harshSunlight": "Harsh Sunshine",
	"heavyRain":     "Heavy Rain",
	"strongWinds":   "Strong Winds",
}

var weatherEnToZh = map[string]string{
	"Sun":            "晴天",
	"Rain":           "雨天",
	"Sand":           "沙暴",
	"Snow":           "雪",
	"Hail":           "冰雹",
	"Harsh Sunshine": "大日照",
	"Heavy Rain":     "大雨",
	"Strong Winds":   "乱流",
}

var terrainKeyToEn = map[string]string{
	"electric": "Electric",
	"grassy":   "Grassy",
	"misty":    "Misty",
	"psychic":  "Psychic",
}

var terrainEnToZh = map[string]string{
	"Electric": "电气场地",
	"Grassy":   "青草场地",
	"Misty":    "薄雾场地",
	"Psychic":  "精神场地",
}

var statusMap = map[string]string{
	"burn": "brn", "paralysis": "par", "poison": "psn",
	"sleep": "slp", "freeze": "frz", "tox": "tox",
	"brn": "brn", "par": "par", "psn": "psn", "slp": "slp", "frz": "frz",
	"烧伤": "brn", "麻痹": "par", "中毒": "psn", "剧毒": "tox", "睡眠": "slp", "冰冻": "frz",
}

var statZhMap = map[string]string{
	"hp": "HP", "atk": "攻击", "def": "防御", "spa": "特攻", "spd": "特防", "spe": "速度",
	"HP": "HP", "Atk": "攻击", "Def": "防御", "SpA": "特攻", "SpD": "特防", "Spe": "速度",
}

var battleStatLabels = map[int]string{
	1: "HP", 2: "攻击", 3: "防御", 4: "特攻", 5: "特防", 6: "速度", 7: "命中率", 8: "闪避率",
}

var berryResistType = map[string]string{
	"Chilan Berry": "Normal", "Occa Berry": "Fire", "Passho Berry": "Water",
	"Wacan Berry": "Electric", "Rindo Berry": "Grass", "Yache Berry": "Ice",
	"Chople Berry": "Fighting", "Kebia Berry": "Poison", "Shuca Berry": "Ground",
	"Coba Berry": "Flying", "Payapa Berry": "Psychic", "Tanga Berry": "Bug",
	"Charti Berry": "Rock", "Kasib Berry": "Ghost", "Haban Berry": "Dragon",
	"Colbur Berry": "Dark", "Babiri Berry": "Steel", "Roseli Berry": "Fairy",
}

type battleEntityNames struct {
	NameEn string
	NameZh string
}

type damageModifierInfo struct {
	Value        float64
	EffectType   int
	AffectedStat *int
}

type resolvedCalcContext struct {
	AtkNameZh    string
	DefNameZh    string
	MoveNameZh   string
	AtkAbilityZh string
	DefAbilityZh string
	AtkItemZh    string
	DefItemZh    string
	AtkAbilityID int
	DefAbilityID int
	AtkItemID    int
	DefItemID    int
	IsDoubles    bool
	AbilityMods  map[int]*damageModifierInfo
	ItemMods     map[int]*damageModifierInfo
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

func formDisplayNameZh(displayNameZh *string, nameZh string, isDefault bool, speciesNameZh string) string {
	if isDefault && speciesNameZh != "" {
		return speciesNameZh
	}
	if s := derefStr(displayNameZh); s != "" {
		return s
	}
	if nameZh != "" {
		return nameZh
	}
	return speciesNameZh
}
