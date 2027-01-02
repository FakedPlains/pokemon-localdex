package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func isMaxBytesErr(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

func isValidBattleType(typeID int, allowStellar bool) bool {
	return (typeID >= 1 && typeID <= 18) || (allowStellar && typeID == service.BattleTypeStellar)
}

func isValidBoostedStat(statID int) bool {
	return (statID >= 2 && statID <= 6) || statID == service.BattleBoostedStatAuto
}

func validateStatsTableRange(label string, tbl *service.BattleStatsTable, minV, maxV, maxTotal int) string {
	if tbl == nil {
		return ""
	}
	total := 0
	for _, v := range []*int{tbl.HP, tbl.Atk, tbl.Def, tbl.SpA, tbl.SpD, tbl.Spe} {
		if v == nil {
			continue
		}
		if *v < minV || *v > maxV {
			return fmt.Sprintf("%s 单项数值必须在 %d..%d 之间", label, minV, maxV)
		}
		total += *v
	}
	if maxTotal > 0 && total > maxTotal {
		return fmt.Sprintf("%s 总和不能超过 %d", label, maxTotal)
	}
	return ""
}

func validatePokemonCalcSide(label string, side *service.PokemonCalcInput, generation int) string {
	if _, ok := side.PokemonID.Int(); !ok {
		return fmt.Sprintf("%s 必须提供有效的正整数 pokemonId", label)
	}
	if side.FormID != "" {
		if _, ok := side.FormID.Int(); !ok {
			return fmt.Sprintf("%s.formId 必须是正整数", label)
		}
	}
	if side.AbilityID != "" {
		if _, ok := side.AbilityID.Int(); !ok {
			return fmt.Sprintf("%s.abilityId 必须是正整数", label)
		}
	}
	if side.ItemID != "" {
		if _, ok := side.ItemID.Int(); !ok {
			return fmt.Sprintf("%s.itemId 必须是正整数", label)
		}
	}
	if side.NatureID != 0 && (side.NatureID < 1 || side.NatureID > 25) {
		return fmt.Sprintf("%s.natureId 必须在 1..25 之间", label)
	}
	if side.Level != 0 && (side.Level < 1 || side.Level > 100) {
		return fmt.Sprintf("%s.level 必须在 1..100 之间", label)
	}

	// EVs / SPs range depends on generation (Gen 0 = Champions SP 0..32, sum <= 66; Gen 3-9 = 0..252, sum <= 510; Gen 1-2 = 0..252 no 510 cap).
	switch {
	case generation == 0:
		if msg := validateStatsTableRange(label+".evs", side.EVs, 0, 32, 66); msg != "" {
			return msg
		}
	case generation >= 3:
		if msg := validateStatsTableRange(label+".evs", side.EVs, 0, 252, 510); msg != "" {
			return msg
		}
	default:
		if msg := validateStatsTableRange(label+".evs", side.EVs, 0, 252, 0); msg != "" {
			return msg
		}
	}
	if msg := validateStatsTableRange(label+".ivs", side.IVs, 0, 31, 0); msg != "" {
		return msg
	}
	if msg := validateStatsTableRange(label+".boosts", side.Boosts, -6, 6, 0); msg != "" {
		return msg
	}
	if side.CurHP != nil && (*side.CurHP < 0 || *side.CurHP > 9999) {
		return fmt.Sprintf("%s.curHP 必须在 0..9999 之间", label)
	}
	if side.ToxicCounter < 0 || side.ToxicCounter > 15 {
		return fmt.Sprintf("%s.toxicCounter 必须在 0..15 之间", label)
	}
	if side.AlliesFainted != nil && (*side.AlliesFainted < 0 || *side.AlliesFainted > 5) {
		return fmt.Sprintf("%s.alliesFainted 必须在 0..5 之间", label)
	}

	if side.Gender < 0 || side.Gender > 3 {
		return fmt.Sprintf("%s.gender 必须在 0..3 之间", label)
	}
	if side.Status < 0 || side.Status > 6 {
		return fmt.Sprintf("%s.status 必须在 0..6 之间", label)
	}
	if side.TeraType != 0 && !isValidBattleType(side.TeraType, true) {
		return fmt.Sprintf("%s.teraType 不合法", label)
	}
	if side.BoostedStat != 0 && !isValidBoostedStat(side.BoostedStat) {
		return fmt.Sprintf("%s.boostedStat 不合法", label)
	}

	if side.Overrides != nil {
		if msg := validateStatsTableRange(label+".overrides.baseStats", side.Overrides.BaseStats, 1, 255, 0); msg != "" {
			return msg
		}
		if len(side.Overrides.Types) > 2 {
			return fmt.Sprintf("%s.overrides.types 最多包含 2 个属性", label)
		}
		for _, tid := range side.Overrides.Types {
			if !isValidBattleType(tid, false) {
				return fmt.Sprintf("%s.overrides.types 包含非法属性 ID", label)
			}
		}
	}
	return ""
}

func validateMoveCalcInput(move *service.MoveCalcInput) string {
	if _, ok := move.ID.Int(); !ok {
		return "move 必须提供有效的正整数 id"
	}
	if move.Hits != nil && (*move.Hits < 1 || *move.Hits > 10) {
		return "move.hits 必须在 1..10 之间"
	}
	if move.TimesUsed != nil && (*move.TimesUsed < 1 || *move.TimesUsed > 10) {
		return "move.timesUsed 必须在 1..10 之间"
	}
	if move.TimesUsedWithMetronome != nil && (*move.TimesUsedWithMetronome < 1 || *move.TimesUsedWithMetronome > 10) {
		return "move.timesUsedWithMetronome 必须在 1..10 之间"
	}
	if move.Overrides != nil {
		if move.Overrides.BasePower != nil && (*move.Overrides.BasePower < 0 || *move.Overrides.BasePower > 999) {
			return "move.overrides.basePower 必须在 0..999 之间"
		}
		if move.Overrides.Type != 0 && !isValidBattleType(move.Overrides.Type, true) {
			return "move.overrides.type 不合法"
		}
		if move.Overrides.Category < 0 || move.Overrides.Category > 3 {
			return "move.overrides.category 必须在 0..3 之间"
		}
	}
	return ""
}

func validateSideInput(label string, side *service.SideInput) string {
	if side == nil {
		return ""
	}
	if side.Spikes < 0 || side.Spikes > 3 {
		return fmt.Sprintf("%s.spikes 必须在 0..3 之间", label)
	}
	if side.IsSwitching < 0 || side.IsSwitching > 2 {
		return fmt.Sprintf("%s.isSwitching 必须在 0..2 之间", label)
	}
	return ""
}

func validateFieldCalcInput(field *service.FieldCalcInput) string {
	if field == nil {
		return ""
	}
	if field.GameType < 0 || field.GameType > 2 {
		return "field.gameType 必须在 0..2 之间"
	}
	if field.Weather < 0 || field.Weather > 8 {
		return "field.weather 必须在 0..8 之间"
	}
	if field.Terrain < 0 || field.Terrain > 4 {
		return "field.terrain 必须在 0..4 之间"
	}
	if msg := validateSideInput("field.attackerSide", field.AttackerSide); msg != "" {
		return msg
	}
	if msg := validateSideInput("field.defenderSide", field.DefenderSide); msg != "" {
		return msg
	}
	return ""
}

func (s *Server) handleBattleDamage(c *gin.Context) {
	if !s.battleDamageLimiter.allow(c.ClientIP()) {
		respondFail(c, CodeTooManyRequests, "计算请求过于频繁，请稍后重试")
		return
	}
	var input service.DamageCalcInput
	if err := c.ShouldBindJSON(&input); err != nil {
		if isMaxBytesErr(err) {
			respondFail(c, CodePayloadTooLarge, "请求体过大")
			return
		}
		respondFail(c, CodeInvalidParam, "请求体格式错误或字段类型不合法")
		return
	}
	if input.Generation == nil || input.Attacker == nil || input.Defender == nil || input.Move == nil {
		respondFail(c, CodeInvalidParam, "缺少必填字段：generation, attacker, defender, move")
		return
	}
	if *input.Generation < 0 || *input.Generation > 9 {
		respondFail(c, CodeInvalidParam, "generation 必须在 0..9 之间")
		return
	}
	if msg := validatePokemonCalcSide("attacker", input.Attacker, *input.Generation); msg != "" {
		respondFail(c, CodeInvalidParam, msg)
		return
	}
	if msg := validatePokemonCalcSide("defender", input.Defender, *input.Generation); msg != "" {
		respondFail(c, CodeInvalidParam, msg)
		return
	}
	if msg := validateMoveCalcInput(input.Move); msg != "" {
		respondFail(c, CodeInvalidParam, msg)
		return
	}
	if msg := validateFieldCalcInput(input.Field); msg != "" {
		respondFail(c, CodeInvalidParam, msg)
		return
	}

	result, err := s.svc.CalculateDamage(c.Request.Context(), input)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			respondFail(c, CodeServiceUnavailable, "伤害计算超时或已取消")
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			respondLoggedFail(c, CodeServiceUnavailable, "CalculateDamage", "伤害计算超时或已取消", err)
			return
		}
		if errors.Is(err, service.ErrBattleInternal) {
			respondInternalError(c, "CalculateDamage", err)
			return
		}
		respondLoggedFail(c, CodeBusinessError, "CalculateDamage", err.Error(), err)
		return
	}
	respondOK(c, result)
}

