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

var (
	weatherInputAliases = map[string]string{
		"sun":            "sun",
		"rain":           "rain",
		"sand":           "sand",
		"sandstorm":      "sand",
		"snow":           "snow",
		"hail":           "hail",
		"harshsunlight":  "harshSunlight",
		"harsh sunshine": "harshSunlight",
		"harsh_sunlight": "harshSunlight",
		"heavyrain":      "heavyRain",
		"heavy rain":     "heavyRain",
		"heavy_rain":     "heavyRain",
		"strongwinds":    "strongWinds",
		"strong winds":   "strongWinds",
		"strong_winds":   "strongWinds",
	}

	terrainInputAliases = map[string]string{
		"electric": "electric",
		"grassy":   "grassy",
		"misty":    "misty",
		"psychic":  "psychic",
	}

	statusInputAliases = map[string]string{
		"brn":            "brn",
		"burn":           "brn",
		"烧伤":             "brn",
		"par":            "par",
		"paralysis":      "par",
		"麻痹":             "par",
		"psn":            "psn",
		"poison":         "psn",
		"中毒":             "psn",
		"tox":            "tox",
		"badly poisoned": "tox",
		"剧毒":             "tox",
		"slp":            "slp",
		"sleep":          "slp",
		"睡眠":             "slp",
		"frz":            "frz",
		"freeze":         "frz",
		"冰冻":             "frz",
	}

	typeInputAliases = map[string]string{
		"一般": "Normal", "normal": "Normal",
		"火": "Fire", "fire": "Fire",
		"水": "Water", "water": "Water",
		"电": "Electric", "electric": "Electric",
		"草": "Grass", "grass": "Grass",
		"冰": "Ice", "ice": "Ice",
		"格斗": "Fighting", "fighting": "Fighting",
		"毒": "Poison", "poison": "Poison",
		"地面": "Ground", "ground": "Ground",
		"飞行": "Flying", "flying": "Flying",
		"超能力": "Psychic", "psychic": "Psychic",
		"虫": "Bug", "bug": "Bug",
		"岩石": "Rock", "rock": "Rock",
		"幽灵": "Ghost", "ghost": "Ghost",
		"龙": "Dragon", "dragon": "Dragon",
		"恶": "Dark", "dark": "Dark",
		"钢": "Steel", "steel": "Steel",
		"妖精": "Fairy", "fairy": "Fairy",
		"星晶": "Stellar", "stellar": "Stellar",
	}

	moveCategoryAliases = map[string]string{
		"物理": "Physical", "physical": "Physical",
		"特殊": "Special", "special": "Special",
		"变化": "Status", "status": "Status",
	}

	validBoostedStats = map[string]bool{
		"auto": true, "atk": true, "def": true, "spa": true, "spd": true, "spe": true,
	}
)

func isMaxBytesErr(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

func normalizeOptionalAlias(raw string, aliases map[string]string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "none") {
		return "", true
	}
	if canonical, ok := aliases[strings.ToLower(trimmed)]; ok {
		return canonical, true
	}
	if canonical, ok := aliases[trimmed]; ok {
		return canonical, true
	}
	return "", false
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

	if side.Gender != "" {
		g := strings.ToUpper(strings.TrimSpace(side.Gender))
		if g != "M" && g != "F" && g != "N" {
			return fmt.Sprintf("%s.gender 仅支持 M、F 或 N", label)
		}
		side.Gender = g
	}
	if normStatus, ok := normalizeOptionalAlias(side.Status, statusInputAliases); !ok {
		return fmt.Sprintf("%s.status 不合法", label)
	} else {
		side.Status = normStatus
	}
	if normTera, ok := normalizeOptionalAlias(side.TeraType, typeInputAliases); !ok {
		return fmt.Sprintf("%s.teraType 不合法", label)
	} else {
		side.TeraType = normTera
	}
	if side.BoostedStat != "" {
		bs := strings.ToLower(strings.TrimSpace(side.BoostedStat))
		if !validBoostedStats[bs] {
			return fmt.Sprintf("%s.boostedStat 不合法", label)
		}
		side.BoostedStat = bs
	}

	if side.Overrides != nil {
		if msg := validateStatsTableRange(label+".overrides.baseStats", side.Overrides.BaseStats, 1, 255, 0); msg != "" {
			return msg
		}
		if len(side.Overrides.Types) > 2 {
			return fmt.Sprintf("%s.overrides.types 最多包含 2 个属性", label)
		}
		for i, rawType := range side.Overrides.Types {
			normType, ok := normalizeOptionalAlias(rawType, typeInputAliases)
			if !ok || normType == "" || normType == "Stellar" {
				return fmt.Sprintf("%s.overrides.types 包含非法属性", label)
			}
			side.Overrides.Types[i] = normType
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
		if normType, ok := normalizeOptionalAlias(move.Overrides.Type, typeInputAliases); !ok {
			return "move.overrides.type 不合法"
		} else {
			move.Overrides.Type = normType
		}
		if normCat, ok := normalizeOptionalAlias(move.Overrides.Category, moveCategoryAliases); !ok {
			return "move.overrides.category 仅支持物理、特殊或变化"
		} else {
			move.Overrides.Category = normCat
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
	if side.IsSwitching != "" {
		sw := strings.ToLower(strings.TrimSpace(side.IsSwitching))
		if sw != "in" && sw != "out" {
			return fmt.Sprintf("%s.isSwitching 仅支持 in 或 out", label)
		}
		side.IsSwitching = sw
	}
	return ""
}

func validateFieldCalcInput(field *service.FieldCalcInput) string {
	if field == nil {
		return ""
	}
	if field.GameType != "" {
		switch strings.ToLower(strings.TrimSpace(field.GameType)) {
		case "singles":
			field.GameType = "singles"
		case "doubles":
			field.GameType = "doubles"
		default:
			return "field.gameType 仅支持 singles 或 doubles"
		}
	}
	if normWeather, ok := normalizeOptionalAlias(field.Weather, weatherInputAliases); !ok {
		return "field.weather 不合法"
	} else {
		field.Weather = normWeather
	}
	if normTerrain, ok := normalizeOptionalAlias(field.Terrain, terrainInputAliases); !ok {
		return "field.terrain 不合法"
	} else {
		field.Terrain = normTerrain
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
