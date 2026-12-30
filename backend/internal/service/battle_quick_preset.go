package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// metaOpponentPoolFetchSize pre-fetches MaxQuickCalcLimit+2 entries once per (season, format)
// so all quick-calc limits (1..16) share a single cached snapshot even after excluding self.
const metaOpponentPoolFetchSize = MaxQuickCalcLimit + 2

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

type resolvedSelfQuickBuild struct {
	PokemonID int
	FormID    int
	NatureID  int
	AbilityID int
	ItemID    int
	SPs       BattleStatsTable
	Moves     []metaMoveMeta
}

type selfUsageNeeds struct {
	nature  bool
	ability bool
	item    bool
	sps     bool
	moves   bool
}

func (n selfUsageNeeds) any() bool {
	return n.nature || n.ability || n.item || n.sps || n.moves
}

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
	if in == nil {
		return spreadToStatsTable(nil)
	}
	valOrZero := func(p *int) *int {
		if p == nil {
			return intPtrVal(0)
		}
		v := *p
		return &v
	}
	return BattleStatsTable{
		HP: valOrZero(in.HP), Atk: valOrZero(in.Atk), Def: valOrZero(in.Def),
		SpA: valOrZero(in.SpA), SpD: valOrZero(in.SpD), Spe: valOrZero(in.Spe),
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

// loadMetaMovesByIDs batch-fetches move metadata and warms nameCache so subsequent
// battle engine assembly does not re-query the moves table on cold cache.
func (s *Service) loadMetaMovesByIDs(ctx context.Context, moveIDs []int) (map[int]metaMoveMeta, error) {
	if len(moveIDs) == 0 {
		return make(map[int]metaMoveMeta), nil
	}
	models, err := s.store.FindMovesByIDs(ctx, moveIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch moves: %v", ErrBattleInternal, err)
	}
	out := make(map[int]metaMoveMeta, len(models))
	for _, m := range models {
		out[m.ID] = metaMoveMeta{
			ID:       m.ID,
			NameZh:   m.NameZh,
			Type:     derefStr(m.TypeName),
			Category: derefStr(m.Category),
		}
		if en := derefStr(m.NameEn); en != "" {
			s.nameCache.Set("move:"+strconv.Itoa(m.ID), battleEntityNames{NameEn: en, NameZh: m.NameZh})
		}
	}
	return out, nil
}

// pickFormAbilityID chooses the first preferred usage ability legal on formID,
// falling back to the form's first current-generation ability (prevents Mega forms
// from inheriting a base form's ability when falling back to default-form usage).
func (s *Service) pickFormAbilityID(ctx context.Context, formID int, preferred []store.ChampionsUsageAbilityModel) (int, error) {
	if formID <= 0 {
		return 0, nil
	}
	formAbs, err := s.store.ListFormAbilitiesByFormIDs(ctx, []int{formID}, true)
	if err != nil {
		return 0, fmt.Errorf("%w: load form abilities: %v", ErrBattleInternal, err)
	}
	valid := make(map[int]bool, len(formAbs))
	var firstLegal int
	for _, fa := range formAbs {
		if fa.AbilityID != nil && *fa.AbilityID > 0 {
			valid[*fa.AbilityID] = true
			if firstLegal == 0 {
				firstLegal = *fa.AbilityID
			}
		}
	}
	for _, ua := range preferred {
		if valid[ua.AbilityID] {
			return ua.AbilityID, nil
		}
	}
	return firstLegal, nil
}

type usageBatchIndex struct {
	topAb     map[int]int
	topIt     map[int]int
	topNat    map[int]int
	topSpread map[int]*store.ChampionsUsageEvSpreadModel
	mvByUsage map[int][]int
	abIDs     []int
	itIDs     []int
	mvIDs     []int
}

func (s *Service) loadUsageSubtablesBatch(ctx context.Context, usageIDs []int) (*usageBatchIndex, error) {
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

	idx := &usageBatchIndex{
		topAb:     make(map[int]int, len(usageIDs)),
		topIt:     make(map[int]int, len(usageIDs)),
		topNat:    make(map[int]int, len(usageIDs)),
		topSpread: make(map[int]*store.ChampionsUsageEvSpreadModel, len(usageIDs)),
		mvByUsage: make(map[int][]int, len(usageIDs)),
		abIDs:     make([]int, 0, len(usageIDs)),
		itIDs:     make([]int, 0, len(usageIDs)),
		mvIDs:     make([]int, 0, len(mvRows)),
	}
	for _, r := range abRows {
		if _, exists := idx.topAb[r.UsagePokemonID]; !exists && r.AbilityID > 0 {
			idx.topAb[r.UsagePokemonID] = r.AbilityID
			idx.abIDs = append(idx.abIDs, r.AbilityID)
		}
	}
	for _, r := range itRows {
		if _, exists := idx.topIt[r.UsagePokemonID]; !exists && r.ItemID > 0 {
			idx.topIt[r.UsagePokemonID] = r.ItemID
			idx.itIDs = append(idx.itIDs, r.ItemID)
		}
	}
	for _, r := range natRows {
		if _, exists := idx.topNat[r.UsagePokemonID]; !exists && r.NatureID > 0 {
			idx.topNat[r.UsagePokemonID] = r.NatureID
		}
	}
	for i := range spRows {
		r := spRows[i]
		if _, exists := idx.topSpread[r.UsagePokemonID]; !exists {
			cp := r
			idx.topSpread[r.UsagePokemonID] = &cp
		}
	}
	for _, r := range mvRows {
		if r.MoveID > 0 {
			idx.mvByUsage[r.UsagePokemonID] = append(idx.mvByUsage[r.UsagePokemonID], r.MoveID)
			idx.mvIDs = append(idx.mvIDs, r.MoveID)
		}
	}
	return idx, nil
}

// loadMetaOpponents fetches and caches the top Champions opponents per (seasonID, format)
// using batch IN queries, warming nameCache along the way to avoid duplicate DB lookups.
func (s *Service) loadMetaOpponents(ctx context.Context, seasonID int, format string) ([]metaOpponentPreset, error) {
	cacheKey := fmt.Sprintf("meta:%d:%s", seasonID, format)
	if cached, ok := s.metaOpponentsCache.Get(cacheKey); ok {
		return cached, nil
	}

	topRows, err := s.store.ListChampionsUsagePokemonTop(ctx, seasonID, format, metaOpponentPoolFetchSize)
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

	idx, err := s.loadUsageSubtablesBatch(ctx, usageIDs)
	if err != nil {
		return nil, err
	}

	pokeMap, err := s.pokemonMapByID(ctx, pokeIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch pokemon map: %v", ErrBattleInternal, err)
	}
	formRows, err := s.store.FindFormsByIDs(ctx, formIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch forms: %v", ErrBattleInternal, err)
	}
	formMap := make(map[int]store.PokemonFormModel, len(formRows))
	for _, f := range formRows {
		formMap[f.ID] = f
		species := pokeMap[f.PokemonID]
		pair := battleEntityNames{
			NameEn: firstNonEmpty(derefStr(f.NameEn), species.NameEn),
			NameZh: formDisplayNameZh(derefStr(f.DisplayNameZh), f.NameZh, f.IsDefault != 0, species.NameZh),
		}
		if pair.NameEn != "" {
			s.nameCache.Set("form:"+strconv.Itoa(f.ID), pair)
			if f.IsDefault != 0 {
				s.nameCache.Set("pokedef:"+strconv.Itoa(f.PokemonID), pair)
			}
		}
	}

	imgMap, err := s.officialImagesMap(ctx, formIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch official images: %v", ErrBattleInternal, err)
	}
	abModels, err := s.store.FindAbilitiesByIDs(ctx, idx.abIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch abilities: %v", ErrBattleInternal, err)
	}
	abNameMap := make(map[int]string, len(abModels))
	for _, a := range abModels {
		abNameMap[a.ID] = a.NameZh
		if en := derefStr(a.NameEn); en != "" {
			s.nameCache.Set("ability:"+strconv.Itoa(a.ID), battleEntityNames{NameEn: en, NameZh: a.NameZh})
		}
	}
	itModels, err := s.store.FindItemsByIDs(ctx, idx.itIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch items: %v", ErrBattleInternal, err)
	}
	itNameMap := make(map[int]string, len(itModels))
	for _, it := range itModels {
		itNameMap[it.ID] = it.NameZh
		if en := derefStr(it.NameEn); en != "" {
			s.nameCache.Set("item:"+strconv.Itoa(it.ID), battleEntityNames{NameEn: en, NameZh: it.NameZh})
		}
	}
	mvMetaMap, err := s.loadMetaMovesByIDs(ctx, idx.mvIDs)
	if err != nil {
		return nil, err
	}

	presets := make([]metaOpponentPreset, 0, len(topRows))
	for _, row := range topRows {
		speciesName := pokeMap[row.PokemonID].NameZh
		var nameZh string
		if f, ok := formMap[row.FormID]; ok {
			nameZh = formDisplayNameZh(derefStr(f.DisplayNameZh), f.NameZh, f.IsDefault != 0, speciesName)
		} else {
			nameZh = speciesName
		}
		if nameZh == "" {
			nameZh = fmt.Sprintf("宝可梦#%d", row.PokemonID)
		}

		var imageURL string
		if img := imgMap[row.FormID]; img != nil {
			imageURL = img.URL
		}
		natID := idx.topNat[row.ID]
		if natID == 0 {
			natID = 13 // Serious
		}
		aid, iid := idx.topAb[row.ID], idx.topIt[row.ID]

		usageMoves := idx.mvByUsage[row.ID]
		metas := make([]metaMoveMeta, 0, len(usageMoves))
		for _, mid := range usageMoves {
			if mm, ok := mvMetaMap[mid]; ok {
				metas = append(metas, mm)
			}
		}

		hasUsage := aid > 0 || iid > 0 || idx.topNat[row.ID] > 0 || idx.topSpread[row.ID] != nil || len(metas) > 0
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
			ItemName:    itNameMap[iid],
			SPs:         spreadToStatsTable(idx.topSpread[row.ID]),
			Moves:       pickDamagingMetaMoves(metas, MaxQuickSelfMoves),
		})
	}

	s.metaOpponentsCache.Set(cacheKey, presets)
	return presets, nil
}

