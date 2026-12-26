package battle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrInternal marks infrastructure/lookup/runtime failures so API handlers can
// redact internal details as CodeInternalError instead of exposing them as business errors.
var ErrInternal = errors.New("battle internal error")

// FlexID unmarshals JSON string or numeric IDs (e.g. "25" or 25) into a string.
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

func (f FlexID) Int64() (int64, bool) {
	if f == "" {
		return 0, false
	}
	v, err := strconv.ParseInt(string(f), 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

type StatsTable struct {
	HP  *int `json:"hp,omitempty"`
	Atk *int `json:"atk,omitempty"`
	Def *int `json:"def,omitempty"`
	SpA *int `json:"spa,omitempty"`
	SpD *int `json:"spd,omitempty"`
	Spe *int `json:"spe,omitempty"`
}

func (s *StatsTable) toMap() map[string]int {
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
	BaseStats *StatsTable `json:"baseStats,omitempty"`
	Types     []string    `json:"types,omitempty"`
}

type PokemonCalcInput struct {
	PokemonID     FlexID            `json:"pokemonId,omitempty"`
	FormID        FlexID            `json:"formId,omitempty"`
	Name          string            `json:"name,omitempty"`
	Level         int               `json:"level,omitempty"`
	Nature        string            `json:"nature,omitempty"`
	AbilityID     FlexID            `json:"abilityId,omitempty"`
	Ability       string            `json:"ability,omitempty"`
	AbilityOn     *bool             `json:"abilityOn,omitempty"`
	ItemID        FlexID            `json:"itemId,omitempty"`
	Item          string            `json:"item,omitempty"`
	Gender        string            `json:"gender,omitempty"`
	EVs           *StatsTable       `json:"evs,omitempty"`
	IVs           *StatsTable       `json:"ivs,omitempty"`
	Boosts        *StatsTable       `json:"boosts,omitempty"`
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
	ID                     FlexID         `json:"id,omitempty"`
	Name                   string         `json:"name,omitempty"`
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
	IsSR          bool   `json:"isSR,omitempty"`
	Spikes        int    `json:"spikes,omitempty"`
	Steelsurge    bool   `json:"steelsurge,omitempty"`
	IsReflect     bool   `json:"isReflect,omitempty"`
	IsLightScreen bool   `json:"isLightScreen,omitempty"`
	IsAuroraVeil  bool   `json:"isAuroraVeil,omitempty"`
	IsProtected   bool   `json:"isProtected,omitempty"`
	IsSeeded      bool   `json:"isSeeded,omitempty"`
	IsSaltCured    bool   `json:"isSaltCured,omitempty"`
	IsForesight    bool   `json:"isForesight,omitempty"`
	IsCharge       bool   `json:"isCharge,omitempty"`
	IsFireBoost    bool   `json:"isFireBoost,omitempty"`
	IsTailwind     bool   `json:"isTailwind,omitempty"`
	IsHelpingHand bool   `json:"isHelpingHand,omitempty"`
	IsFlowerGift  bool   `json:"isFlowerGift,omitempty"`
	IsPowerTrick  bool   `json:"isPowerTrick,omitempty"`
	IsSteelySpirit bool  `json:"isSteelySpirit,omitempty"`
	IsFriendGuard bool   `json:"isFriendGuard,omitempty"`
	IsBattery     bool   `json:"isBattery,omitempty"`
	IsPowerSpot   bool   `json:"isPowerSpot,omitempty"`
	IsSwitching   string `json:"isSwitching,omitempty"`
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

// MaxBatchSize caps the number of calculations accepted by CalculateDamageBatch
// to bound per-request CPU time and memory on low-spec hosts.
const MaxBatchSize = 64

type DamageCalcBatchItemResult struct {
	Data  *DamageCalcResult `json:"data,omitempty"`
	Error string            `json:"error,omitempty"`
}

type DamageModifierInfo struct {
	Value        float64
	EffectType   int
	AffectedStat *int
}

type PokemonLookupOpts struct {
	PokemonID string
	FormID    string
	Name      string
}

type NameLookup interface {
	PokemonNameEn(ctx context.Context, opts PokemonLookupOpts) (string, error)
	EntityNameEn(ctx context.Context, kind string, id string, nameZh string) (string, error)
	GetDamageModifier(ctx context.Context, kind string, id string, nameZh string, generation int) (*DamageModifierInfo, error)
}
