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

type battleDamageBatchRequest struct {
	Items []service.DamageCalcInput `json:"items"`
}

func isMaxBytesErr(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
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
	if input.Attacker.PokemonID == "" && strings.TrimSpace(input.Attacker.Name) == "" {
		respondFail(c, CodeInvalidParam, "attacker 必须提供 pokemonId 或 name")
		return
	}
	if input.Defender.PokemonID == "" && strings.TrimSpace(input.Defender.Name) == "" {
		respondFail(c, CodeInvalidParam, "defender 必须提供 pokemonId 或 name")
		return
	}
	if input.Move.ID == "" && strings.TrimSpace(input.Move.Name) == "" {
		respondFail(c, CodeInvalidParam, "move 必须提供 id 或 name")
		return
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

func (s *Server) handleBattleDamageBatch(c *gin.Context) {
	var req battleDamageBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if isMaxBytesErr(err) {
			respondFail(c, CodePayloadTooLarge, "请求体过大")
			return
		}
		respondFail(c, CodeInvalidParam, "请求体必须是 JSON 对象")
		return
	}
	if len(req.Items) == 0 {
		respondFail(c, CodeInvalidParam, "items 不能为空")
		return
	}
	if len(req.Items) > service.MaxBattleBatchSize {
		respondFail(c, CodeInvalidParam, fmt.Sprintf("单次批量计算最多支持 %d 条", service.MaxBattleBatchSize))
		return
	}

	results, err := s.svc.CalculateDamageBatch(c.Request.Context(), req.Items)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			respondFail(c, CodeServiceUnavailable, "批量伤害计算超时或已取消")
			return
		}
		if errors.Is(err, service.ErrBattleInternal) {
			respondInternalError(c, "CalculateDamageBatch", err)
			return
		}
		respondFail(c, CodeBusinessError, err.Error())
		return
	}
	if results == nil {
		results = make([]service.DamageCalcBatchItemResult, 0)
	}
	respondOK(c, gin.H{"list": results})
}