func (s *Server) handleBattleDamageQuick(c *gin.Context) {
	if !s.battleQuickLimiter.allow(c.ClientIP()) {
		respondFail(c, CodeTooManyRequests, "速算请求过于频繁，请稍后重试")
		return
	}
	var req service.QuickDamageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if isMaxBytesErr(err) {
			respondFail(c, CodePayloadTooLarge, "请求体过大")
			return
		}
		respondFail(c, CodeInvalidParam, "请求体必须是 JSON 对象")
		return
	}
	if req.Mode != "atk" && req.Mode != "def" {
		respondFail(c, CodeInvalidParam, "mode 必须是 atk 或 def")
		return
	}
	if req.SeasonID <= 0 {
		respondFail(c, CodeInvalidParam, "seasonId 必须是正整数")
		return
	}
	if req.Format != "double" && req.Format != "single" {
		respondFail(c, CodeInvalidParam, "format 必须是 double 或 single")
		return
	}
	if _, ok := req.PokemonID.Int(); !ok {
		respondFail(c, CodeInvalidParam, "pokemonId 必须是正整数")
		return
	}
	if req.FormID != "" {
		if _, ok := req.FormID.Int(); !ok {
			respondFail(c, CodeInvalidParam, "formId 必须是正整数")
			return
		}
	}
	if req.Limit < 0 || req.Limit > service.MaxQuickCalcLimit {
		respondFail(c, CodeInvalidParam, fmt.Sprintf("limit 必须在 1..%d 之间", service.MaxQuickCalcLimit))
		return
	}
	if req.Self != nil {
		if req.Self.NatureID != nil && (*req.Self.NatureID < 1 || *req.Self.NatureID > 25) {
			respondFail(c, CodeInvalidParam, "self.natureId 必须在 1..25 之间")
			return
		}
		if req.Self.AbilityID != nil && *req.Self.AbilityID != "" {
			if _, ok := req.Self.AbilityID.Int(); !ok {
				respondFail(c, CodeInvalidParam, "self.abilityId 必须是正整数")
				return
			}
		}
		if req.Self.ItemID != nil && *req.Self.ItemID != "" {
			if _, ok := req.Self.ItemID.Int(); !ok {
				respondFail(c, CodeInvalidParam, "self.itemId 必须是正整数")
				return
			}
		}
		if msg := validateStatsTableRange("self.sps", req.Self.SPs, 0, 32, 66); msg != "" {
			respondFail(c, CodeInvalidParam, msg)
			return
		}
		if req.Self.MoveIDs != nil {
			if len(*req.Self.MoveIDs) > service.MaxQuickSelfMoves {
				respondFail(c, CodeInvalidParam, fmt.Sprintf("self.moveIds 最多支持 %d 个招式", service.MaxQuickSelfMoves))
				return
			}
			for _, mid := range *req.Self.MoveIDs {
				if _, ok := mid.Int(); !ok {
					respondFail(c, CodeInvalidParam, "self.moveIds 中的招式 ID 必须是正整数")
					return
				}
			}
		}
	}

	result, err := s.svc.CalculateQuickDamage(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			respondFail(c, CodeServiceUnavailable, "速算超时或已取消")
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			respondLoggedFail(c, CodeServiceUnavailable, "CalculateQuickDamage", "速算超时或已取消", err)
			return
		}
		if errors.Is(err, service.ErrBattleInternal) {
			respondInternalError(c, "CalculateQuickDamage", err)
			return
		}
		respondLoggedFail(c, CodeBusinessError, "CalculateQuickDamage", err.Error(), err)
		return
	}
	respondOK(c, result)
}
