package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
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

type PokemonUsageRankHistoryPoint struct {
	Date string `json:"date"`
	Rank int    `json:"rank"`
}

type PokemonUsageRankHistoryData struct {
	CurrentRank    int                            `json:"currentRank"`
	PreviousRank   *int                           `json:"previousRank,omitempty"`
	RankChange     *int                           `json:"rankChange,omitempty"`
	SeasonID       int                            `json:"seasonId"`
	SeasonCode     string                         `json:"seasonCode"`
	RegulationCode string                         `json:"regulationCode"`
	Format         string                         `json:"format"`
	UpdatedAt      string                         `json:"updatedAt,omitempty"`
	History        []PokemonUsageRankHistoryPoint `json:"history"`
}

type PokemonUsageData struct {
	Rank           int                            `json:"rank"`
	PreviousRank   *int                           `json:"previousRank,omitempty"`
	RankChange     *int                           `json:"rankChange,omitempty"`
	RankHistory    []PokemonUsageRankHistoryPoint `json:"rankHistory,omitempty"`
	UpdatedAt      string                         `json:"updatedAt,omitempty"`
	SeasonID       int                            `json:"seasonId"`
	SeasonCode     string                         `json:"seasonCode"`
	RegulationCode string                         `json:"regulationCode"`
	Format         string                         `json:"format"`
	Abilities      []PokemonUsageAbility          `json:"abilities"`
	Items          []PokemonUsageItem             `json:"items"`
	Natures        []PokemonUsageNature           `json:"natures"`
	Moves          []PokemonUsageMove             `json:"moves"`
	Spreads        []PokemonUsageSpread           `json:"spreads"`
	Teammates      []PokemonUsageTeammate         `json:"teammates"`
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
	fidKey := 0
	if formID != nil {
		fidKey = *formID
	}
	cacheKey := fmt.Sprintf("usage:%d:%d:%s:%d", pokemonID, seasonID, format, fidKey)
	if cached, ok := s.usageCache.Get(cacheKey); ok {
		return cached, nil
	}

	usage, err := s.store.FindChampionsUsagePokemon(ctx, seasonID, format, pokemonID, formID)
	if err != nil {
		return nil, err
	}
	if usage == nil {
		s.usageCache.Set(cacheKey, nil)
		return nil, nil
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
	abilityIDs := make([]int, 0, len(abRows))
	for _, r := range abRows {
		if r.AbilityID > 0 {
			abilityIDs = append(abilityIDs, r.AbilityID)
		}
	}
	abilityModels, err := s.store.FindAbilitiesByIDs(ctx, abilityIDs)
	if err != nil {
		return nil, err
	}
	abilityMap := make(map[int]store.AbilityModel, len(abilityModels))
	for _, a := range abilityModels {
		abilityMap[a.ID] = a
	}
	abilities := make([]PokemonUsageAbility, 0, len(abRows))
	for _, r := range abRows {
		aid := r.AbilityID
		nameZh := fmt.Sprintf("特性#%d", aid)
		if a, ok := abilityMap[aid]; ok && a.NameZh != "" {
			nameZh = a.NameZh
		}
		abilities = append(abilities, PokemonUsageAbility{
			ID:     &aid,
			NameZh: nameZh,
			Rank:   r.Rank,
			Usage:  r.Percentage,
		})
	}

	// Items
	itRows, err := s.store.ListChampionsUsageItems(ctx, usage.ID)
	if err != nil {
		return nil, err
	}
	itemIDs := make([]int, 0, len(itRows))
	for _, r := range itRows {
		if r.ItemID > 0 {
			itemIDs = append(itemIDs, r.ItemID)
		}
	}
	itemMap, err := s.itemMapByID(ctx, itemIDs)
	if err != nil {
		return nil, err
	}
	items := make([]PokemonUsageItem, 0, len(itRows))
	for _, r := range itRows {
		iid := r.ItemID
		nameZh := fmt.Sprintf("道具#%d", iid)
		var imgURL string
		if it, ok := itemMap[iid]; ok {
			if it.NameZh != "" {
				nameZh = it.NameZh
			}
			imgURL = it.ImageURL
		}
		items = append(items, PokemonUsageItem{
			ID:       &iid,
			NameZh:   nameZh,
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
	moveIDs := make([]int, 0, len(mvRows))
	for _, r := range mvRows {
		if r.MoveID > 0 {
			moveIDs = append(moveIDs, r.MoveID)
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
		mid := r.MoveID
		entry := PokemonUsageMove{
			ID:     &mid,
			NameZh: fmt.Sprintf("招式#%d", mid),
			Rank:   r.Rank,
			Usage:  r.Percentage,
		}
		if m, ok := moveMap[mid]; ok {
			if m.NameZh != "" {
				entry.NameZh = m.NameZh
			}
			entry.Type = derefStr(m.TypeName)
			entry.Category = derefStr(m.Category)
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
	ptPokeIDs := make([]int, 0, len(ptRows))
	ptFormIDs := make([]int, 0, len(ptRows))
	for _, r := range ptRows {
		if r.PartnerPokemonID > 0 {
			ptPokeIDs = append(ptPokeIDs, r.PartnerPokemonID)
		}
		if r.PartnerFormID > 0 {
			ptFormIDs = append(ptFormIDs, r.PartnerFormID)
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
	ptImgMap, err := s.officialImagesMap(ctx, ptFormIDs)
	if err != nil {
		return nil, err
	}

	teammates := make([]PokemonUsageTeammate, 0, len(ptRows))
	for _, r := range ptRows {
		pid := r.PartnerPokemonID
		fid := r.PartnerFormID
		nameZh := fmt.Sprintf("宝可梦#%d", pid)
		if f, ok := ptFormMap[fid]; ok && !f.IsDefault {
			if f.DisplayNameZh != "" {
				nameZh = f.DisplayNameZh
			} else if f.NameZh != "" {
				nameZh = f.NameZh
			}
		} else if p, ok := ptPokeMap[pid]; ok && p.NameZh != "" {
			nameZh = p.NameZh
		}

		var iconURL string
		if img := ptImgMap[fid]; img != nil {
			iconURL = img.URL
		}
		teammates = append(teammates, PokemonUsageTeammate{
			PokemonID: &pid,
			FormID:    &fid,
			NameZh:    nameZh,
			Rank:      r.Rank,
			IconURL:   iconURL,
		})
	}

	// Daily rank history (latest 30 days)
	dailyRows, err := s.store.ListChampionsUsageRankDailyByUsageID(ctx, usage.ID, 30)
	if err != nil {
		return nil, err
	}
	rankHistory, prevRank, rankChange := buildUsageRankHistory(dailyRows)

	updatedAt := utils.FormatShanghaiRFC3339(usage.FetchedAt)

	data := &PokemonUsageData{
		Rank:           usage.Rank,
		PreviousRank:   prevRank,
		RankChange:     rankChange,
		RankHistory:    rankHistory,
		UpdatedAt:      updatedAt,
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
	}
	s.usageCache.Set(cacheKey, data)
	return data, nil
}

// GetPokemonUsageRankHistory returns chronological daily usage rank snapshots for one Pokemon/form.
func (s *Service) GetPokemonUsageRankHistory(ctx context.Context, pokemonID, seasonID int, format string, formID *int, days int) (*PokemonUsageRankHistoryData, error) {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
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

	dailyRows, err := s.store.ListChampionsUsageRankDailyByUsageID(ctx, usage.ID, days)
	if err != nil {
		return nil, err
	}
	history, prevRank, rankChange := buildUsageRankHistory(dailyRows)
	if history == nil {
		history = make([]PokemonUsageRankHistoryPoint, 0)
	}

	updatedAt := utils.FormatShanghaiRFC3339(usage.FetchedAt)

	return &PokemonUsageRankHistoryData{
		CurrentRank:    usage.Rank,
		PreviousRank:   prevRank,
		RankChange:     rankChange,
		SeasonID:       seasonID,
		SeasonCode:     seasonCode,
		RegulationCode: regCode,
		Format:         usage.Format,
		UpdatedAt:      updatedAt,
		History:        history,
	}, nil
}

// buildUsageRankHistory converts DESC-ordered daily rows into ASC chronological history
// and derives previousRank and rankChange (prevRank - latestRank; >0 means rose in rank).
func buildUsageRankHistory(descRows []store.ChampionsUsageRankDailyModel) ([]PokemonUsageRankHistoryPoint, *int, *int) {
	if len(descRows) == 0 {
		return nil, nil, nil
	}
	history := make([]PokemonUsageRankHistoryPoint, len(descRows))
	for i := range descRows {
		r := descRows[len(descRows)-1-i]
		history[i] = PokemonUsageRankHistoryPoint{
			Date: utils.FormatShanghaiDate(r.SnapshotDate),
			Rank: r.Rank,
		}
	}
	var prevRank, rankChange *int
	if len(history) >= 2 {
		prev := history[len(history)-2].Rank
		curr := history[len(history)-1].Rank
		delta := prev - curr
		prevRank = &prev
		rankChange = &delta
	}
	return history, prevRank, rankChange
}
