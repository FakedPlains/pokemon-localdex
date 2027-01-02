package api

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

var validPokemonTypeNames = map[string]struct{}{
	"一般":  {},
	"火":   {},
	"水":   {},
	"电":   {},
	"草":   {},
	"冰":   {},
	"格斗":  {},
	"毒":   {},
	"地面":  {},
	"飞行":  {},
	"超能力": {},
	"虫":   {},
	"岩石":  {},
	"幽灵":  {},
	"龙":   {},
	"恶":   {},
	"钢":   {},
	"妖精":  {},
}

var validMoveCategories = map[string]struct{}{
	"物理": {},
	"特殊": {},
	"变化": {},
}

var validLearnMethods = map[string]struct{}{
	"level-up":      {},
	"tm":            {},
	"hm":            {},
	"egg":           {},
	"tutor":         {},
	"event":         {},
	"evolution":     {},
	"pre-evolution": {},
	"form-change":   {},
	"other":         {},
}

func isValidGeneration(gen int) bool {
	return (gen >= 1 && gen <= 20) || gen == 99
}

func parseOptionalIntQuery(c *gin.Context, key, label string) (*int, string) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil, ""
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return nil, fmt.Sprintf("%s 须为整数", label)
	}
	return &n, ""
}

func parseOptionalPosIntQuery(c *gin.Context, key, label string) (*int, string) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil, ""
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return nil, fmt.Sprintf("%s 须为正整数", label)
	}
	return &n, ""
}

func parseOptionalGenerationQuery(c *gin.Context, key string) (*int, string) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil, ""
	}
	n, err := strconv.Atoi(raw)
	if err != nil || !isValidGeneration(n) {
		return nil, "generation 须为有效世代编号"
	}
	return &n, ""
}

func parseOptionalTextQuery(c *gin.Context, key, label string, maxRunes int) (string, string) {
	val := strings.TrimSpace(c.Query(key))
	if maxRunes > 0 && utf8.RuneCountInString(val) > maxRunes {
		return "", fmt.Sprintf("%s 不能超过 %d 个字符", label, maxRunes)
	}
	return val, ""
}

func parseOptionalTypeQuery(c *gin.Context, key string) (string, string) {
	val := strings.TrimSpace(c.Query(key))
	if val == "" {
		return "", ""
	}
	if _, ok := validPokemonTypeNames[val]; !ok {
		return "", "type 须为有效的中文属性名"
	}
	return val, ""
}

func parseOptionalMoveCategoryQuery(c *gin.Context, key string) (string, string) {
	val := strings.TrimSpace(c.Query(key))
	if val == "" {
		return "", ""
	}
	if _, ok := validMoveCategories[val]; !ok {
		return "", "category 仅支持 物理、特殊 或 变化"
	}
	return val, ""
}

func parseOptionalLearnMethodQuery(c *gin.Context, key string) (string, string) {
	val := strings.TrimSpace(c.Query(key))
	if val == "" {
		return "", ""
	}
	if _, ok := validLearnMethods[val]; !ok {
		return "", "method 须为有效的学习方式"
	}
	return val, ""
}

func parseBattleFormatQuery(c *gin.Context, key, defaultVal string) (string, string) {
	val := strings.TrimSpace(c.Query(key))
	if val == "" {
		return defaultVal, ""
	}
	if val != "double" && val != "single" {
		return "", "format 仅支持 double 或 single"
	}
	return val, ""
}

func parseDefaultListPagination(c *gin.Context) (*int, int, string) {
	rawLimit, errMsg := parseOptionalIntQuery(c, "limit", "limit")
	if errMsg != "" {
		return nil, 0, errMsg
	}
	rawOffset, errMsg := parseOptionalIntQuery(c, "offset", "offset")
	if errMsg != "" {
		return nil, 0, errMsg
	}
	offset := 0
	if rawOffset != nil {
		offset = clampOffset(*rawOffset)
	}
	return clampDefaultListLimit(rawLimit), offset, ""
}
