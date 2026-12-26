package api

import (
	"fmt"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

func (s *Server) handleResolveNames(c *gin.Context) {
	var req service.ResolveNamesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		if isMaxBytesErr(err) {
			respondFail(c, CodePayloadTooLarge, "请求体过大")
			return
		}
		respondFail(c, CodeInvalidParam, "请求体必须是 JSON 对象")
		return
	}
	if len(req.Pokemon) > maxResolveArrayItems ||
		len(req.Items) > maxResolveArrayItems ||
		len(req.Abilities) > maxResolveArrayItems ||
		len(req.Moves) > maxResolveArrayItems {
		respondFail(c, CodeInvalidParam, fmt.Sprintf("单次解析各类条目最多支持 %d 条", maxResolveArrayItems))
		return
	}

	res, err := s.svc.ResolveNames(c.Request.Context(), req)
	if err != nil {
		respondInternalError(c, "ResolveNames", err)
		return
	}
	respondOK(c, res)
}