func (s *Service) resolveSelfTargetForm(ctx context.Context, pokemonID, formID int) (*store.PokemonFormModel, int, error) {
	if formID > 0 {
		forms, err := s.store.FindFormsByIDs(ctx, []int{formID})
		if err != nil {
			return nil, formID, fmt.Errorf("%w: find self form: %v", ErrBattleInternal, err)
		}
		if len(forms) > 0 {
			f := forms[0]
			return &f, formID, nil
		}
		return nil, formID, nil
	}

	defForms, err := s.store.FindDefaultFormsByPokemonIDs(ctx, []int{pokemonID})
	if err != nil {
		return nil, 0, fmt.Errorf("%w: find self default form: %v", ErrBattleInternal, err)
	}
	if len(defForms) > 0 {
		f := defForms[0]
		return &f, f.ID, nil
	}
	return nil, 0, nil
}

func (s *Service) loadSelfUsageDefaults(
	ctx context.Context,
	req QuickDamageRequest,
	targetForm *store.PokemonFormModel,
	build *resolvedSelfQuickBuild,
	needs selfUsageNeeds,
) error {
	var fidPtr *int
	if build.FormID > 0 {
		fidPtr = &build.FormID
	}
	usageRow, err := s.store.FindChampionsUsagePokemon(ctx, req.SeasonID, req.Format, build.PokemonID, fidPtr)
	if err != nil {
		return fmt.Errorf("%w: find self usage: %v", ErrBattleInternal, err)
	}

	usedFallback := false
	if usageRow == nil && build.FormID > 0 {
		// Fallback to species' default form usage when an alternate/Mega form has no standalone entry.
		defForms, dErr := s.store.FindDefaultFormsByPokemonIDs(ctx, []int{build.PokemonID})
		if dErr != nil {
			return fmt.Errorf("%w: find self default form for usage fallback: %v", ErrBattleInternal, dErr)
		}
		if len(defForms) > 0 && defForms[0].ID != build.FormID {
			dfID := defForms[0].ID
			usageRow, err = s.store.FindChampionsUsagePokemon(ctx, req.SeasonID, req.Format, build.PokemonID, &dfID)
			if err != nil {
				return fmt.Errorf("%w: find self fallback usage: %v", ErrBattleInternal, err)
			}
			usedFallback = usageRow != nil
		}
	}

	if needs.item && targetForm != nil && targetForm.RequiredItemID != nil && *targetForm.RequiredItemID > 0 {
		build.ItemID = *targetForm.RequiredItemID
		needs.item = false
	}

	if usageRow == nil {
		if needs.ability {
			abID, aErr := s.pickFormAbilityID(ctx, build.FormID, nil)
			if aErr != nil {
				return aErr
			}
			build.AbilityID = abID
		}
		return nil
	}

	uid := []int{usageRow.ID}
	if needs.nature {
		nRows, nErr := s.store.ListChampionsUsageNaturesByUsageIDs(ctx, uid)
		if nErr != nil {
			return fmt.Errorf("%w: load self usage nature: %v", ErrBattleInternal, nErr)
		}
		if len(nRows) > 0 && nRows[0].NatureID > 0 {
			build.NatureID = nRows[0].NatureID
		}
	}
	if needs.sps {
		spRows, spErr := s.store.ListChampionsUsageEvSpreadsByUsageIDs(ctx, uid)
		if spErr != nil {
			return fmt.Errorf("%w: load self usage spread: %v", ErrBattleInternal, spErr)
		}
		if len(spRows) > 0 {
			build.SPs = spreadToStatsTable(&spRows[0])
		}
	}
	if needs.item {
		itRows, itErr := s.store.ListChampionsUsageItemsByUsageIDs(ctx, uid)
		if itErr != nil {
			return fmt.Errorf("%w: load self usage item: %v", ErrBattleInternal, itErr)
		}
		if len(itRows) > 0 && itRows[0].ItemID > 0 {
			build.ItemID = itRows[0].ItemID
		}
	}
	if needs.ability {
		abRows, abErr := s.store.ListChampionsUsageAbilitiesByUsageIDs(ctx, uid)
		if abErr != nil {
			return fmt.Errorf("%w: load self usage ability: %v", ErrBattleInternal, abErr)
		}
		if usedFallback {
			abID, pErr := s.pickFormAbilityID(ctx, build.FormID, abRows)
			if pErr != nil {
				return pErr
			}
			build.AbilityID = abID
		} else if len(abRows) > 0 && abRows[0].AbilityID > 0 {
			build.AbilityID = abRows[0].AbilityID
		}
	}
	if needs.moves {
		mvRows, mvErr := s.store.ListChampionsUsageMovesByUsageIDs(ctx, uid)
		if mvErr != nil {
			return fmt.Errorf("%w: load self usage moves: %v", ErrBattleInternal, mvErr)
		}
		mvIDs := make([]int, 0, len(mvRows))
		for _, r := range mvRows {
			if r.MoveID > 0 {
				mvIDs = append(mvIDs, r.MoveID)
			}
		}
		mvMap, mErr := s.loadMetaMovesByIDs(ctx, mvIDs)
		if mErr != nil {
			return mErr
		}
		ordered := make([]metaMoveMeta, 0, len(mvIDs))
		for _, mid := range mvIDs {
			if mm, ok := mvMap[mid]; ok {
				ordered = append(ordered, mm)
			}
		}
		build.Moves = pickDamagingMetaMoves(ordered, MaxQuickSelfMoves)
	}
	return nil
}

