package datasync

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// ChampionsBackfillPlan describes the minimal incremental catalog updates required before
// persisting an incoming Champions regulation & item snapshot.
type ChampionsBackfillPlan struct {
	SkippedOutsideWindow bool     `json:"skippedOutsideWindow,omitempty"`
	NewRegulations       []string `json:"newRegulations,omitempty"`
	ActiveRegulations    []string `json:"activeRegulations,omitempty"`
	MissingItems         []string `json:"missingItems,omitempty"`
	RefreshPokemonDex    []int    `json:"refreshPokemonDex,omitempty"`
	RefreshPokemonNames  []string `json:"refreshPokemonNames,omitempty"`
	LearnsetDex          []int    `json:"learnsetDex,omitempty"`
	AbilitylessFormIDs   []int    `json:"abilitylessFormIds,omitempty"`
}

// HasWork reports whether any missing items, missing/abilityless forms, or new learnsets need syncing.
func (p *ChampionsBackfillPlan) HasWork() bool {
	if p == nil || p.SkippedOutsideWindow {
		return false
	}
	return len(p.MissingItems) > 0 ||
		len(p.RefreshPokemonDex) > 0 ||
		len(p.RefreshPokemonNames) > 0 ||
		len(p.LearnsetDex) > 0
}

// ChampionsDataGaps reports structural catalog gaps within active Champions regulation pools
// that would impact downstream damage calculation (@fakedplains/smogon-calc) without loading a Goja VM.
type ChampionsDataGaps struct {
	FormsMissingNameEn     []string `json:"formsMissingNameEn,omitempty"`
	FormsMissingAbilities  []string `json:"formsMissingAbilities,omitempty"`
	ItemsMissingNameEn     []string `json:"itemsMissingNameEn,omitempty"`
	AbilitiesMissingNameEn []string `json:"abilitiesMissingNameEn,omitempty"`
}

func (g *ChampionsDataGaps) isEmpty() bool {
	return len(g.FormsMissingNameEn) == 0 &&
		len(g.FormsMissingAbilities) == 0 &&
		len(g.ItemsMissingNameEn) == 0 &&
		len(g.AbilitiesMissingNameEn) == 0
}

