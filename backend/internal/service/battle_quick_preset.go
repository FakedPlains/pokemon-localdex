package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// metaOpponentPoolFetchSize pre-fetches MaxQuickCalcLimit+2 entries once per (season, format)
// so all quick-calc limits (1..16) share a single cached snapshot even after excluding self.
const metaOpponentPoolFetchSize = MaxQuickCalcLimit + 2

// metaOpponentsFlightTimeout bounds a singleflight DB fetch so an upstream leader's
// request cancellation does not abort waiting peers while preventing hung queries.
const metaOpponentsFlightTimeout = 15 * time.Second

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
	SPs         StatBlock
	Moves       []metaMoveMeta
}

type resolvedSelfQuickBuild struct {
	PokemonID int
	FormID    int
	NatureID  int
	AbilityID int
	ItemID    int
	SPs       StatBlock
	Moves     []metaMoveMeta
}

type selfQuickDefaultSnapshot struct {
	NatureID  int
	AbilityID int
	ItemID    int
	SPs       StatBlock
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

func spreadToStatBlock(sp *store.ChampionsUsageEvSpreadModel) StatBlock {
	if sp == nil {
		return StatBlock{}
	}
	return StatBlock{
		HP: sp.HP, Atk: sp.Atk, Def: sp.Def,
		SpA: sp.SpA, SpD: sp.SpD, Spe: sp.Spe,
	}
}

func statBlockToTable(sb StatBlock) *BattleStatsTable {
	return &BattleStatsTable{
		HP: intPtrVal(sb.HP), Atk: intPtrVal(sb.Atk), Def: intPtrVal(sb.Def),
		SpA: intPtrVal(sb.SpA), SpD: intPtrVal(sb.SpD), Spe: intPtrVal(sb.Spe),
	}
}

func normalizeSPsBlock(in *BattleStatsTable) StatBlock {
	if in == nil {
		return StatBlock{}
	}
	valOrZero := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}
	return StatBlock{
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

// loadMetaMovesByIDs serves static move metadata from moveMetaCache and only queries DB
// for missed IDs, warming both moveMetaCache and nameCache in a single pass.
func (s *Service) loadMetaMovesByIDs(ctx context.Context, moveIDs []int) (map[int]metaMoveMeta, error) {
	if len(moveIDs) == 0 {
		return make(map[int]metaMoveMeta), nil
	}
	out := make(map[int]metaMoveMeta, len(moveIDs))
	var misses []int
	seenMiss := make(map[int]struct{})
	for _, id := range moveIDs {
		if id <= 0 {
			continue
		}
		if _, done := out[id]; done {
			continue
		}
		if cached, ok := s.moveMetaCache.Get("move:" + strconv.Itoa(id)); ok {
			out[id] = cached
			continue
		}
		if _, dup := seenMiss[id]; !dup {
			seenMiss[id] = struct{}{}
			misses = append(misses, id)
		}
	}
	if len(misses) == 0 {
		return out, nil
	}

	models, err := s.store.FindMovesByIDs(ctx, misses)
	if err != nil {
		return nil, fmt.Errorf("%w: batch moves: %v", ErrBattleInternal, err)
	}
	for _, m := range models {
		meta := metaMoveMeta{
			ID:       m.ID,
			NameZh:   m.NameZh,
			Type:     derefStr(m.TypeName),
			Category: derefStr(m.Category),
		}
		out[m.ID] = meta
		s.moveMetaCache.Set("move:"+strconv.Itoa(m.ID), meta)
		if en := derefStr(m.NameEn); en != "" {
			s.nameCache.Set("move:"+strconv.Itoa(m.ID), battleEntityNames{NameEn: en, NameZh: m.NameZh})
		}
	}
	return out, nil
}

// pickFormAbilityID chooses the first preferred usage ability legal on formID in Champions
// (preferring gen=99 Champions ability overrides over mainline snapshots), falling back to the
// form's first effective ability (prevents Mega forms from inheriting a base form's ability).
func (s *Service) pickFormAbilityID(ctx context.Context, formID int, preferred []store.ChampionsUsageAbilityModel) (int, error) {
	if formID <= 0 {
		return 0, nil
	}
	formAbs, err := s.store.ListChampionsFormAbilitiesByFormIDs(ctx, []int{formID})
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
	}
	seenAb := make(map[int]struct{}, len(usageIDs))
	seenIt := make(map[int]struct{}, len(usageIDs))
	seenMv := make(map[int]struct{}, len(usageIDs)*4)

	for _, r := range abRows {
		if _, exists := idx.topAb[r.UsagePokemonID]; !exists && r.AbilityID > 0 {
			idx.topAb[r.UsagePokemonID] = r.AbilityID
			if _, dup := seenAb[r.AbilityID]; !dup {
				seenAb[r.AbilityID] = struct{}{}
				idx.abIDs = append(idx.abIDs, r.AbilityID)
			}
		}
	}
	for _, r := range itRows {
		if _, exists := idx.topIt[r.UsagePokemonID]; !exists && r.ItemID > 0 {
			idx.topIt[r.UsagePokemonID] = r.ItemID
			if _, dup := seenIt[r.ItemID]; !dup {
				seenIt[r.ItemID] = struct{}{}
				idx.itIDs = append(idx.itIDs, r.ItemID)
			}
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
			if _, dup := seenMv[r.MoveID]; !dup {
				seenMv[r.MoveID] = struct{}{}
				idx.mvIDs = append(idx.mvIDs, r.MoveID)
			}
		}
	}
	return idx, nil
}

// loadMetaOpponents fetches and caches the top Champions opponents per (seasonID, format)
// behind a singleflight group to prevent cold-cache thundering herds.
// Returned slice is treated as immutable by callers (SPs is value-typed StatBlock).
func (s *Service) loadMetaOpponents(ctx context.Context, seasonID int, format string) ([]metaOpponentPreset, error) {
	cacheKey := fmt.Sprintf("meta:%d:%s", seasonID, format)
	if cached, ok := s.metaOpponentsCache.Get(cacheKey); ok {
		return cached, nil
	}

	ch := s.metaOpponentsGroup.DoChan(cacheKey, func() (any, error) {
		if cached, ok := s.metaOpponentsCache.Get(cacheKey); ok {
			return cached, nil
		}
		flightCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), metaOpponentsFlightTimeout)
		defer cancel()
		return s.fetchMetaOpponentsUncached(flightCtx, cacheKey, seasonID, format)
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		presets, _ := res.Val.([]metaOpponentPreset)
		return presets, nil
	}
}