func (s *Service) applySelfQuickOverrides(ctx context.Context, mode string, ov *QuickDamageSelfOverrides, build *resolvedSelfQuickBuild) error {
	if ov == nil {
		return nil
	}
	if ov.NatureID != nil && *ov.NatureID > 0 {
		build.NatureID = *ov.NatureID
	}
	if ov.AbilityID != nil {
		aid, _ := ov.AbilityID.Int()
		build.AbilityID = aid
	}
	if ov.ItemID != nil {
		iid, _ := ov.ItemID.Int()
		build.ItemID = iid
	}
	if ov.SPs != nil {
		build.SPs = normalizeSPsTable(ov.SPs)
	}
	if mode != "atk" || ov.MoveIDs == nil || len(*ov.MoveIDs) == 0 {
		return nil
	}

	overrideIDs := make([]int, 0, len(*ov.MoveIDs))
	for _, rawID := range *ov.MoveIDs {
		if mid, ok := rawID.Int(); ok {
			overrideIDs = append(overrideIDs, mid)
		}
	}
	mvMap, err := s.loadMetaMovesByIDs(ctx, overrideIDs)
	if err != nil {
		return err
	}
	ordered := make([]metaMoveMeta, 0, len(overrideIDs))
	for _, mid := range overrideIDs {
		mm, ok := mvMap[mid]
		if !ok {
			return fmt.Errorf("未找到招式（id=%d）", mid)
		}
		ordered = append(ordered, mm)
	}
	build.Moves = ordered
	return nil
}

