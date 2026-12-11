package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// ── Champions Usage DTOs ──

type PokemonUsageAbility struct {
	ID     *int    `json:"id"`
	NameZh string  `json:"nameZh"`
	Rank   int     `json:"rank"`
	Usage  float64 `json:"usage"`
}

type PokemonUsageItem struct {
	ID       *int    `json:"id"`
	NameZh   string  `json:"nameZh"`
	Rank     int     `json:"rank"`
	Usage    float64 `json:"usage"`
	ImageURL string  `json:"imageUrl,omitempty"`
}

type PokemonUsageNature struct {
	NatureID int     `json:"natureId"`
	NameZh   string  `json:"nameZh"`
	Rank     int     `json:"rank"`
	Usage    float64 `json:"usage"`
	Plus     string  `json:"plus,omitempty"`
	Minus    string  `json:"minus,omitempty"`
}

type PokemonUsageMove struct {
	ID       *int    `json:"id"`
	NameZh   string  `json:"nameZh"`
	Type     string  `json:"type,omitempty"`
	Category string  `json:"category,omitempty"`
	Rank     int     `json:"rank"`
	Usage    float64 `json:"usage"`
}

type PokemonUsageSpread struct {
	Rank  int     `json:"rank"`
	Usage float64 `json:"usage"`
	HP    int     `json:"hp"`
	Atk   int     `json:"atk"`
	Def   int     `json:"def"`
	SpA   int     `json:"spa"`
	SpD   int     `json:"spd"`
	Spe   int     `json:"spe"`
}

type PokemonUsageTeammate struct {
	PokemonID *int   `json:"pokemonId"`
	FormID    *int   `json:"formId"`
	NameZh    string `json:"nameZh"`
	Rank      int    `json:"rank"`
	IconURL   string `json:"iconUrl,omitempty"`
}

type PokemonUsageData struct {
	Rank           int                    `json:"rank"`
	SeasonID       int                    `json:"seasonId"`
	SeasonCode     string                 `json:"seasonCode"`
	RegulationCode string                 `json:"regulationCode"`
	Format         string                 `json:"format"`
	Abilities      []PokemonUsageAbility  `json:"abilities"`
	Items          []PokemonUsageItem     `json:"items"`
	Natures        []PokemonUsageNature   `json:"natures"`
	Moves          []PokemonUsageMove     `json:"moves"`
	Spreads        []PokemonUsageSpread   `json:"spreads"`
	Teammates      []PokemonUsageTeammate `json:"teammates"`
}

type natureDef struct {
	NameZh     string
	NameEn     string
	NameJa     string
	UpStatID   int
	DownStatID int
}

var natureStatKeyByID = map[int]string{
	2: "atk",
	3: "def",
	4: "spa",
	5: "spd",
	6: "spe",
}

// Canonical 25 natures aligned 1:1 with frontend/shared-types/src/constants.ts.
var natureDefs = map[int]natureDef{
	1:  {"勤奋", "hardy", "がんばりや", 0, 0},
	2:  {"怕寂寞", "lonely", "さみしがり", 2, 3},
	3:  {"固执", "adamant", "いじっぱり", 2, 4},
	4:  {"顽皮", "naughty", "やんちゃ", 2, 5},
	5:  {"勇敢", "brave", "ゆうかん", 2, 6},
	6:  {"大胆", "bold", "ずぶとい", 3, 2},
	7:  {"坦率", "docile", "すなお", 0, 0},
	8:  {"淘气", "impish", "わんぱく", 3, 4},
	9:  {"乐天", "lax", "のうてんき", 3, 5},
	10: {"悠闲", "relaxed", "のんき", 3, 6},
	11: {"胆小", "timid", "おくびょう", 6, 2},
	12: {"急躁", "hasty", "せっかち", 6, 3},
	13: {"认真", "serious", "まじめ", 0, 0},
	14: {"爽朗", "jolly", "ようき", 6, 4},
	15: {"天真", "naive", "むじゃき", 6, 5},
	16: {"内敛", "modest", "ひかえめ", 4, 2},
	17: {"慢吞吞", "mild", "おっとり", 4, 3},
	18: {"害羞", "bashful", "てれや", 0, 0},
	19: {"马虎", "rash", "うっかりや", 4, 5},
	20: {"冷静", "quiet", "れいせい", 4, 6},
	21: {"温和", "calm", "おだやか", 5, 2},
	22: {"温顺", "gentle", "おとなしい", 5, 3},
	23: {"慎重", "careful", "しんちょう", 5, 4},
	24: {"浮躁", "quirky", "きまぐれ", 0, 0},
	25: {"自大", "sassy", "なまいき", 5, 6},
}

