package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

const (
	DefaultQuickCalcLimit = 10
	MaxQuickCalcLimit     = 16 // 16 opponents * up to 4 moves = 64 <= battle.MaxBatchSize
	MaxQuickSelfMoves     = 4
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

type quickEvalJob struct {
	rowIdx   int
	moveMeta metaMoveMeta
	prepErr  string
	evalIdx  int // index inside evalReqs, or -1 if prepErr != ""
}

// CalculateQuickDamage executes the scoped Champions meta quick-calc (进攻速算 / 防守速算)
// in a single backend round-trip: batch-fetches self & top-N opponent builds, evaluates all
// opponent-move pairs on one bounded VM slot via battle.EvalBatch, and returns ranked KO rows.
func (s *Service) CalculateQuickDamage(ctx context.Context, req QuickDamageRequest) (*QuickDamageResult, error) {
	pokemonID, _ := req.PokemonID.Int()
	formID, _ := req.FormID.Int()

	limit := req.Limit
	if limit == 0 {
		limit = DefaultQuickCalcLimit
	}

	allOpponents, err := s.loadMetaOpponents(ctx, req.SeasonID, req.Format)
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

	bundle, err := s.resolveBattleEntities(ctx, collectQuickEntityQuery(selfBuild, opponents))
	if err != nil {
		return nil, err
	}

	gameType := "doubles"
	if req.Format == "single" {
		gameType = "singles"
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

func makeQuickCalcSide(pid, fid, natID, abID, itID int, sps BattleStatsTable, ivs *BattleStatsTable) *PokemonCalcInput {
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

func buildQuickEvalJobs(
	mode, gameType string,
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
			engReq, _, prepErr := buildEngineRequest(DamageCalcInput{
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
			jobs = append(jobs, quickEvalJob{rowIdx: i, moveMeta: mv, evalIdx: len(evalReqs)})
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
}

// ── Quick Meta Calc N-HKO Evaluation & Aggregation ──

// determineQuickKO mirrors frontend koCalculation.ts N-HKO probability math over 16 damage rolls.
func determineQuickKO(rolls []int, defenderHP int) *QuickDamageKO {
	if len(rolls) == 0 || defenderHP <= 0 {
		return nil
	}
	minRoll, maxRoll := rolls[0], rolls[0]
	for _, r := range rolls[1:] {
		if r < minRoll {
			minRoll = r
		}
		if r > maxRoll {
			maxRoll = r
		}
	}
	if maxRoll <= 0 {
		return nil
	}

	pct100 := 100.0
	nRolls := len(rolls)

	if minRoll >= defenderHP {
		return &QuickDamageKO{N: 1, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll >= defenderHP {
		hits := 0
		for _, r := range rolls {
			if r >= defenderHP {
				hits++
			}
		}
		p := float64(hits) / float64(nRolls) * 100
		return &QuickDamageKO{N: 1, Guaranteed: false, Percent: &p}
	}

	if minRoll*2 >= defenderHP {
		return &QuickDamageKO{N: 2, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll*2 >= defenderHP {
		hits := 0
		for _, r1 := range rolls {
			for _, r2 := range rolls {
				if r1+r2 >= defenderHP {
					hits++
				}
			}
		}
		p := float64(hits) / float64(nRolls*nRolls) * 100
		return &QuickDamageKO{N: 2, Guaranteed: false, Percent: &p}
	}

	if minRoll*3 >= defenderHP {
		return &QuickDamageKO{N: 3, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll*3 >= defenderHP {
		hits := 0
		for _, r1 := range rolls {
			for _, r2 := range rolls {
				for _, r3 := range rolls {
					if r1+r2+r3 >= defenderHP {
						hits++
					}
				}
			}
		}
		p := float64(hits) / float64(nRolls*nRolls*nRolls) * 100
		return &QuickDamageKO{N: 3, Guaranteed: false, Percent: &p}
	}

	if minRoll*4 >= defenderHP {
		return &QuickDamageKO{N: 4, Guaranteed: true, Percent: &pct100}
	}
	if maxRoll*4 >= defenderHP {
		return &QuickDamageKO{N: 4, Guaranteed: false, Percent: nil}
	}

	minN := int(math.Ceil(float64(defenderHP) / float64(maxRoll)))
	if minRoll <= 0 {
		return &QuickDamageKO{N: minN, Guaranteed: false, Percent: nil}
	}
	maxN := int(math.Ceil(float64(defenderHP) / float64(minRoll)))
	if minN == maxN {
		return &QuickDamageKO{N: minN, Guaranteed: true, Percent: &pct100}
	}
	return &QuickDamageKO{N: minN, Guaranteed: false, Percent: nil}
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
		an, bn := 99, 99
		aGuar, bGuar := false, false
		if sorted[i].KoResult != nil {
			an = sorted[i].KoResult.N
			aGuar = sorted[i].KoResult.Guaranteed
		}
		if sorted[j].KoResult != nil {
			bn = sorted[j].KoResult.N
			bGuar = sorted[j].KoResult.Guaranteed
		}
		if an != bn {
			return an < bn
		}
		if aGuar != bGuar {
			return aGuar
		}
		return sorted[i].MaxPercent > sorted[j].MaxPercent
	})
	best := sorted[0]
	return &best
}

func computeQuickSummary(mode string, rows []QuickDamageRow) (string, QuickDamageSummaryCounts) {
	var counts QuickDamageSummaryCounts
	if mode == "atk" {
		for _, row := range rows {
			if row.Best == nil || row.Best.KoResult == nil {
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
