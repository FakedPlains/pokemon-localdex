package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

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

// loadMetaMovesByIDs batch-fetches move metadata used by quick-calc opponent and self move lists.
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

// loadMetaOpponents fetches and caches the top-ranked Champions opponents with their
// TOP 1 mainstream ability/item/nature/spread and TOP 4 damaging moves using batch IN queries.
func (s *Service) loadMetaOpponents(ctx context.Context, seasonID int, format string, fetchLimit int) ([]metaOpponentPreset, error) {
	cacheKey := fmt.Sprintf("meta:%d:%s:%d", seasonID, format, fetchLimit)
	if cached, ok := s.metaOpponentsCache.Get(cacheKey); ok {
		return cached, nil
	}

	topRows, err := s.store.ListChampionsUsagePokemonTop(ctx, seasonID, format, fetchLimit)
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

	topAb := make(map[int]int, len(usageIDs))
	abIDs := make([]int, 0, len(usageIDs))
	for _, r := range abRows {
		if _, exists := topAb[r.UsagePokemonID]; !exists && r.AbilityID > 0 {
			topAb[r.UsagePokemonID] = r.AbilityID
			abIDs = append(abIDs, r.AbilityID)
		}
	}
	topIt := make(map[int]int, len(usageIDs))
	itIDs := make([]int, 0, len(usageIDs))
	for _, r := range itRows {
		if _, exists := topIt[r.UsagePokemonID]; !exists && r.ItemID > 0 {
			topIt[r.UsagePokemonID] = r.ItemID
			itIDs = append(itIDs, r.ItemID)
		}
	}
	topNat := make(map[int]int, len(usageIDs))
	for _, r := range natRows {
		if _, exists := topNat[r.UsagePokemonID]; !exists && r.NatureID > 0 {
			topNat[r.UsagePokemonID] = r.NatureID
		}
	}
	topSpread := make(map[int]*store.ChampionsUsageEvSpreadModel, len(usageIDs))
	for i := range spRows {
		r := spRows[i]
		if _, exists := topSpread[r.UsagePokemonID]; !exists {
			cp := r
			topSpread[r.UsagePokemonID] = &cp
		}
	}
	mvByUsage := make(map[int][]int, len(usageIDs))
	mvIDs := make([]int, 0, len(mvRows))
	for _, r := range mvRows {
		if r.MoveID > 0 {
			mvByUsage[r.UsagePokemonID] = append(mvByUsage[r.UsagePokemonID], r.MoveID)
			mvIDs = append(mvIDs, r.MoveID)
		}
	}

	pokeMap, err := s.pokemonMapByID(ctx, pokeIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch pokemon map: %v", ErrBattleInternal, err)
	}
	formMap, err := s.formMapByID(ctx, formIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch form map: %v", ErrBattleInternal, err)
	}
	imgMap, err := s.officialImagesMap(ctx, formIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch official images: %v", ErrBattleInternal, err)
	}
	abModels, err := s.store.FindAbilitiesByIDs(ctx, abIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch abilities: %v", ErrBattleInternal, err)
	}
	abNameMap := make(map[int]string, len(abModels))
	for _, a := range abModels {
		abNameMap[a.ID] = a.NameZh
	}
	itMap, err := s.itemMapByID(ctx, itIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: batch items: %v", ErrBattleInternal, err)
	}
	mvMetaMap, err := s.loadMetaMovesByIDs(ctx, mvIDs)
	if err != nil {
		return nil, err
	}

	presets := make([]metaOpponentPreset, 0, len(topRows))
	for _, row := range topRows {
		speciesName := pokeMap[row.PokemonID].NameZh
		var nameZh string
		if f, ok := formMap[row.FormID]; ok {
			disp := f.DisplayNameZh
			nameZh = formDisplayNameZh(&disp, f.NameZh, f.IsDefault, speciesName)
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
		natID := topNat[row.ID]
		if natID == 0 {
			natID = 13 // Serious
		}
		aid, iid := topAb[row.ID], topIt[row.ID]

		usageMoves := mvByUsage[row.ID]
		metas := make([]metaMoveMeta, 0, len(usageMoves))
		for _, mid := range usageMoves {
			if mm, ok := mvMetaMap[mid]; ok {
				metas = append(metas, mm)
			}
		}

		hasUsage := aid > 0 || iid > 0 || topNat[row.ID] > 0 || topSpread[row.ID] != nil || len(metas) > 0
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
			ItemName:    itMap[iid].NameZh,
			SPs:         spreadToStatsTable(topSpread[row.ID]),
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
	needNature, needAbility, needItem, needSPs, needMoves bool,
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

	if needItem && targetForm != nil && targetForm.RequiredItemID != nil && *targetForm.RequiredItemID > 0 {
		build.ItemID = *targetForm.RequiredItemID
		needItem = false
	}

	if usageRow == nil {
		if needAbility {
			abID, aErr := s.pickFormAbilityID(ctx, build.FormID, nil)
			if aErr != nil {
				return aErr
			}
			build.AbilityID = abID
		}
		return nil
	}

	uid := []int{usageRow.ID}
	if needNature {
		nRows, nErr := s.store.ListChampionsUsageNaturesByUsageIDs(ctx, uid)
		if nErr != nil {
			return fmt.Errorf("%w: load self usage nature: %v", ErrBattleInternal, nErr)
		}
		if len(nRows) > 0 && nRows[0].NatureID > 0 {
			build.NatureID = nRows[0].NatureID
		}
	}
	if needSPs {
		spRows, spErr := s.store.ListChampionsUsageEvSpreadsByUsageIDs(ctx, uid)
		if spErr != nil {
			return fmt.Errorf("%w: load self usage spread: %v", ErrBattleInternal, spErr)
		}
		if len(spRows) > 0 {
			build.SPs = spreadToStatsTable(&spRows[0])
		}
	}
	if needItem {
		itRows, itErr := s.store.ListChampionsUsageItemsByUsageIDs(ctx, uid)
		if itErr != nil {
			return fmt.Errorf("%w: load self usage item: %v", ErrBattleInternal, itErr)
		}
		if len(itRows) > 0 && itRows[0].ItemID > 0 {
			build.ItemID = itRows[0].ItemID
		}
	}
	if needAbility {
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
	if needMoves {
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

	needNature := req.Self == nil || req.Self.NatureID == nil
	needAbility := req.Self == nil || req.Self.AbilityID == nil
	needItem := req.Self == nil || req.Self.ItemID == nil
	needSPs := req.Self == nil || req.Self.SPs == nil
	needMoves := req.Mode == "atk" && (req.Self == nil || req.Self.MoveIDs == nil || len(*req.Self.MoveIDs) == 0)

	if needNature || needAbility || needItem || needSPs || needMoves {
		if err := s.loadSelfUsageDefaults(ctx, req, targetForm, build, needNature, needAbility, needItem, needSPs, needMoves); err != nil {
			return nil, err
		}
	}
	if err := s.applySelfQuickOverrides(ctx, req.Mode, req.Self, build); err != nil {
		return nil, err
	}
	return build, nil
}

// CalculateQuickDamage executes the scoped Champions meta quick-calc (进攻速算 / 防守速算)
// in a single backend round-trip: batch-fetches self & top-N opponent builds, evaluates all
// opponent-move pairs on one bounded VM slot via battle.EvalBatch, and returns ranked KO rows.
func (s *Service) CalculateQuickDamage(ctx context.Context, req QuickDamageRequest) (*QuickDamageResult, error) {
	pokemonID, _ := req.PokemonID.Int()
	formID, _ := req.FormID.Int()

	limit := req.Limit
	if limit <= 0 {
		limit = DefaultQuickCalcLimit
	}
	if limit > MaxQuickCalcLimit {
		limit = MaxQuickCalcLimit
	}

	allOpponents, err := s.loadMetaOpponents(ctx, req.SeasonID, req.Format, limit+2)
	if err != nil {
		return nil, err
	}

	opponents := make([]metaOpponentPreset, 0, limit)
	for _, opp := range allOpponents {
		if opp.PokemonID == pokemonID && (formID == 0 || opp.FormID == formID) {
			continue
		}
		opponents = append(opponents, opp)
		if len(opponents) >= limit {
			break
		}
	}
	if len(opponents) == 0 {
		return nil, fmt.Errorf("当前赛季没有可对战的主流对手")
	}

	selfBuild, err := s.buildSelfQuickBuild(ctx, req, pokemonID, formID)
	if err != nil {
		return nil, err
	}
	if req.Mode == "atk" && len(selfBuild.Moves) == 0 {
		return nil, fmt.Errorf("当前未配置招式，请在右侧招式表点击 + 添加招式或点击「恢复主流」")
	}

	// Collect all entity IDs across self + opponents for a single batch resolution pass.
	formIDs := make([]int, 0, len(opponents)+1)
	pokeIDs := make([]int, 0, len(opponents)+1)
	abIDs := make([]int, 0, len(opponents)+1)
	itIDs := make([]int, 0, len(opponents)+1)
	mvIDs := make([]int, 0, len(opponents)*MaxQuickSelfMoves+MaxQuickSelfMoves)

	collectBuild := func(pid, fid, aid, iid int, moves []metaMoveMeta) {
		pokeIDs = append(pokeIDs, pid)
		if fid > 0 {
			formIDs = append(formIDs, fid)
		}
		if aid > 0 {
			abIDs = append(abIDs, aid)
		}
		if iid > 0 {
			itIDs = append(itIDs, iid)
		}
		for _, m := range moves {
			mvIDs = append(mvIDs, m.ID)
		}
	}
	collectBuild(selfBuild.PokemonID, selfBuild.FormID, selfBuild.AbilityID, selfBuild.ItemID, selfBuild.Moves)
	for _, opp := range opponents {
		collectBuild(opp.PokemonID, opp.FormID, opp.AbilityID, opp.ItemID, opp.Moves)
	}

	bundle, err := s.resolveBattleEntities(ctx, formIDs, pokeIDs, abIDs, itIDs, mvIDs)
	if err != nil {
		return nil, err
	}

	gen0 := 0
	gameType := "doubles"
	if req.Format == "single" {
		gameType = "singles"
	}
	ivs := fullIVsTable()

	makeSideInput := func(pid, fid, natID, abID, itID int, sps BattleStatsTable) *PokemonCalcInput {
		side := &PokemonCalcInput{
			PokemonID: FlexID(strconv.Itoa(pid)),
			Level:     50,
			NatureID:  natID,
			EVs:       &sps,
			IVs:       ivs,
		}
		if fid > 0 {
			side.FormID = FlexID(strconv.Itoa(fid))
		}
		if abID > 0 {
			side.AbilityID = FlexID(strconv.Itoa(abID))
		}
		if itID > 0 {
			side.ItemID = FlexID(strconv.Itoa(itID))
		}
		return side
	}

	selfSide := makeSideInput(selfBuild.PokemonID, selfBuild.FormID, selfBuild.NatureID, selfBuild.AbilityID, selfBuild.ItemID, selfBuild.SPs)

	type quickJob struct {
		rowIdx   int
		moveMeta metaMoveMeta
		prepErr  string
		evalIdx  int
	}

	rows := make([]QuickDamageRow, len(opponents))
	jobs := make([]quickJob, 0, len(opponents)*MaxQuickSelfMoves)
	evalReqs := make([]battle.EngineRequest, 0, len(opponents)*MaxQuickSelfMoves)

	for i, opp := range opponents {
		rows[i] = QuickDamageRow{
			PokemonID: opp.PokemonID,
			FormID:    opp.FormID,
			NameZh:    opp.NameZh,
			Rank:      opp.Rank,
			ImageURL:  opp.ImageURL,
			Moves:     make([]QuickDamageMoveResult, 0, MaxQuickSelfMoves),
		}
		if !opp.HasUsage {
			rows[i].Error = "无使用率配置"
			continue
		}
		rows[i].OpponentSet = &QuickDamageOpponentSet{
			ItemName:    opp.ItemName,
			AbilityName: opp.AbilityName,
			Nature:      opp.NatureZh,
		}

		oppSide := makeSideInput(opp.PokemonID, opp.FormID, opp.NatureID, opp.AbilityID, opp.ItemID, opp.SPs)
		moveList := selfBuild.Moves
		if req.Mode == "def" {
			moveList = opp.Moves
		}

		for _, mv := range moveList {
			atkSide, defSide := selfSide, oppSide
			if req.Mode == "def" {
				atkSide, defSide = oppSide, selfSide
			}
			engReq, _, prepErr := buildEngineRequest(DamageCalcInput{
				Generation: &gen0,
				Attacker:   atkSide,
				Defender:   defSide,
				Move:       &MoveCalcInput{ID: FlexID(strconv.Itoa(mv.ID))},
				Field:      &FieldCalcInput{GameType: gameType},
			}, bundle)
			if prepErr != nil {
				jobs = append(jobs, quickJob{rowIdx: i, moveMeta: mv, prepErr: prepErr.Error(), evalIdx: -1})
				continue
			}
			jobs = append(jobs, quickJob{rowIdx: i, moveMeta: mv, evalIdx: len(evalReqs)})
			evalReqs = append(evalReqs, engReq)
		}
	}

	var evalItems []battle.EngineBatchItem
	if len(evalReqs) > 0 {
		evalItems, err = battle.EvalBatch(ctx, evalReqs)
		if err != nil {
			return nil, err
		}
	}

	for _, job := range jobs {
		row := &rows[job.rowIdx]
		if job.prepErr != "" {
			row.Moves = append(row.Moves, QuickDamageMoveResult{
				MoveID:   job.moveMeta.ID,
				MoveName: job.moveMeta.NameZh,
				MoveType: job.moveMeta.Type,
				KoText:   job.prepErr,
			})
			continue
		}
		item := evalItems[job.evalIdx]
		if item.Err != nil || item.Response == nil {
			errMsg := "计算失败"
			if item.Err != nil {
				errMsg = item.Err.Error()
			}
			row.Moves = append(row.Moves, QuickDamageMoveResult{
				MoveID:   job.moveMeta.ID,
				MoveName: job.moveMeta.NameZh,
				MoveType: job.moveMeta.Type,
				KoText:   errMsg,
			})
			continue
		}
		resp := item.Response
		ko := determineQuickKO(resp.DamageRolls, resp.DefenderHP)
		row.Moves = append(row.Moves, QuickDamageMoveResult{
			MoveID:     job.moveMeta.ID,
			MoveName:   job.moveMeta.NameZh,
			MoveType:   job.moveMeta.Type,
			MinPercent: resp.MinPercent,
			MaxPercent: resp.MaxPercent,
			KoText:     describeQuickKO(ko),
			KoResult:   ko,
		})
	}

	for i := range rows {
		if len(rows[i].Moves) > 0 {
			rows[i].Best = pickBestQuickMove(rows[i].Moves)
		}
	}

	summary, counts := computeQuickSummary(req.Mode, rows)
	return &QuickDamageResult{
		Mode:    req.Mode,
		Format:  req.Format,
		Rows:    rows,
		Summary: summary,
		Counts:  counts,
	}, nil
}