var natureIDByName = func() map[string]int {
	m := make(map[string]int, len(natureDefs)*3)
	for id, def := range natureDefs {
		m[def.NameZh] = id
		m[def.NameEn] = id
		m[def.NameJa] = id
	}
	return m
}()

// ResolveNatureID resolves a Chinese, Japanese, or English nature name to its canonical ID (1..25).
func ResolveNatureID(name string) *int {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil
	}
	if id, ok := natureIDByName[trimmed]; ok {
		return &id
	}
	if id, ok := natureIDByName[strings.ToLower(trimmed)]; ok {
		return &id
	}
	return nil
}

// ── Service Method ──

func (s *Service) GetPokemonUsage(ctx context.Context, pokemonID, seasonID int, format string, formID *int) (*PokemonUsageData, error) {
	usage, err := s.store.FindChampionsUsagePokemon(ctx, seasonID, format, pokemonID, formID)
	if err != nil || usage == nil {
		return nil, err
	}

	season, err := s.store.FindChampionsSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	seasonCode := ""
	regCode := ""
	if season != nil {
		seasonCode = season.SeasonCode
		regCode = season.RegulationCode
	}

	// Abilities
	abRows, err := s.store.ListChampionsUsageAbilities(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	abilities := make([]PokemonUsageAbility, 0, len(abRows))
	for _, r := range abRows {
		abilities = append(abilities, PokemonUsageAbility{
			ID:     r.AbilityID,
			NameZh: r.AbilityNameZh,
			Rank:   r.Rank,
			Usage:  r.Percentage,
		})
	}

	// Items
	itRows, err := s.store.ListChampionsUsageItems(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	var itemIDs []int
	for _, r := range itRows {
		if r.ItemID != nil {
			itemIDs = append(itemIDs, *r.ItemID)
		}
	}
	itemMap, err := s.itemMapByID(ctx, itemIDs)
	if err != nil {
		return nil, err
	}
	items := make([]PokemonUsageItem, 0, len(itRows))
	for _, r := range itRows {
		var imgURL string
		if r.ItemID != nil {
			imgURL = itemMap[*r.ItemID].ImageURL
		}
		items = append(items, PokemonUsageItem{
			ID:       r.ItemID,
			NameZh:   r.ItemNameZh,
			Rank:     r.Rank,
			Usage:    r.Percentage,
			ImageURL: imgURL,
		})
	}

	// Natures
	natRows, err := s.store.ListChampionsUsageNatures(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	natures := make([]PokemonUsageNature, 0, len(natRows))
	for _, r := range natRows {
		nd, ok := natureDefs[r.NatureID]
		if !ok {
			nd = natureDef{NameZh: fmt.Sprintf("性格#%d", r.NatureID)}
		}
		natures = append(natures, PokemonUsageNature{
			NatureID: r.NatureID,
			NameZh:   nd.NameZh,
			Rank:     r.Rank,
			Usage:    r.Percentage,
			Plus:     natureStatKeyByID[nd.UpStatID],
			Minus:    natureStatKeyByID[nd.DownStatID],
		})
	}

	// Moves
	mvRows, err := s.store.ListChampionsUsageMoves(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	var moveIDs []int
	for _, r := range mvRows {
		if r.MoveID != nil {
			moveIDs = append(moveIDs, *r.MoveID)
		}
	}
	moveModels, err := s.store.FindMovesByIDs(ctx, moveIDs)
	if err != nil {
		return nil, err
	}
	moveMap := make(map[int]store.MoveModel, len(moveModels))
	for _, m := range moveModels {
		moveMap[m.ID] = m
	}
	moves := make([]PokemonUsageMove, 0, len(mvRows))
	for _, r := range mvRows {
		entry := PokemonUsageMove{
			ID:     r.MoveID,
			NameZh: r.MoveNameZh,
			Rank:   r.Rank,
			Usage:  r.Percentage,
		}
		if r.MoveID != nil {
			if m, ok := moveMap[*r.MoveID]; ok {
				entry.Type = derefStr(m.TypeName)
				entry.Category = derefStr(m.Category)
			}
		}
		moves = append(moves, entry)
	}

	// Spreads
	evRows, err := s.store.ListChampionsUsageEvSpreads(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	spreads := make([]PokemonUsageSpread, 0, len(evRows))
	for _, r := range evRows {
		spreads = append(spreads, PokemonUsageSpread{
			Rank:  r.Rank,
			Usage: r.Percentage,
			HP:    r.HP,
			Atk:   r.Atk,
			Def:   r.Def,
			SpA:   r.SpA,
			SpD:   r.SpD,
			Spe:   r.Spe,
		})
	}

	// Teammates
	ptRows, err := s.store.ListChampionsUsagePartners(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	var ptPokeIDs, ptFormIDs []int
	for _, r := range ptRows {
		if r.PartnerPokemonID != nil {
			ptPokeIDs = append(ptPokeIDs, *r.PartnerPokemonID)
		}
		if r.PartnerFormID != nil {
			ptFormIDs = append(ptFormIDs, *r.PartnerFormID)
		}
	}
	ptPokeMap, err := s.pokemonMapByID(ctx, ptPokeIDs)
	if err != nil {
		return nil, err
	}
	ptFormMap, err := s.formMapByID(ctx, ptFormIDs)
	if err != nil {
		return nil, err
	}
	ptDefForms, err := s.defaultFormMapByPokemon(ctx, ptPokeIDs)
	if err != nil {
		return nil, err
	}
	var allPtFormIDs []int
	allPtFormIDs = append(allPtFormIDs, ptFormIDs...)
	for _, df := range ptDefForms {
		allPtFormIDs = append(allPtFormIDs, df.ID)
	}
	ptImgMap, err := s.officialImagesMap(ctx, allPtFormIDs)
	if err != nil {
		return nil, err
	}

	teammates := make([]PokemonUsageTeammate, 0, len(ptRows))
	for _, r := range ptRows {
		nameZh := r.PartnerSlug
		if r.PartnerFormID != nil {
			if f, ok := ptFormMap[*r.PartnerFormID]; ok && !f.IsDefault {
				if f.DisplayNameZh != "" {
					nameZh = f.DisplayNameZh
				} else if f.NameZh != "" {
					nameZh = f.NameZh
				}
			} else if r.PartnerPokemonID != nil {
				if p, ok := ptPokeMap[*r.PartnerPokemonID]; ok && p.NameZh != "" {
					nameZh = p.NameZh
				}
			}
		} else if r.PartnerPokemonID != nil {
			if p, ok := ptPokeMap[*r.PartnerPokemonID]; ok && p.NameZh != "" {
				nameZh = p.NameZh
			}
		}

		var resolvedFID int
		if r.PartnerFormID != nil {
			resolvedFID = *r.PartnerFormID
		} else if r.PartnerPokemonID != nil {
			if df, ok := ptDefForms[*r.PartnerPokemonID]; ok {
				resolvedFID = df.ID
			}
		}
		var iconURL string
		if resolvedFID > 0 {
			if img := ptImgMap[resolvedFID]; img != nil {
				iconURL = img.URL
			}
		}
		teammates = append(teammates, PokemonUsageTeammate{
			PokemonID: r.PartnerPokemonID,
			FormID:    r.PartnerFormID,
			NameZh:    nameZh,
			Rank:      r.Rank,
			IconURL:   iconURL,
		})
	}

	return &PokemonUsageData{
		Rank:           usage.Rank,
		SeasonID:       seasonID,
		SeasonCode:     seasonCode,
		RegulationCode: regCode,
		Format:         usage.Format,
		Abilities:      abilities,
		Items:          items,
		Natures:        natures,
		Moves:          moves,
		Spreads:        spreads,
		Teammates:      teammates,
	}, nil
}