// InspectBackfillPlan performs a read-only comparison of upstream Champions regulations/items
// against local catalog tables to compute the minimal set of missing items, missing/ability-less
// forms (e.g. Legends: Z-A Megas gaining abilities in Champions), and new gen=99 learnsets.
func (s *ChampionsSyncService) InspectBackfillPlan(ctx context.Context, req ChampionsSyncRequest) (*ChampionsBackfillPlan, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("champions sync repository and source are required")
	}
	leadDays := req.LeadDays
	if leadDays <= 0 {
		leadDays = DefaultChampionsSyncLeadDays
	}
	now := s.nowFn().In(utils.ShanghaiLocation)
	latestRegEnd, err := s.repo.FindLatestChampionsRegulationEndAt(ctx)
	if err != nil {
		return nil, fmt.Errorf("query latest champions regulation end_at: %w", err)
	}
	if _, regsDue := evaluateSyncWindow(now, latestRegEnd, leadDays, req.IgnoreWindow); !regsDue {
		return &ChampionsBackfillPlan{SkippedOutsideWindow: true}, nil
	}

	existingRegs, err := s.repo.ListAllChampionsRegulations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list existing champions_regulations: %w", err)
	}
	existingRegIDByCode := make(map[string]int, len(existingRegs))
	for _, r := range existingRegs {
		existingRegIDByCode[r.RegulationCode] = r.ID
	}

	regsSnap, err := s.source.FetchRegulations(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch champions regulations: %w", err)
	}
	itemsSnap, err := s.source.FetchItems(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch champions items: %w", err)
	}

	resolver, err := loadChampionsSyncResolver(ctx, s.repo)
	if err != nil {
		return nil, fmt.Errorf("load champions sync resolver: %w", err)
	}

	plan := &ChampionsBackfillPlan{}
	targetRegIDs := make([]int, 0, len(regsSnap.Regulations))
	targetRegs := make([]wiki52poke.ChampionsRegulation, 0, len(regsSnap.Regulations))
	for _, reg := range regsSnap.Regulations {
		id, exists := existingRegIDByCode[reg.RegulationCode]
		if !exists {
			plan.NewRegulations = append(plan.NewRegulations, reg.RegulationCode)
			plan.ActiveRegulations = append(plan.ActiveRegulations, reg.RegulationCode)
			targetRegs = append(targetRegs, reg)
			continue
		}
		if isActiveRegulation(reg.EndAt, now) {
			plan.ActiveRegulations = append(plan.ActiveRegulations, reg.RegulationCode)
			targetRegs = append(targetRegs, reg)
			targetRegIDs = append(targetRegIDs, id)
		}
	}

	existingFormSetByRegID := make(map[int]map[int]bool, len(targetRegIDs))
	if len(targetRegIDs) > 0 {
		existingPoolRows, err := s.repo.ListChampionsRegulationPokemonByRegIDs(ctx, targetRegIDs)
		if err != nil {
			return nil, fmt.Errorf("list existing regulation pokemon: %w", err)
		}
		for _, row := range existingPoolRows {
			if existingFormSetByRegID[row.RegulationID] == nil {
				existingFormSetByRegID[row.RegulationID] = make(map[int]bool)
			}
			existingFormSetByRegID[row.RegulationID][row.FormID] = true
		}
	}

	refreshDexSet := make(map[int]bool)
	refreshNameSet := make(map[string]bool)
	learnsetDexSet := make(map[int]bool)
	formToPokemonID := make(map[int]int)
	checkAbilityFormIDs := make([]int, 0)

	for _, reg := range targetRegs {
		regID, exists := existingRegIDByCode[reg.RegulationCode]
		existingForms := existingFormSetByRegID[regID]
		for _, p := range reg.Pokemon {
			pid := resolver.LookupPokemonID(p.DexNumber, p.NameZh)
			fid := resolver.LookupFormID(pid, p.NameZh, p.FormCode, p.InferredFormType)
			if pid == nil || fid == nil {
				if p.DexNumber != nil && *p.DexNumber > 0 {
					refreshDexSet[*p.DexNumber] = true
					learnsetDexSet[*p.DexNumber] = true
				} else if pid != nil && *pid > 0 {
					refreshDexSet[*pid] = true
					learnsetDexSet[*pid] = true
				} else if name := strings.TrimSpace(p.NameZh); name != "" {
					refreshNameSet[name] = true
				}
				continue
			}
			if _, seen := formToPokemonID[*fid]; !seen {
				formToPokemonID[*fid] = *pid
				checkAbilityFormIDs = append(checkAbilityFormIDs, *fid)
			}
			if !exists || !existingForms[*fid] {
				learnsetDexSet[*pid] = true
			}
		}
	}

	// Check whether any active/newly pooled form still has 0 ability rows or an unresolved ability_id
	// (e.g. Legends: Z-A Mega forms that lacked abilities until entering Champions).
	if len(checkAbilityFormIDs) > 0 {
		abRows, err := s.repo.ListFormAbilitiesByFormIDs(ctx, checkAbilityFormIDs, false)
		if err != nil {
			return nil, fmt.Errorf("list form abilities for backfill check: %w", err)
		}
		hasResolvedAbility := make(map[int]bool, len(checkAbilityFormIDs))
		hasUnresolvedAbility := make(map[int]bool)
		for _, r := range abRows {
			if r.AbilityID != nil && *r.AbilityID > 0 {
				hasResolvedAbility[r.FormID] = true
			} else {
				hasUnresolvedAbility[r.FormID] = true
			}
		}
		for _, fid := range checkAbilityFormIDs {
			if !hasResolvedAbility[fid] || hasUnresolvedAbility[fid] {
				plan.AbilitylessFormIDs = append(plan.AbilitylessFormIDs, fid)
				if pid := formToPokemonID[fid]; pid > 0 {
					refreshDexSet[pid] = true
				}
			}
		}
		sort.Ints(plan.AbilitylessFormIDs)
	}

	missingItemSet := make(map[string]bool)
	for _, it := range itemsSnap.Items {
		if !it.IsBattleItem {
			continue
		}
		if resolver.LookupItemID(it.NameZh) == nil {
			if name := strings.TrimSpace(it.NameZh); name != "" {
				missingItemSet[name] = true
			}
		}
	}

	plan.MissingItems = sortedStringKeys(missingItemSet)
	plan.RefreshPokemonDex = sortedIntKeys(refreshDexSet)
	plan.RefreshPokemonNames = sortedStringKeys(refreshNameSet)
	plan.LearnsetDex = sortedIntKeys(learnsetDexSet)
	return plan, nil
}

