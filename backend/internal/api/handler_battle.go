package api

import (
	"net/http"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleBattleDamage(c *gin.Context) {
	var input service.DamageCalcInput
	if err := c.ShouldBindJSON(&input); err != nil {
		respondError(c, http.StatusBadRequest, "请求体必须是 JSON 对象")
		return
	}
	if input.Generation == nil || input.Attacker == nil || input.Defender == nil || input.Move == nil {
		respondError(c, http.StatusBadRequest, "缺少必填字段：generation, attacker, defender, move")
		return
	}
	if input.Attacker.PokemonID == "" && strings.TrimSpace(input.Attacker.Name) == "" {
		respondError(c, http.StatusBadRequest, "attacker 必须提供 pokemonId 或 name")
		return
	}
	if input.Defender.PokemonID == "" && strings.TrimSpace(input.Defender.Name) == "" {
		respondError(c, http.StatusBadRequest, "defender 必须提供 pokemonId 或 name")
		return
	}
	if input.Move.ID == "" && strings.TrimSpace(input.Move.Name) == "" {
		respondError(c, http.StatusBadRequest, "move 必须提供 id 或 name")
		return
	}

	result, err := s.svc.CalculateDamage(c.Request.Context(), input)
	if err != nil {
		respondError(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}
