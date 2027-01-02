package api

import (
	"log"
	"net/http"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-gonic/gin"
)

// Unified business status codes returned inside HTTP 200 JSON envelopes (ARCH-08).
const (
	CodeOK                 = 0
	CodeInvalidParam       = 40000
	CodeNotFound           = 40400
	CodePayloadTooLarge    = 41300
	CodeBusinessError      = 42200
	CodeTooManyRequests    = 42900
	CodeInternalError      = 50000
	CodeServiceUnavailable = 50300
)

const (
	msgSuccess       = "success"
	msgInternalError = "服务内部异常，请稍后重试"

	// ctxBizCodeKey stores the non-zero envelope business code on gin.Context so
	// requestLoggerMiddleware can surface application failures alongside HTTP 200.
	ctxBizCodeKey = "localdex.biz_code"
)

// Envelope is the canonical three-field JSON response wrapper for all JSON API endpoints.
type Envelope struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

func respondOK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Envelope{
		Code: CodeOK,
		Msg:  msgSuccess,
		Data: data,
	})
}

func respondReadOK(c *gin.Context, data any) {
	c.Header("Cache-Control", "public, max-age=300, stale-while-revalidate=3600")
	respondOK(c, data)
}

func respondListOK[T any](c *gin.Context, items []T) {
	if items == nil {
		items = make([]T, 0)
	}
	respondReadOK(c, gin.H{"list": items})
}

func respondPaginated[T any](c *gin.Context, res service.Paginated[T], offset int, limit *int) {
	items := res.Items
	if items == nil {
		items = make([]T, 0)
	}
	payload := gin.H{"list": items}
	if limit != nil {
		payload["offset"] = offset
		payload["limit"] = *limit
		payload["hasMore"] = res.HasMore
		if res.Total != nil {
			payload["total"] = *res.Total
		}
	}
	respondReadOK(c, payload)
}

func respondFail(c *gin.Context, code int, msg string) {
	c.Set(ctxBizCodeKey, code)
	c.JSON(http.StatusOK, Envelope{
		Code: code,
		Msg:  msg,
		Data: nil,
	})
}

// respondLoggedFail logs non-internal operational failures (e.g., battle timeouts
// or business errors) server-side while returning the caller-provided client message.
func respondLoggedFail(c *gin.Context, code int, op, clientMsg string, err error) {
	log.Printf("[API] %s failed (code=%d %s %s): %v",
		op, code, c.Request.Method, truncateLogURI(c.Request.URL.RequestURI(), maxLogURIBytes), err)
	respondFail(c, code, clientMsg)
}

// respondInternalError logs detailed internal/DB errors server-side and returns
// a sanitized generic message to clients so schema or SQL details never leak.
func respondInternalError(c *gin.Context, op string, err error) {
	log.Printf("[API] %s failed (%s %s): %v",
		op, c.Request.Method, truncateLogURI(c.Request.URL.RequestURI(), maxLogURIBytes), err)
	respondFail(c, CodeInternalError, msgInternalError)
}