// InspectCalcDataGaps checks active Champions regulation pools in DB for missing English names
// or missing form abilities that would break downstream damage calculation.
func (s *ChampionsSyncService) InspectCalcDataGaps(ctx context.Context, regulationCodes []string) (*ChampionsDataGaps, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("champions sync repository is required")
	}
	allRegs, err := s.repo.ListAllChampionsRegulations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list champions regulations: %w", err)
	}
	wantCodes := make(map[string]bool, len(regulationCodes))
	for _, c := range regulationCodes {
		if c = strings.TrimSpace(c); c != "" {
			wantCodes[c] = true
		}
	}
	now := s.nowFn().In(utils.ShanghaiLocation)
	var targetRegIDs []int
	for _, r := range allRegs {
		if len(wantCodes) > 0 {
			if wantCodes[r.RegulationCode] {
				targetRegIDs = append(targetRegIDs, r.ID)
			}
		} else if isActiveRegulation(r.EndAt, now) {
			targetRegIDs = append(targetRegIDs, r.ID)
		}
	}
	if len(targetRegIDs) == 0 {
		return nil, nil
	}

	regPokes, err := s.repo.ListChampionsRegulationPokemonByRegIDs(ctx, targetRegIDs)
	if err != nil {
		return nil, fmt.Errorf("list regulation pokemon for gap check: %w", err)
	}
	regItems, err := s.repo.ListChampionsRegulationItemsByRegIDs(ctx, targetRegIDs)
	if err != nil {
		return nil, fmt.Errorf("list regulation items for gap check: %w", err)
	}
	allForms, err := s.repo.ListAllPokemonFormsForResolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("list forms for gap check: %w", err)
	}
	allItems, err := s.repo.ListAllItemsForResolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("list items for gap check: %w", err)
	}
	allAbilities, err := s.repo.ListAllAbilitiesForResolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("list abilities for gap check: %w", err)
	}

	formByID := make(map[int]store.PokemonFormModel, len(allForms))
	for _, f := range allForms {
		formByID[f.ID] = f
	}
	itemByID := make(map[int]store.ItemModel, len(allItems))
	for _, it := range allItems {
		itemByID[it.ID] = it
	}
	abilityByID := make(map[int]store.AbilityModel, len(allAbilities))
	for _, ab := range allAbilities {
		abilityByID[ab.ID] = ab
	}

	formIDSet := make(map[int]bool, len(regPokes))
	formIDs := make([]int, 0, len(regPokes))
	for _, rp := range regPokes {
		if !formIDSet[rp.FormID] {
			formIDSet[rp.FormID] = true
			formIDs = append(formIDs, rp.FormID)
		}
	}
	formAbs, err := s.repo.ListFormAbilitiesByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, fmt.Errorf("list form abilities for gap check: %w", err)
	}

	formHasAbility := make(map[int]bool, len(formIDs))
	abMissingEn := make(map[string]bool)
	for _, fa := range formAbs {
		formHasAbility[fa.FormID] = true
		if fa.AbilityID == nil || *fa.AbilityID <= 0 {
			if fa.AbilityNameZh != "" {
				abMissingEn[fa.AbilityNameZh+" (unlinked)"] = true
			}
			continue
		}
		if ab, ok := abilityByID[*fa.AbilityID]; ok && strings.TrimSpace(derefStr(ab.NameEn)) == "" {
			abMissingEn[ab.NameZh] = true
		}
	}

	formMissingEn := make(map[string]bool)
	formMissingAb := make(map[string]bool)
	for _, fid := range formIDs {
		f, ok := formByID[fid]
		if !ok {
			continue
		}
		if strings.TrimSpace(derefStr(f.NameEn)) == "" {
			formMissingEn[f.NameZh] = true
		}
		if !formHasAbility[fid] {
			formMissingAb[f.NameZh] = true
		}
	}

	itemMissingEn := make(map[string]bool)
	for _, ri := range regItems {
		if it, ok := itemByID[ri.ItemID]; ok && strings.TrimSpace(derefStr(it.NameEn)) == "" {
			itemMissingEn[it.NameZh] = true
		}
	}

	gaps := &ChampionsDataGaps{
		FormsMissingNameEn:     sortedStringKeys(formMissingEn),
		FormsMissingAbilities:  sortedStringKeys(formMissingAb),
		ItemsMissingNameEn:     sortedStringKeys(itemMissingEn),
		AbilitiesMissingNameEn: sortedStringKeys(abMissingEn),
	}
	if gaps.isEmpty() {
		return nil, nil
	}
	return gaps, nil
}

func sortedStringKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedIntKeys(m map[int]bool) []int {
	if len(m) == 0 {
		return nil
	}
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
