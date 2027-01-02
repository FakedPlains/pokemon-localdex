package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

const (
	DefaultQuickCalcLimit = 10
	MaxQuickCalcLimit     = 16 // 16 opponents * up to 4 moves = 64 <= battle.MaxBatchSize
	MaxQuickSelfMoves     = 4
	battleQuickTimeout    = 12 * time.Second
)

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
	failed     bool           // unexported: distinguishes calc/prep errors from genuine 0-damage immunity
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

type quickKOContext struct {
	AtkAbilityEn string
	DefAbilityEn string
	DefItemEn    string
	MoveNameEn   string
}

type quickEvalJob struct {
	rowIdx   int
	moveMeta metaMoveMeta
	koCtx    quickKOContext
	prepErr  string
	evalIdx  int // index inside evalReqs, or -1 if prepErr != ""
}

// CalculateQuickDamage executes the scoped Champions meta quick-calc (进攻速算 / 防守速算)
// in a single backend round-trip: resolves & validates self first, filters exact mirror from
// cached top-N opponents, evaluates all opponent-move pairs on one bounded VM slot, and aggregates KO rows.
func (s *Service) CalculateQuickDamage(ctx context.Context, req QuickDamageRequest) (*QuickDamageResult, error) {
	// Cap batch quick-calc duration to prevent concurrent requests from queuing up
	// behind BATTLE_VM_POOL_SIZE=1 on 1C1G hosts and triggering upstream 530 timeouts.
	ctx, cancel := context.WithTimeout(ctx, battleQuickTimeout)
	defer cancel()

	pokemonID, _ := req.PokemonID.Int()
	formID, _ := req.FormID.Int()

	limit := req.Limit
	if limit == 0 {
		limit = DefaultQuickCalcLimit
	}

	// Resolve self FIRST so invalid pokemonId/formId/moveIds fail fast before loading opponents
	// and so exact mirror filtering uses the resolved default formId instead of excluding sibling forms.
	selfBuild, err := s.buildSelfQuickBuild(ctx, req, pokemonID, formID)
	if err != nil {
		return nil, err
	}
	if req.Mode == "atk" && len(selfBuild.Moves) == 0 {
		return nil, fmt.Errorf("当前未配置招式，请在右侧招式表点击 + 添加招式或点击「恢复主流」")
	}

	allOpponents, err := s.loadMetaOpponents(ctx, req.SeasonID, req.Format)
	if err != nil {
		return nil, err
	}

	opponents := make([]metaOpponentPreset, 0, limit)
	for _, opp := range allOpponents {
		if opp.PokemonID == selfBuild.PokemonID && opp.FormID == selfBuild.FormID {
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

	bundle, err := s.resolveBattleEntities(ctx, collectQuickEntityQuery(selfBuild, opponents))
	if err != nil {
		return nil, err
	}
	if err := validateQuickSelfEntities(req.Self, selfBuild, bundle); err != nil {
		return nil, err
	}

	gameType := BattleGameTypeDoubles
	if req.Format == "single" {
		gameType = BattleGameTypeSingles
	}
	rows, jobs, evalReqs := buildQuickEvalJobs(req.Mode, gameType, selfBuild, opponents, bundle)

	var evalItems []battle.EngineBatchItem
	if len(evalReqs) > 0 {
		evalItems, err = battle.EvalBatch(ctx, evalReqs)
		if err != nil {
			return nil, err
		}
	}

	assembleQuickRows(rows, jobs, evalItems)
	summary, counts := computeQuickSummary(req.Mode, rows)
	return &QuickDamageResult{
		Mode:    req.Mode,
		Format:  req.Format,
		Rows:    rows,
		Summary: summary,
		Counts:  counts,
	}, nil
}

func validateQuickSelfEntities(ov *QuickDamageSelfOverrides, selfBuild *resolvedSelfQuickBuild, bundle *battleEntityBundle) error {
	selfPoke := &PokemonCalcInput{
		PokemonID: FlexID(strconv.Itoa(selfBuild.PokemonID)),
		FormID:    FlexID(strconv.Itoa(selfBuild.FormID)),
	}
	if _, err := bundle.lookupPokemon("自身", selfPoke); err != nil {
		return err
	}
	if ov != nil && ov.AbilityID != nil {
		if aid, ok := ov.AbilityID.Int(); ok && bundle.abilities[aid].NameEn == "" {
			return fmt.Errorf("未找到特性（abilityId=%d）", aid)
		}
	}
	if ov != nil && ov.ItemID != nil {
		if iid, ok := ov.ItemID.Int(); ok && bundle.items[iid].NameEn == "" {
			return fmt.Errorf("未找到道具（itemId=%d）", iid)
		}
	}
	return nil
}

func collectQuickEntityQuery(self *resolvedSelfQuickBuild, opponents []metaOpponentPreset) battleEntityQuery {
	q := battleEntityQuery{
		formIDs:    make([]int, 0, len(opponents)+1),
		pokemonIDs: make([]int, 0, len(opponents)+1),
		abilityIDs: make([]int, 0, len(opponents)+1),
		itemIDs:    make([]int, 0, len(opponents)+1),
		moveIDs:    make([]int, 0, len(opponents)*MaxQuickSelfMoves+MaxQuickSelfMoves),
	}
	collect := func(pid, fid, aid, iid int, moves []metaMoveMeta) {
		if fid > 0 {
			q.formIDs = append(q.formIDs, fid)
		} else {
			q.pokemonIDs = append(q.pokemonIDs, pid)
		}
		if aid > 0 {
			q.abilityIDs = append(q.abilityIDs, aid)
		}
		if iid > 0 {
			q.itemIDs = append(q.itemIDs, iid)
		}
		for _, m := range moves {
			q.moveIDs = append(q.moveIDs, m.ID)
		}
	}
	collect(self.PokemonID, self.FormID, self.AbilityID, self.ItemID, self.Moves)
	for _, opp := range opponents {
		collect(opp.PokemonID, opp.FormID, opp.AbilityID, opp.ItemID, opp.Moves)
	}
	return q
}

func makeQuickCalcSide(pid, fid, natID, abID, itID int, sps StatBlock, ivs *BattleStatsTable) *PokemonCalcInput {
	side := &PokemonCalcInput{
		PokemonID: FlexID(strconv.Itoa(pid)),
		Level:     50,
		NatureID:  natID,
		EVs:       statBlockToTable(sps),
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

func buildQuickEvalJobs(
	mode string,
	gameType int,
	selfBuild *resolvedSelfQuickBuild,
	opponents []metaOpponentPreset,
	bundle *battleEntityBundle,
) ([]QuickDamageRow, []quickEvalJob, []battle.EngineRequest) {
	gen0 := 0
	ivs := fullIVsTable()
	selfSide := makeQuickCalcSide(selfBuild.PokemonID, selfBuild.FormID, selfBuild.NatureID, selfBuild.AbilityID, selfBuild.ItemID, selfBuild.SPs, ivs)

	rows := make([]QuickDamageRow, len(opponents))
	jobs := make([]quickEvalJob, 0, len(opponents)*MaxQuickSelfMoves)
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

		oppSide := makeQuickCalcSide(opp.PokemonID, opp.FormID, opp.NatureID, opp.AbilityID, opp.ItemID, opp.SPs, ivs)
		moveList := selfBuild.Moves
		if mode == "def" {
			moveList = opp.Moves
		}

		for _, mv := range moveList {
			atkSide, defSide := selfSide, oppSide
			if mode == "def" {
				atkSide, defSide = oppSide, selfSide
			}
			engReq, rc, prepErr := buildEngineRequest(DamageCalcInput{
				Generation: &gen0,
				Attacker:   atkSide,
				Defender:   defSide,
				Move:       &MoveCalcInput{ID: FlexID(strconv.Itoa(mv.ID))},
				Field:      &FieldCalcInput{GameType: gameType},
			}, bundle)
			if prepErr != nil {
				jobs = append(jobs, quickEvalJob{rowIdx: i, moveMeta: mv, prepErr: prepErr.Error(), evalIdx: -1})
				continue
			}
			jobs = append(jobs, quickEvalJob{
				rowIdx:   i,
				moveMeta: mv,
				koCtx: quickKOContext{
					AtkAbilityEn: rc.AtkAbilityEn,
					DefAbilityEn: rc.DefAbilityEn,
					DefItemEn:    rc.DefItemEn,
					MoveNameEn:   rc.MoveNameEn,
				},
				evalIdx: len(evalReqs),
			})
			evalReqs = append(evalReqs, engReq)
		}
	}
	return rows, jobs, evalReqs
}

func assembleQuickRows(rows []QuickDamageRow, jobs []quickEvalJob, evalItems []battle.EngineBatchItem) {
	for _, job := range jobs {
		row := &rows[job.rowIdx]
		if job.prepErr != "" {
			row.Moves = append(row.Moves, QuickDamageMoveResult{
				MoveID:   job.moveMeta.ID,
				MoveName: job.moveMeta.NameZh,
				MoveType: job.moveMeta.Type,
				KoText:   job.prepErr,
				failed:   true,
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
				failed:   true,
			})
			continue
		}
		resp := item.Response
		ko := evaluateQuickKO(resp, job.koCtx)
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
}

// ── Quick Meta Calc N-HKO Evaluation & Aggregation ──

var pinchHealingBerries = map[string]bool{
	"Figy Berry": true, "Wiki Berry": true, "Mago Berry": true, "Aguav Berry": true, "Iapapa Berry": true,
}

type quickDPState struct {
	hp        int
	berryUsed bool
}

// evaluateQuickKO computes accurate quick-calc N-HKO combining state-aware multi-turn DP
// (Focus Sash/Sturdy, Multiscale/Shadow Shield first-hit halving, Sitrus/Pinch Berries, Leftovers)
// with smogon-calc's native kochance() output for standard and multi-hit cases.
func evaluateQuickKO(resp *battle.EngineResponse, kctx quickKOContext) *QuickDamageKO {
	if resp == nil || resp.DefenderHP <= 0 || resp.Max <= 0 {
		return nil
	}

	ignoresAbility := moldBreakerAbilities[kctx.AtkAbilityEn] || moldBreakerMoves[kctx.MoveNameEn] || kctx.AtkAbilityEn == "Neutralizing Gas"
	moveHits := resp.MoveHits
	if moveHits <= 0 {
		moveHits = 1
	}

	hasSashOrSturdy := moveHits <= 1 && (kctx.DefItemEn == "Focus Sash" || (kctx.DefAbilityEn == "Sturdy" && !ignoresAbility))
	// Shadow Shield cannot be bypassed by Mold Breaker; Multiscale can.
	hasMultiscale := (kctx.DefAbilityEn == "Multiscale" && !ignoresAbility) || kctx.DefAbilityEn == "Shadow Shield"

	var berryHeal, berryThresh int
	blocksBerry := kctx.MoveNameEn == "Knock Off" || kctx.AtkAbilityEn == "Unnerve" || kctx.AtkAbilityEn == "As One"
	if !blocksBerry {
		switch {
		case kctx.DefItemEn == "Sitrus Berry":
			berryHeal = resp.DefenderHP / 4
			berryThresh = resp.DefenderHP / 2
		case pinchHealingBerries[kctx.DefItemEn]:
			berryHeal = resp.DefenderHP / 3
			berryThresh = resp.DefenderHP / 4
		}
	}

	eotHeal := 0
	if kctx.MoveNameEn != "Knock Off" && kctx.MoveNameEn != "Psychic Noise" &&
		(kctx.DefItemEn == "Leftovers" || kctx.DefItemEn == "Black Sludge") {
		eotHeal = resp.DefenderHP / 16
	}

	if (hasSashOrSturdy || hasMultiscale || berryHeal > 0 || eotHeal > 0) && len(resp.DamageRolls) > 0 {
		return determineStatefulQuickKO(resp.DamageRolls, resp.DefenderHP, moveHits, hasSashOrSturdy, hasMultiscale, berryHeal, berryThresh, eotHeal)
	}

	// Prefer smogon-calc's native kochance() when available (handles multi-hit convolution accurately).
	if resp.KoN > 0 {
		if resp.KoGuaranteed {
			p := 100.0
			return &QuickDamageKO{N: resp.KoN, Guaranteed: true, Percent: &p}
		}
		var pctPtr *float64
		if resp.KoChance != nil {
			p := math.Round(*resp.KoChance*1000) / 10
			if p < 0.1 {
				p = 0.1
			} else if p > 99.9 {
				p = 99.9
			}
			pctPtr = &p
		}
		return &QuickDamageKO{N: resp.KoN, Guaranteed: false, Percent: pctPtr}
	}

	return determineQuickKO(resp.DamageRolls, resp.DefenderHP)
}

func determineStatefulQuickKO(
	rolls1 []int,
	defenderHP int,
	moveHits int,
	hasSashOrSturdy bool,
	hasMultiscale bool,
	berryHeal int,
	berryThresh int,
	eotHeal int,
) *QuickDamageKO {
	if len(rolls1) == 0 || defenderHP <= 0 {
		return nil
	}
	if moveHits < 1 {
		moveHits = 1
	}
	rolls2 := rolls1
	if hasMultiscale {
		// Multiscale / Shadow Shield halves only the very first hit of turn 1:
		// single-hit turns deal 0.5x -> 1.0x (scale 2.0), while an N-hit move deals
		// (N - 0.5)x on turn 1 and Nx on turn 2+ (scale N / (N - 0.5)).
		scale := float64(moveHits) / (float64(moveHits) - 0.5)
		rolls2 = make([]int, len(rolls1))
		for i, r := range rolls1 {
			rolls2[i] = int(math.Round(float64(r) * scale))
		}
	}

	minRoll2, maxRoll2 := rolls2[0], rolls2[0]
	for _, r := range rolls2[1:] {
		if r < minRoll2 {
			minRoll2 = r
		}
		if r > maxRoll2 {
			maxRoll2 = r
		}
	}
	maxRoll1 := rolls1[0]
	for _, r := range rolls1[1:] {
		if r > maxRoll1 {
			maxRoll1 = r
		}
	}
	if maxRoll1 <= 0 && maxRoll2 <= 0 {
		return nil
	}

	states := map[quickDPState]float64{{hp: defenderHP, berryUsed: false}: 1.0}
	pct100 := 100.0
	koProb := 0.0

	for turn := 1; turn <= 4; turn++ {
		rolls := rolls2
		if turn == 1 {
			rolls = rolls1
		}
		invN := 1.0 / float64(len(rolls))
		next := make(map[quickDPState]float64, len(states)*4)
		turnKO := 0.0

		for st, prob := range states {
			for _, r := range rolls {
				dmg := r
				if turn == 1 && hasSashOrSturdy && st.hp == defenderHP && dmg >= defenderHP {
					dmg = defenderHP - 1
				}
				rem := st.hp - dmg
				if rem <= 0 {
					turnKO += prob * invN
					continue
				}
				used := st.berryUsed
				if berryHeal > 0 && !used && rem <= berryThresh {
					rem += berryHeal
					if rem > defenderHP {
						rem = defenderHP
					}
					used = true
				}
				if eotHeal > 0 {
					rem += eotHeal
					if rem > defenderHP {
						rem = defenderHP
					}
				}
				next[quickDPState{hp: rem, berryUsed: used}] += prob * invN
			}
		}

		koProb += turnKO
		if koProb > 1e-12 {
			if koProb >= 1.0-1e-9 {
				return &QuickDamageKO{N: turn, Guaranteed: true, Percent: &pct100}
			}
			if turn <= 3 {
				p := math.Round(koProb*1000) / 10
				if p < 0.1 {
					p = 0.1
				} else if p > 99.9 {
					p = 99.9
				}
				return &QuickDamageKO{N: turn, Guaranteed: false, Percent: &p}
			}
			return &QuickDamageKO{N: turn, Guaranteed: false, Percent: nil}
		}
		states = next
	}

	// 5HKO+: derive asymptotic turn count after accounting for per-turn recovery and one-time berry.
	netMax := maxRoll2 - eotHeal
	if netMax <= 0 {
		return nil
	}
	effHP := defenderHP + berryHeal
	minN := int(math.Ceil(float64(effHP) / float64(netMax)))
	if minN < 5 {
		minN = 5
	}
	netMin := minRoll2 - eotHeal
	if netMin <= 0 {
		return &QuickDamageKO{N: minN, Guaranteed: false, Percent: nil}
	}
	maxN := int(math.Ceil(float64(effHP) / float64(netMin)))
	if maxN < 5 {
		maxN = 5
	}
	if minN == maxN {
		return &QuickDamageKO{N: minN, Guaranteed: true, Percent: &pct100}
	}
	return &QuickDamageKO{N: minN, Guaranteed: false, Percent: nil}
}

// determineQuickKO computes stateless N-HKO probability math over damage rolls.
func determineQuickKO(rolls []int, defenderHP int) *QuickDamageKO {
	return determineStatefulQuickKO(rolls, defenderHP, 1, false, false, 0, 0, 0)
}

func describeQuickKO(ko *QuickDamageKO) string {
	if ko == nil {
		return "无法击杀"
	}
	nText := fmt.Sprintf("%dHKO", ko.N)
	if ko.N == 1 {
		nText = "OHKO"
	}
	if ko.Guaranteed {
		return "确定 " + nText
	}
	if ko.Percent != nil {
		return fmt.Sprintf("%s (%.1f%%)", nText, *ko.Percent)
	}
	return nText + " (概率)"
}

func pickBestQuickMove(moves []QuickDamageMoveResult) *QuickDamageMoveResult {
	if len(moves) == 0 {
		return nil
	}
	sorted := make([]QuickDamageMoveResult, len(moves))
	copy(sorted, moves)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		aHasKO, bHasKO := a.KoResult != nil, b.KoResult != nil
		if aHasKO != bHasKO {
			return aHasKO
		}
		if aHasKO {
			if a.KoResult.N != b.KoResult.N {
				return a.KoResult.N < b.KoResult.N
			}
			if a.KoResult.Guaranteed != b.KoResult.Guaranteed {
				return a.KoResult.Guaranteed
			}
			aHasPct, bHasPct := a.KoResult.Percent != nil, b.KoResult.Percent != nil
			if aHasPct != bHasPct {
				return aHasPct
			}
			if aHasPct && *a.KoResult.Percent != *b.KoResult.Percent {
				return *a.KoResult.Percent > *b.KoResult.Percent
			}
		} else if a.failed != b.failed {
			// Genuine 0-damage immunity ranks ahead of errored evaluations.
			return !a.failed
		}
		if a.MaxPercent != b.MaxPercent {
			return a.MaxPercent > b.MaxPercent
		}
		return a.MinPercent > b.MinPercent
	})
	best := sorted[0]
	return &best
}

func computeQuickSummary(mode string, rows []QuickDamageRow) (string, QuickDamageSummaryCounts) {
	var counts QuickDamageSummaryCounts
	if mode == "atk" {
		for _, row := range rows {
			if row.Error != "" || row.Best == nil || row.Best.failed || row.Best.KoResult == nil {
				continue
			}
			ko := row.Best.KoResult
			if ko.N == 1 && ko.Guaranteed {
				counts.OHKO++
			} else if ko.N == 1 {
				counts.Probable++
			} else if ko.N == 2 {
				counts.Two++
			}
		}
		return fmt.Sprintf("TOP %d 中 确一 %d · 乱一 %d · 二击 %d", len(rows), counts.OHKO, counts.Probable, counts.Two), counts
	}

	for _, row := range rows {
		// Rows with missing usage or failed calculation must NOT be misclassified as "Safe".
		if row.Error != "" || (row.Best != nil && row.Best.failed) {
			continue
		}
		if row.Best == nil || row.Best.KoResult == nil {
			counts.Safe++
			continue
		}
		ko := row.Best.KoResult
		if ko.N == 1 && ko.Guaranteed {
			counts.Fatal++
		} else if ko.N == 1 || ko.N == 2 {
			counts.Risk++
		} else {
			counts.Safe++
		}
	}
	return fmt.Sprintf("TOP %d 中 致命 %d · 高风险 %d · 可承受 %d", len(rows), counts.Fatal, counts.Risk, counts.Safe), counts
}
