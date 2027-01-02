package service

import (
	"context"
	"slices"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Pokemon & Form DTOs ──

type PokemonIdentity struct {
	ID     int    `json:"id"`
	NameZh string `json:"nameZh"`
}

// PokemonListItem is the unified list DTO for GET /pokemon?view=card|table.
// In "card" view (default), Abilities, HiddenAbility, and BaseStats are omitted to minimize queries and payload.
type PokemonListItem struct {
	ID              int         `json:"id"`
	DexNumber       int         `json:"dexNumber"`
	NameZh          string      `json:"nameZh"`
	NameEn          string      `json:"nameEn,omitempty"`
	PrimaryType     string      `json:"primaryType,omitempty"`
	SecondaryType   string      `json:"secondaryType,omitempty"`
	Abilities       []string    `json:"abilities,omitempty"`
	HiddenAbility   string      `json:"hiddenAbility,omitempty"`
	BaseStats       *StatBlock  `json:"baseStats,omitempty"`
	Image           *ImageAsset `json:"image,omitempty"`
	UsageRank       *int        `json:"usageRank,omitempty"`
	UsageRankChange *int        `json:"usageRankChange,omitempty"`
	FormID          *int        `json:"formId,omitempty"`
	FormType        string      `json:"formType,omitempty"`
	FormName        string      `json:"formName,omitempty"`
}

type FormAbilityItem struct {
	NameZh      string `json:"nameZh"`
	IsHidden    bool   `json:"isHidden"`
	AbilityID   *int   `json:"abilityId,omitempty"`
	Description string `json:"description,omitempty"`
}

type FormStatVariant struct {
	Generation      int       `json:"generation"`
	GameVersionCode string    `json:"gameVersionCode,omitempty"`
	BaseStats       StatBlock `json:"baseStats"`
}

type FormTypeVariant struct {
	Generation      int    `json:"generation"`
	GameVersionCode string `json:"gameVersionCode,omitempty"`
	PrimaryType     string `json:"primaryType"`
	SecondaryType   string `json:"secondaryType,omitempty"`
}

type FormAbilityVariant struct {
	Generation      int               `json:"generation"`
	GameVersionCode string            `json:"gameVersionCode,omitempty"`
	Abilities       []FormAbilityItem `json:"abilities"`
}

type RequiredItemInfo struct {
	ID       string `json:"id"`
	NameZh   string `json:"nameZh"`
	ImageURL string `json:"imageUrl,omitempty"`
}

type PokemonFormEntry struct {
	ID                   int                   `json:"id"`
	FormKey              string                `json:"formKey"`
	FormType             string                `json:"formType"`
	FormCategory         string                `json:"formCategory"`
	CanonicalNameZh      string                `json:"canonicalNameZh"`
	DisplayNameZh        string                `json:"displayNameZh"`
	NameZh               string                `json:"nameZh"`
	NameEn               string                `json:"nameEn,omitempty"`
	IsDefault            bool                  `json:"isDefault"`
	SortOrder            int                   `json:"sortOrder"`
	Category             string                `json:"category,omitempty"`
	HeightM              *float64              `json:"heightM,omitempty"`
	WeightKg             *float64              `json:"weightKg,omitempty"`
	IntroducedGeneration *int                  `json:"introducedGeneration,omitempty"`
	PrimaryType          string                `json:"primaryType,omitempty"`
	SecondaryType        string                `json:"secondaryType,omitempty"`
	Abilities            []FormAbilityItem     `json:"abilities"`
	BaseStats            *StatBlock            `json:"baseStats,omitempty"`
	Images               map[string]ImageAsset `json:"images"`
	StatVariants         []FormStatVariant     `json:"statVariants,omitempty"`
	TypeVariants         []FormTypeVariant     `json:"typeVariants,omitempty"`
	AbilityVariants      []FormAbilityVariant  `json:"abilityVariants,omitempty"`
	RequiredItem         *RequiredItemInfo     `json:"requiredItem,omitempty"`
}

type PokemonSummaryDetail struct {
	ID            int                `json:"id"`
	DexNumber     int                `json:"dexNumber"`
	NameZh        string             `json:"nameZh"`
	NameJa        string             `json:"nameJa,omitempty"`
	NameEn        string             `json:"nameEn,omitempty"`
	PrimaryType   string             `json:"primaryType,omitempty"`
	SecondaryType string             `json:"secondaryType,omitempty"`
	Abilities     []string           `json:"abilities"`
	HiddenAbility string             `json:"hiddenAbility,omitempty"`
	BaseStats     *StatBlock         `json:"baseStats,omitempty"`
	Image         *ImageAsset        `json:"image,omitempty"`
	ShinyImage    *ImageAsset        `json:"shinyImage,omitempty"`
	Category      string             `json:"category,omitempty"`
	HeightM       *float64           `json:"heightM,omitempty"`
	WeightKg      *float64           `json:"weightKg,omitempty"`
	Forms         []PokemonFormEntry `json:"forms"`
	Source        *SourceMeta        `json:"source,omitempty"`
}

type PokemonEntry struct {
	PokemonSummaryDetail
	EvolutionChain []EvolutionStep `json:"evolutionChain"`
}

type PokemonListFilters struct {
	Query             string
	Types             []string
	Generation        *int
	ChampionsSeasonID *int
	UseLatestSeason   bool
	BattleFormat      string
	Sort              string
	Order             string
	View              string // "card" (default) | "table"
	Limit             *int
	Offset            int
}

// ── Internal Assembly Helpers ──

type pokemonBasicRow struct {
	ID                   int
	DexNumber            int
	NameZh               string
	NameJa               string
	NameEn               string
	IntroducedGeneration *int
}

type formBasicRow struct {
	ID            int
	PokemonID     int
	FormType      string
	FormCategory  string
	NameZh        string
	DisplayNameZh string
	IsDefault     bool
	SortOrder     int
}

type formAbilityAgg struct {
	Abilities []string
	Hidden    string
}

func (s *Service) GetPokemonIdentity(ctx context.Context, idOrName string) (*PokemonIdentity, error) {
	row, err := s.store.FindPokemonIdentity(ctx, idOrName)
	if err != nil || row == nil {
		return nil, err
	}
	return &PokemonIdentity{ID: row.ID, NameZh: row.NameZh}, nil
}

func (s *Service) pokemonMapByID(ctx context.Context, pokemonIDs []int) (map[int]pokemonBasicRow, error) {
	rows, err := s.store.FindPokemonByIDs(ctx, pokemonIDs)
	if err != nil {
		return nil, err
	}
	result := make(map[int]pokemonBasicRow, len(rows))
	for _, r := range rows {
		result[r.ID] = pokemonBasicRow{
			ID:                   r.ID,
			DexNumber:            r.ID,
			NameZh:               r.NameZh,
			NameJa:               derefStr(r.NameJa),
			NameEn:               derefStr(r.NameEn),
			IntroducedGeneration: r.IntroducedGeneration,
		}
	}
	return result, nil
}

func (s *Service) formMapByID(ctx context.Context, formIDs []int) (map[int]formBasicRow, error) {
	rows, err := s.store.FindFormsByIDs(ctx, formIDs)
	if err != nil {
		return nil, err
	}
	result := make(map[int]formBasicRow, len(rows))
	for _, r := range rows {
		result[r.ID] = formBasicRow{
			ID:            r.ID,
			PokemonID:     r.PokemonID,
			FormType:      r.FormType,
			FormCategory:  r.FormCategory,
			NameZh:        r.NameZh,
			DisplayNameZh: derefStr(r.DisplayNameZh),
			IsDefault:     r.IsDefault != 0,
			SortOrder:     r.SortOrder,
		}
	}
	return result, nil
}

func (s *Service) defaultFormMapByPokemon(ctx context.Context, pokemonIDs []int) (map[int]formBasicRow, error) {
	rows, err := s.store.FindDefaultFormsByPokemonIDs(ctx, pokemonIDs)
	if err != nil {
		return nil, err
	}
	result := make(map[int]formBasicRow, len(rows))
	for _, r := range rows {
		if _, exists := result[r.PokemonID]; !exists {
			result[r.PokemonID] = formBasicRow{
				ID:            r.ID,
				PokemonID:     r.PokemonID,
				FormType:      r.FormType,
				NameZh:        r.NameZh,
				DisplayNameZh: derefStr(r.DisplayNameZh),
				IsDefault:     r.IsDefault != 0,
			}
		}
	}
	return result, nil
}

func (s *Service) formTypeSet(ctx context.Context, types []string) (map[int]bool, error) {
	ids, err := s.store.FindFormIDsByTypes(ctx, types)
	if err != nil {
		return nil, err
	}
	set := make(map[int]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set, nil
}

func buildFormStatsMap(rows []store.PokemonFormStatModel) map[int]*StatBlock {
	result := make(map[int]*StatBlock, len(rows))
	for _, r := range rows {
		sb := &StatBlock{HP: r.HP, Atk: r.Atk, Def: r.Def, SpA: r.SpA, SpD: r.SpD, Spe: r.Spe}
		result[r.FormID] = sb
	}
	return result
}

func (s *Service) currentFormStatsMap(ctx context.Context, formIDs []int) (map[int]*StatBlock, error) {
	rows, err := s.store.ListFormStatsByFormIDs(ctx, formIDs, true)
	if err != nil {
		return nil, err
	}
	return buildFormStatsMap(rows), nil
}

func (s *Service) championsFormStatsMap(ctx context.Context, formIDs []int) (map[int]*StatBlock, error) {
	rows, err := s.store.ListChampionsFormStatsByFormIDs(ctx, formIDs)
	if err != nil {
		return nil, err
	}
	return buildFormStatsMap(rows), nil
}

func (s *Service) currentFormTypesMap(ctx context.Context, formIDs []int) (map[int][]string, error) {
	rows, err := s.store.ListFormTypesByFormIDs(ctx, formIDs, true)
	if err != nil {
		return nil, err
	}
	result := make(map[int][]string, len(formIDs))
	for _, r := range rows {
		arr := result[r.FormID]
		if !slices.Contains(arr, r.TypeName) {
			result[r.FormID] = append(arr, r.TypeName)
		}
	}
	return result, nil
}

func buildFormAbilitiesMap(rows []store.PokemonFormAbilityModel, capHint int) map[int]*formAbilityAgg {
	result := make(map[int]*formAbilityAgg, capHint)
	for _, r := range rows {
		agg, ok := result[r.FormID]
		if !ok {
			agg = &formAbilityAgg{Abilities: make([]string, 0, 2)}
			result[r.FormID] = agg
		}
		if r.IsHidden != 0 {
			if agg.Hidden == "" {
				agg.Hidden = r.AbilityNameZh
			}
		} else if !slices.Contains(agg.Abilities, r.AbilityNameZh) {
			agg.Abilities = append(agg.Abilities, r.AbilityNameZh)
		}
	}
	return result
}

func (s *Service) currentFormAbilitiesMap(ctx context.Context, formIDs []int) (map[int]*formAbilityAgg, error) {
	rows, err := s.store.ListFormAbilitiesByFormIDs(ctx, formIDs, true)
	if err != nil {
		return nil, err
	}
	return buildFormAbilitiesMap(rows, len(formIDs)), nil
}

func (s *Service) championsFormAbilitiesMap(ctx context.Context, formIDs []int) (map[int]*formAbilityAgg, error) {
	rows, err := s.store.ListChampionsFormAbilitiesByFormIDs(ctx, formIDs)
	if err != nil {
		return nil, err
	}
	return buildFormAbilitiesMap(rows, len(formIDs)), nil
}

func (s *Service) officialImagesMap(ctx context.Context, formIDs []int) (map[int]*ImageAsset, error) {
	rows, err := s.store.ListFormImagesByFormIDs(ctx, formIDs, "official")
	if err != nil {
		return nil, err
	}
	result := make(map[int]*ImageAsset, len(rows))
	for _, r := range rows {
		result[r.FormID] = &ImageAsset{URL: r.URL, Alt: derefStr(r.Alt)}
	}
	return result, nil
}

func (s *Service) abilityDescriptionsMap(ctx context.Context, abilityIDs []int) (map[int]string, error) {
	rows, err := s.store.FindAbilitiesByIDs(ctx, abilityIDs)
	if err != nil {
		return nil, err
	}
	result := make(map[int]string, len(rows))
	for _, r := range rows {
		result[r.ID] = derefStr(r.Description)
	}
	return result, nil
}

type itemBasicRow struct {
	ID       int
	NameZh   string
	ImageURL string
}

func (s *Service) itemMapByID(ctx context.Context, itemIDs []int) (map[int]itemBasicRow, error) {
	rows, err := s.store.FindItemsByIDs(ctx, itemIDs)
	if err != nil {
		return nil, err
	}
	result := make(map[int]itemBasicRow, len(rows))
	for _, r := range rows {
		result[r.ID] = itemBasicRow{
			ID:       r.ID,
			NameZh:   r.NameZh,
			ImageURL: derefStr(r.ImageURL),
		}
	}
	return result, nil
}
