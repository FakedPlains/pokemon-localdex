package battle

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrInternal marks infrastructure/runtime failures (bundle compile/init, panic,
// JSON unmarshal error) so API handlers can redact internal details as
// CodeInternalError instead of exposing them as business errors.
var ErrInternal = errors.New("battle internal error")

// MaxBatchSize caps the number of evaluations accepted by EvalBatch
// to bound per-request CPU time and memory on low-spec hosts.
const MaxBatchSize = 64

// DynamaxFlag unmarshals smogon-calc's `boolean | 'gmax'` dynamax state
// (introduced in upstream #805) without failing JSON unmarshaling.
type DynamaxFlag string

func (d *DynamaxFlag) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == "false" {
		*d = ""
		return nil
	}
	if s == "true" {
		*d = "true"
		return nil
	}
	var str string
	if err := json.Unmarshal(data, &str); err == nil {
		str = strings.TrimSpace(str)
		if strings.EqualFold(str, "false") {
			*d = ""
		} else {
			*d = DynamaxFlag(str)
		}
		return nil
	}
	return fmt.Errorf("invalid dynamax flag: %s", s)
}

func (d DynamaxFlag) IsActive() bool {
	return d != ""
}

func (d DynamaxFlag) IsGmax() bool {
	return strings.EqualFold(string(d), "gmax")
}

// EngineRequest is the pre-assembled payload passed directly into smogon_bundle.js
// (`globalThis.__localdexCalc`). All ID resolution, option mapping, and validation
// are performed upstream in internal/service.
type EngineRequest struct {
	Generation     int            `json:"generation"`
	AtkNameEn      string         `json:"atkNameEn"`
	AtkDisplayName string         `json:"atkDisplayName,omitempty"`
	AttackerOpts   map[string]any `json:"attackerOpts,omitempty"`
	DefNameEn      string         `json:"defNameEn"`
	DefDisplayName string         `json:"defDisplayName,omitempty"`
	DefenderOpts   map[string]any `json:"defenderOpts,omitempty"`
	MoveNameEn     string         `json:"moveNameEn"`
	MoveOpts       map[string]any `json:"moveOpts,omitempty"`
	FieldOpts      map[string]any `json:"fieldOpts,omitempty"`
}

// RawDesc mirrors the rawDesc object emitted by @fakedplains/smogon-calc.
type RawDesc struct {
	AttackBoost            int         `json:"attackBoost,omitempty"`
	AttackEVs              string      `json:"attackEVs,omitempty"`
	AttackerItem           string      `json:"attackerItem,omitempty"`
	AttackerAbility        string      `json:"attackerAbility,omitempty"`
	IsBurned               bool        `json:"isBurned,omitempty"`
	AttackerTera           string      `json:"attackerTera,omitempty"`
	AttackerName           string      `json:"attackerName,omitempty"`
	AlliesFainted          int         `json:"alliesFainted,omitempty"`
	IsStellarFirstUse      bool        `json:"isStellarFirstUse,omitempty"`
	IsHelpingHand          bool        `json:"isHelpingHand,omitempty"`
	IsCharge               bool        `json:"isCharge,omitempty"`
	IsFireBoost            bool        `json:"isFireBoost,omitempty"`
	IsFlowerGiftAttacker   bool        `json:"isFlowerGiftAttacker,omitempty"`
	IsFlowerGiftDefender   bool        `json:"isFlowerGiftDefender,omitempty"`
	IsPowerTrickAttacker   bool        `json:"isPowerTrickAttacker,omitempty"`
	IsPowerTrickDefender   bool        `json:"isPowerTrickDefender,omitempty"`
	IsSteelySpiritAttacker bool        `json:"isSteelySpiritAttacker,omitempty"`
	IsFriendGuard          bool        `json:"isFriendGuard,omitempty"`
	IsBattery              bool        `json:"isBattery,omitempty"`
	IsPowerSpot            bool        `json:"isPowerSpot,omitempty"`
	IsSwitching            string      `json:"isSwitching,omitempty"`
	Rivalry                string      `json:"rivalry,omitempty"`
	MoveName               string      `json:"moveName,omitempty"`
	MoveBP                 float64     `json:"moveBP,omitempty"`
	MoveType               string      `json:"moveType,omitempty"`
	MoveTurns              string      `json:"moveTurns,omitempty"`
	Hits                   int         `json:"hits,omitempty"`
	DefenseBoost           int         `json:"defenseBoost,omitempty"`
	HPEVs                  string      `json:"HPEVs,omitempty"`
	DefenseEVs             string      `json:"defenseEVs,omitempty"`
	DefenderItem           string      `json:"defenderItem,omitempty"`
	DefenderAbility        string      `json:"defenderAbility,omitempty"`
	DefenderTera           string      `json:"defenderTera,omitempty"`
	IsDefenderDynamaxed    DynamaxFlag `json:"isDefenderDynamaxed,omitempty"`
	IsProtected            bool        `json:"isProtected,omitempty"`
	DefenderName           string      `json:"defenderName,omitempty"`
	Weather                string      `json:"weather,omitempty"`
	Terrain                string      `json:"terrain,omitempty"`
	IsReflect              bool        `json:"isReflect,omitempty"`
	IsLightScreen          bool        `json:"isLightScreen,omitempty"`
	IsAuroraVeil           bool        `json:"isAuroraVeil,omitempty"`
	IsCritical             bool        `json:"isCritical,omitempty"`
	IsWonderRoom           bool        `json:"isWonderRoom,omitempty"`
	IsBeadsOfRuin          bool        `json:"isBeadsOfRuin,omitempty"`
	IsSwordOfRuin          bool        `json:"isSwordOfRuin,omitempty"`
	IsTabletsOfRuin        bool        `json:"isTabletsOfRuin,omitempty"`
	IsVesselOfRuin         bool        `json:"isVesselOfRuin,omitempty"`
}

