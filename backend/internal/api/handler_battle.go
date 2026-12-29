package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func isMaxBytesErr(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

func validatePokemonCalcSide(label string, side *service.PokemonCalcInput) string {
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
	return ""
}

func validateSPsTable(tbl *service.BattleStatsTable) string {
	if tbl == nil {
		return ""
	}
	checks := []*int{tbl.HP, tbl.Atk, tbl.Def, tbl.SpA, tbl.SpD, tbl.Spe}
	for _, v := range checks {
		if v != nil && (*v < 0 || *v > 32) {
			return "self.sps 单项数值必须在 0..32 之间"
		}
	}
	return ""
}

func (s *Server) handleBattleDamage(c *gin.Context) {
	var input service.DamageCalcInput
	if err := c.ShouldBindJSON(&input); err != nil {
		if isMaxBytesErr(err) {
			respondFail(c, CodePayloadTooLarge, "请求体过大")
			return
		}
		respondFail(c, CodeInvalidParam, "请求体必须是 JSON 对象")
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
	if msg := validatePokemonCalcSide("attacker", input.Attacker); msg != "" {
		respondFail(c, CodeInvalidParam, msg)
		return
	}
	if msg := validatePokemonCalcSide("defender", input.Defender); msg != "" {
		respondFail(c, CodeInvalidParam, msg)
		return
	}
	if _, ok := input.Move.ID.Int(); !ok {
		respondFail(c, CodeInvalidParam, "move 必须提供有效的正整数 id")
		return
	}
	if input.Field != nil && input.Field.GameType != "" {
		if !strings.EqualFold(input.Field.GameType, "singles") && !strings.EqualFold(input.Field.GameType, "doubles") {
			respondFail(c, CodeInvalidParam, "field.gameType 仅支持 singles 或 doubles")
			return
		}
	}

	result, err := s.svc.CalculateDamage(c.Request.Context(), input)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			respondFail(c, CodeServiceUnavailable, "伤害计算超时或已取消")
			return
		}
		if errors.Is(err, service.ErrBattleInternal) {
			respondInternalError(c, "CalculateDamage", err)
			return
		}
		respondFail(c, CodeBusinessError, err.Error())
		return
	}
	respondOK(c, result)
}

func (s *Server) handleBattleDamageQuick(c *gin.Context) {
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
		if msg := validateSPsTable(req.Self.SPs); msg != "" {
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
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			respondFail(c, CodeServiceUnavailable, "速算超时或已取消")
			return
		}
		if errors.Is(err, service.ErrBattleInternal) {
			respondInternalError(c, "CalculateQuickDamage", err)
			return
		}
		respondFail(c, CodeBusinessError, err.Error())
		return
	}
	respondOK(c, result)
}