func (s *Service) fetchMetaOpponentsUncached(ctx context.Context, cacheKey string, seasonID int, format string) ([]metaOpponentPreset, error) {
	topRows, err := s.store.ListChampionsUsagePokemonTop(ctx, seasonID, format, metaOpponentPoolFetchSize)
	if err != nil {
		return nil, fmt.Errorf("%w: list top usage pokemon: %v", ErrBattleInternal, err)
	}
	if len(topRows) == 0 {
		empty := make([]metaOpponentPreset, 0)
		if s.isKnownChampionsSeason(ctx, seasonID) {
			s.metaOpponentsCache.Set(cacheKey, empty)
		}
		return empty, nil
	}

	usageIDs := make([]int, 0, len(topRows))
	formIDs := make([]int, 0, len(topRows))
	pokeIDs := make([]int, 0, len(topRows))
	seenForm := make(map[int]struct{}, len(topRows))
	seenPoke := make(map[int]struct{}, len(topRows))
	for _, r := range topRows {
		usageIDs = append(usageIDs, r.ID)
		if r.FormID > 0 {
			if _, dup := seenForm[r.FormID]; !dup {
				seenForm[r.FormID] = struct{}{}
				formIDs = append(formIDs, r.FormID)
			}
		}
		if r.PokemonID > 0 {
			if _, dup := seenPoke[r.PokemonID]; !dup {
				seenPoke[r.PokemonID] = struct{}{}
				pokeIDs = append(pokeIDs, r.PokemonID)
			}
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
			PokemonID: f.PokemonID,
			NameEn:    firstNonEmpty(derefStr(f.NameEn), species.NameEn),
			NameZh:    formDisplayNameZh(derefStr(f.DisplayNameZh), f.NameZh, f.IsDefault != 0, species.NameZh),
		}
		if pair.NameEn != "" {
			s.nameCache.Set("form:"+strconv.Itoa(f.ID), pair)
			reqItemID := 0
			if f.RequiredItemID != nil {
				reqItemID = *f.RequiredItemID
			}
			meta := battleFormMeta{
				ID:             f.ID,
				PokemonID:      f.PokemonID,
				NameEn:         pair.NameEn,
				NameZh:         pair.NameZh,
				IsDefault:      f.IsDefault != 0,
				RequiredItemID: reqItemID,
			}
			s.formMetaCache.Set("form:"+strconv.Itoa(f.ID), meta)
			if f.IsDefault != 0 {
				s.nameCache.Set("pokedef:"+strconv.Itoa(f.PokemonID), pair)
				s.formMetaCache.Set("formdef:"+strconv.Itoa(f.PokemonID), meta)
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
			SPs:         spreadToStatBlock(idx.topSpread[row.ID]),
			Moves:       pickDamagingMetaMoves(metas, MaxQuickSelfMoves),
		})
	}

	s.metaOpponentsCache.Set(cacheKey, presets)
	return presets, nil
}