// EngineRecovery mirrors normalized result.recovery('%') output from smogon-calc.
type EngineRecovery struct {
	Min        int     `json:"min"`
	Max        int     `json:"max"`
	MinPercent float64 `json:"minPercent"`
	MaxPercent float64 `json:"maxPercent"`
	Text       string  `json:"text"`
}

// EngineRecoil mirrors normalized result.recoil('%') output from smogon-calc.
type EngineRecoil struct {
	Kind       string  `json:"kind"` // "recoil" | "crash" | "struggle"
	Min        int     `json:"min"`
	Max        int     `json:"max"`
	MinPercent float64 `json:"minPercent"`
	MaxPercent float64 `json:"maxPercent"`
	Text       string  `json:"text"`
}

// EngineResponse is the raw JSON response returned by __localdexCalc in smogon_bundle.js.
type EngineResponse struct {
	Min               int             `json:"min"`
	Max               int             `json:"max"`
	Average           float64         `json:"average"`
	MinPercent        float64         `json:"minPercent"`
	MaxPercent        float64         `json:"maxPercent"`
	AttackerHP        int             `json:"attackerHp,omitempty"`
	DefenderHP        int             `json:"defenderHp"`
	DefenderCurHP     int             `json:"defenderCurHp,omitempty"`
	DefenderAtFullHP  bool            `json:"defenderAtFullHp,omitempty"`
	Description       string          `json:"description"`
	DamageRolls       []int           `json:"damageRolls"`
	RawDesc           RawDesc         `json:"rawDesc"`
	MoveType          string          `json:"moveType"`
	MoveCategory      string          `json:"moveCategory,omitempty"`
	MovePower         float64         `json:"movePower,omitempty"`
	MoveHits          int             `json:"moveHits,omitempty"`
	AttackerTypes     []string        `json:"attackerTypes,omitempty"`
	DefenderTypes     []string        `json:"defenderTypes"`
	TypeEffectiveness float64         `json:"typeEffectiveness"`
	HasStab           bool            `json:"hasStab"`
	KoText            string          `json:"koText"`
	KoN               int             `json:"koN,omitempty"`
	KoChance          *float64        `json:"koChance,omitempty"`
	KoGuaranteed      bool            `json:"koGuaranteed,omitempty"`
	Recovery          *EngineRecovery `json:"recovery,omitempty"`
	Recoil            *EngineRecoil   `json:"recoil,omitempty"`
	HazardDamage      int             `json:"hazardDamage,omitempty"`
	HazardTexts       []string        `json:"hazardTexts,omitempty"`
	EotDamage         int             `json:"eotDamage,omitempty"`
	EotTexts          []string        `json:"eotTexts,omitempty"`
	ToxicCounter      int             `json:"toxicCounter,omitempty"`
}

// EngineBatchItem captures the isolated outcome of one slot in EvalBatch.
type EngineBatchItem struct {
	Response *EngineResponse
	Err      error
}