func (s *Service) buildSelfQuickBuild(ctx context.Context, req QuickDamageRequest, pokemonID, formID int) (*resolvedSelfQuickBuild, error) {
	targetForm, effectiveFormID, err := s.resolveSelfTargetForm(ctx, pokemonID, formID)
	if err != nil {
		return nil, err
	}

	build := &resolvedSelfQuickBuild{
		PokemonID: pokemonID,
		FormID:    effectiveFormID,
		NatureID:  13,
		SPs:       spreadToStatsTable(nil),
	}

	needs := selfUsageNeeds{
		nature:  req.Self == nil || req.Self.NatureID == nil,
		ability: req.Self == nil || req.Self.AbilityID == nil,
		item:    req.Self == nil || req.Self.ItemID == nil,
		sps:     req.Self == nil || req.Self.SPs == nil,
		moves:   req.Mode == "atk" && (req.Self == nil || req.Self.MoveIDs == nil || len(*req.Self.MoveIDs) == 0),
	}
	if needs.any() {
		if err := s.loadSelfUsageDefaults(ctx, req, targetForm, build, needs); err != nil {
			return nil, err
		}
	}
	if err := s.applySelfQuickOverrides(ctx, req.Mode, req.Self, build); err != nil {
		return nil, err
	}
	return build, nil
}