// resolveSelfTargetForm resolves and caches the target form metadata, strictly validating
// both existence and formId -> pokemonId ownership so invalid IDs fail fast.
func (s *Service) resolveSelfTargetForm(ctx context.Context, pokemonID, formID int) (*battleFormMeta, error) {
	if formID > 0 {
		key := "form:" + strconv.Itoa(formID)
		if cached, ok := s.formMetaCache.Get(key); ok {
			if cached.PokemonID != pokemonID {
				return nil, fmt.Errorf("形态（formId=%d）不属于宝可梦（pokemonId=%d）", formID, pokemonID)
			}
			cp := cached
			return &cp, nil
		}
		forms, err := s.store.FindFormsByIDs(ctx, []int{formID})
		if err != nil {
			return nil, fmt.Errorf("%w: find self form: %v", ErrBattleInternal, err)
		}
		if len(forms) == 0 {
			return nil, fmt.Errorf("未找到形态（formId=%d）", formID)
		}
		f := forms[0]
		if f.PokemonID != pokemonID {
			return nil, fmt.Errorf("形态（formId=%d）不属于宝可梦（pokemonId=%d）", formID, pokemonID)
		}
		meta, err := s.cacheFormMeta(ctx, f)
		if err != nil {
			return nil, err
		}
		return &meta, nil
	}

	defKey := "formdef:" + strconv.Itoa(pokemonID)
	if cached, ok := s.formMetaCache.Get(defKey); ok {
		cp := cached
		return &cp, nil
	}
	defForms, err := s.store.FindDefaultFormsByPokemonIDs(ctx, []int{pokemonID})
	if err != nil {
		return nil, fmt.Errorf("%w: find self default form: %v", ErrBattleInternal, err)
	}
	if len(defForms) == 0 {
		return nil, fmt.Errorf("未找到宝可梦（pokemonId=%d）", pokemonID)
	}
	meta, err := s.cacheFormMeta(ctx, defForms[0])
	if err != nil {
		return nil, err
	}
	return &meta, nil
}

