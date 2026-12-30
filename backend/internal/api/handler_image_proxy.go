package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/imageproxy"
	"github.com/gin-gonic/gin"
)

const (
	imageProxyCacheHeader      = "public, max-age=2592000, immutable"
	imageProxyNotFoundCacheHdr = "public, max-age=60, s-maxage=300"
	imageProxyNoStoreCacheHdr  = "no-store"
	imageProxyCSPHeader        = "default-src 'none'; sandbox"
)

// etagMatches implements RFC 9110 weak comparison for If-None-Match headers,
// supporting "*", comma-separated ETag lists, and weak prefixes (W/"...").
func etagMatches(headerVal, etag string) bool {
	headerVal = strings.TrimSpace(headerVal)
	if headerVal == "" || etag == "" {
		return false
	}
	target := strings.TrimPrefix(etag, "W/")
	for _, part := range strings.Split(headerVal, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" {
			return true
		}
		if strings.TrimPrefix(cand, "W/") == target {
			return true
		}
	}
	return false
}

func ensureVaryOrigin(h http.Header) {
	for _, v := range h.Values("Vary") {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "Origin") {
				return
			}
		}
	}
	h.Add("Vary", "Origin")
}

func setImageProxyResponseHeaders(c *gin.Context, etag string) {
	c.Header("Cache-Control", imageProxyCacheHeader)
	c.Header("ETag", etag)
	c.Header("Content-Security-Policy", imageProxyCSPHeader)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "cross-origin")
	ensureVaryOrigin(c.Writer.Header())
}

func respondImageProxyError(c *gin.Context, statusCode int, msg string) {
	if statusCode == http.StatusNotFound {
		c.Header("Cache-Control", imageProxyNotFoundCacheHdr)
	} else {
		c.Header("Cache-Control", imageProxyNoStoreCacheHdr)
	}
	if c.Request.Method == http.MethodHead {
		c.Status(statusCode)
		return
	}
	c.JSON(statusCode, gin.H{"error": msg})
}

func mapImageProxyErrorStatus(err error) int {
	switch {
	case errors.Is(err, imageproxy.ErrInvalidURL):
		return http.StatusBadRequest
	case errors.Is(err, imageproxy.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, imageproxy.ErrTimeout):
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}

func (s *Server) handleImageProxy(c *gin.Context) {
	if !s.imgProxyLimiter.allow(c.ClientIP()) {
		respondImageProxyError(c, http.StatusTooManyRequests, "too many image proxy requests")
		return
	}

	rawURL := c.Query("url")
	res, err := s.imgProxy.Resolve(c.Request.Context(), rawURL)
	if err != nil {
		respondImageProxyError(c, mapImageProxyErrorStatus(err), err.Error())
		return
	}

	if etagMatches(c.GetHeader("If-None-Match"), res.ETag) {
		setImageProxyResponseHeaders(c, res.ETag)
		c.Status(http.StatusNotModified)
		return
	}

	if c.Request.Method == http.MethodHead {
		setImageProxyResponseHeaders(c, res.ETag)
		c.Header("Content-Type", res.ContentType)
		c.Header("Content-Length", strconv.FormatInt(res.Size, 10))
		c.Status(http.StatusOK)
		return
	}

	rc, contentType, err := res.Open()
	if err != nil && errors.Is(err, imageproxy.ErrCacheStale) {
		// Disk entry was evicted or corrupted between Resolve and Open; re-fetch once transparently.
		res, err = s.imgProxy.Resolve(c.Request.Context(), rawURL)
		if err == nil {
			rc, contentType, err = res.Open()
		}
	}
	if err != nil {
		respondImageProxyError(c, mapImageProxyErrorStatus(err), err.Error())
		return
	}
	defer rc.Close()

	setImageProxyResponseHeaders(c, res.ETag)
	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(res.Size, 10))
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}