func (s *Service) cacheFormMeta(ctx context.Context, f store.PokemonFormModel) (battleFormMeta, error) {
	var species pokemonBasicRow
	if derefStr(f.NameEn) == "" || f.IsDefault != 0 {
		pokeMap, err := s.pokemonMapByID(ctx, []int{f.PokemonID})
		if err != nil {
			return battleFormMeta{}, fmt.Errorf("%w: resolve form species: %v", ErrBattleInternal, err)
		}
		species = pokeMap[f.PokemonID]
	}
	reqItemID := 0
	if f.RequiredItemID != nil {
		reqItemID = *f.RequiredItemID
	}
	meta := battleFormMeta{
		ID:             f.ID,
		PokemonID:      f.PokemonID,
		NameEn:         firstNonEmpty(derefStr(f.NameEn), species.NameEn),
		NameZh:         formDisplayNameZh(derefStr(f.DisplayNameZh), f.NameZh, f.IsDefault != 0, species.NameZh),
		IsDefault:      f.IsDefault != 0,
		RequiredItemID: reqItemID,
	}
	s.formMetaCache.Set("form:"+strconv.Itoa(f.ID), meta)
	if f.IsDefault != 0 {
		s.formMetaCache.Set("formdef:"+strconv.Itoa(f.PokemonID), meta)
	}
	if meta.NameEn != "" {
		pair := battleEntityNames{PokemonID: f.PokemonID, NameEn: meta.NameEn, NameZh: meta.NameZh}
		s.nameCache.Set("form:"+strconv.Itoa(f.ID), pair)
		if f.IsDefault != 0 {
			s.nameCache.Set("pokedef:"+strconv.Itoa(f.PokemonID), pair)
		}
	}
	return meta, nil
}

// loadSelfQuickDefaultSnapshot fetches and caches the mainstream default quick-calc build
// for (season, format, pokemonId, formId) so repeated SP/nature/item/move tweaks hit 0 DB queries.
func (s *Service) loadSelfQuickDefaultSnapshot(
	ctx context.Context,
	seasonID int,
	format string,
	targetForm *battleFormMeta,
) (selfQuickDefaultSnapshot, error) {
	cacheKey := fmt.Sprintf("self:%d:%s:%d:%d", seasonID, format, targetForm.PokemonID, targetForm.ID)
	if cached, ok := s.selfQuickDefaultCache.Get(cacheKey); ok {
		return cached, nil
	}

	snap := selfQuickDefaultSnapshot{NatureID: 13}
	fid := targetForm.ID
	usageRow, err := s.store.FindChampionsUsagePokemon(ctx, seasonID, format, targetForm.PokemonID, &fid)
	if err != nil {
		return snap, fmt.Errorf("%w: find self usage: %v", ErrBattleInternal, err)
	}

	usedFallback := false
	if usageRow == nil && !targetForm.IsDefault {
		// Fallback to species' default form usage when an alternate/Mega form has no standalone entry.
		defForms, dErr := s.store.FindDefaultFormsByPokemonIDs(ctx, []int{targetForm.PokemonID})
		if dErr != nil {
			return snap, fmt.Errorf("%w: find self default form for usage fallback: %v", ErrBattleInternal, dErr)
		}
		if len(defForms) > 0 && defForms[0].ID != targetForm.ID {
			dfID := defForms[0].ID
			usageRow, err = s.store.FindChampionsUsagePokemon(ctx, seasonID, format, targetForm.PokemonID, &dfID)
			if err != nil {
				return snap, fmt.Errorf("%w: find self fallback usage: %v", ErrBattleInternal, err)
			}
			usedFallback = usageRow != nil
		}
	}

	if targetForm.RequiredItemID > 0 {
		snap.ItemID = targetForm.RequiredItemID
	}

	if usageRow == nil {
		abID, aErr := s.pickFormAbilityID(ctx, targetForm.ID, nil)
		if aErr != nil {
			return snap, aErr
		}
		snap.AbilityID = abID
		s.selfQuickDefaultCache.Set(cacheKey, snap)
		return snap, nil
	}

	uid := []int{usageRow.ID}
	nRows, err := s.store.ListChampionsUsageNaturesByUsageIDs(ctx, uid)
	if err != nil {
		return snap, fmt.Errorf("%w: load self usage nature: %v", ErrBattleInternal, err)
	}
	if len(nRows) > 0 && nRows[0].NatureID > 0 {
		snap.NatureID = nRows[0].NatureID
	}

	spRows, err := s.store.ListChampionsUsageEvSpreadsByUsageIDs(ctx, uid)
	if err != nil {
		return snap, fmt.Errorf("%w: load self usage spread: %v", ErrBattleInternal, err)
	}
	if len(spRows) > 0 {
		snap.SPs = spreadToStatBlock(&spRows[0])
	}

	if snap.ItemID == 0 {
		itRows, itErr := s.store.ListChampionsUsageItemsByUsageIDs(ctx, uid)
		if itErr != nil {
			return snap, fmt.Errorf("%w: load self usage item: %v", ErrBattleInternal, itErr)
		}
		if len(itRows) > 0 && itRows[0].ItemID > 0 {
			snap.ItemID = itRows[0].ItemID
		}
	}

	abRows, err := s.store.ListChampionsUsageAbilitiesByUsageIDs(ctx, uid)
	if err != nil {
		return snap, fmt.Errorf("%w: load self usage ability: %v", ErrBattleInternal, err)
	}
	if usedFallback {
		abID, pErr := s.pickFormAbilityID(ctx, targetForm.ID, abRows)
		if pErr != nil {
			return snap, pErr
		}
		snap.AbilityID = abID
	} else if len(abRows) > 0 && abRows[0].AbilityID > 0 {
		snap.AbilityID = abRows[0].AbilityID
	}

	mvRows, err := s.store.ListChampionsUsageMovesByUsageIDs(ctx, uid)
	if err != nil {
		return snap, fmt.Errorf("%w: load self usage moves: %v", ErrBattleInternal, err)
	}
	mvIDs := make([]int, 0, len(mvRows))
	for _, r := range mvRows {
		if r.MoveID > 0 {
			mvIDs = append(mvIDs, r.MoveID)
		}
	}
	mvMap, err := s.loadMetaMovesByIDs(ctx, mvIDs)
	if err != nil {
		return snap, err
	}
	ordered := make([]metaMoveMeta, 0, len(mvIDs))
	for _, mid := range mvIDs {
		if mm, ok := mvMap[mid]; ok {
			ordered = append(ordered, mm)
		}
	}
	snap.Moves = pickDamagingMetaMoves(ordered, MaxQuickSelfMoves)

	s.selfQuickDefaultCache.Set(cacheKey, snap)
	return snap, nil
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
		build.SPs = normalizeSPsBlock(ov.SPs)
	}
	if mode != "atk" || ov.MoveIDs == nil {
		return nil
	}
	// Explicit empty slice `moveIds: []` clears moves rather than falling back to usage defaults,
	// matching the pointer-override semantics of `abilityId: ""` and `itemId: ""`.
	if len(*ov.MoveIDs) == 0 {
		build.Moves = nil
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
	targetForm, err := s.resolveSelfTargetForm(ctx, pokemonID, formID)
	if err != nil {
		return nil, err
	}

	build := &resolvedSelfQuickBuild{
		PokemonID: pokemonID,
		FormID:    targetForm.ID,
		NatureID:  13,
	}

	needs := selfUsageNeeds{
		nature:  req.Self == nil || req.Self.NatureID == nil,
		ability: req.Self == nil || req.Self.AbilityID == nil,
		item:    req.Self == nil || req.Self.ItemID == nil,
		sps:     req.Self == nil || req.Self.SPs == nil,
		moves:   req.Mode == "atk" && (req.Self == nil || req.Self.MoveIDs == nil),
	}
	if needs.any() {
		snap, sErr := s.loadSelfQuickDefaultSnapshot(ctx, req.SeasonID, req.Format, targetForm)
		if sErr != nil {
			return nil, sErr
		}
		if needs.nature {
			build.NatureID = snap.NatureID
		}
		if needs.ability {
			build.AbilityID = snap.AbilityID
		}
		if needs.item {
			build.ItemID = snap.ItemID
		}
		if needs.sps {
			build.SPs = snap.SPs
		}
		if needs.moves && len(snap.Moves) > 0 {
			build.Moves = append([]metaMoveMeta(nil), snap.Moves...)
		}
	}
	if err := s.applySelfQuickOverrides(ctx, req.Mode, req.Self, build); err != nil {
		return nil, err
	}
	return build, nil
}
