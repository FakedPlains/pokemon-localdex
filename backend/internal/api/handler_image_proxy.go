package api

import (
	"context"
	"errors"
	"io"
	"log"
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
	msgImageProxyNotFound      = "upstream image not found"
	msgImageProxyUpstreamError = "upstream image fetch failed"
	msgImageProxyTimeout       = "image proxy timeout"
)

var errImageProxyRateLimited = errors.New("image proxy rate limited")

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
	c.Header("X-Content-Type-Options", "nosniff")
	if statusCode == http.StatusNotFound {
		c.Header("Cache-Control", imageProxyNotFoundCacheHdr)
		// Publicly cacheable 404 responses must carry Vary: Origin so non-CORS misses
		// cannot poison CDN caches for cross-origin requests under ALLOWED_ORIGINS allowlists.
		ensureVaryOrigin(c.Writer.Header())
	} else {
		c.Header("Cache-Control", imageProxyNoStoreCacheHdr)
	}
	if c.Request.Method == http.MethodHead {
		c.Status(statusCode)
		return
	}
	c.JSON(statusCode, gin.H{"error": msg})
}

func mapImageProxyError(err error) (statusCode int, clientMsg string) {
	switch {
	case errors.Is(err, imageproxy.ErrInvalidURL):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, imageproxy.ErrNotFound):
		return http.StatusNotFound, msgImageProxyNotFound
	case errors.Is(err, imageproxy.ErrTimeout):
		return http.StatusGatewayTimeout, msgImageProxyTimeout
	default:
		return http.StatusBadGateway, msgImageProxyUpstreamError
	}
}

func respondImageProxyResolvedError(c *gin.Context, rawURL string, err error) {
	statusCode, clientMsg := mapImageProxyError(err)
	// Log detailed internal/upstream errors server-side while suppressing noisy logs
	// when the client itself cancelled/disconnected mid-request.
	if statusCode >= http.StatusBadGateway && !errors.Is(err, context.Canceled) && c.Request.Context().Err() == nil {
		log.Printf("[ImageProxy] %d (%s): %v", statusCode, truncateLogURI(rawURL, maxLogURIBytes), err)
	}
	respondImageProxyError(c, statusCode, clientMsg)
}

func (s *Server) handleImageProxy(c *gin.Context) {
	clientIP := c.ClientIP()
	if !s.imgProxyHitLimiter.allow(clientIP) {
		respondImageProxyError(c, http.StatusTooManyRequests, "too many image proxy requests")
		return
	}

	rawURL := c.Query("url")
	missGate := func() error {
		if !s.imgProxyLimiter.allow(clientIP) {
			return errImageProxyRateLimited
		}
		return nil
	}

	res, err := s.imgProxy.ResolveWithMissGate(c.Request.Context(), rawURL, missGate)
	if err != nil {
		if errors.Is(err, errImageProxyRateLimited) {
			respondImageProxyError(c, http.StatusTooManyRequests, "too many image proxy requests")
			return
		}
		respondImageProxyResolvedError(c, rawURL, err)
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

	rc, contentType, size, err := res.Open()
	if err != nil && errors.Is(err, imageproxy.ErrCacheStale) {
		// Disk entry was evicted or corrupted between Resolve and Open; re-fetch once transparently.
		res, err = s.imgProxy.ResolveWithMissGate(c.Request.Context(), rawURL, missGate)
		if err == nil {
			rc, contentType, size, err = res.Open()
		}
	}
	if err != nil {
		if errors.Is(err, errImageProxyRateLimited) {
			respondImageProxyError(c, http.StatusTooManyRequests, "too many image proxy requests")
			return
		}
		respondImageProxyResolvedError(c, rawURL, err)
		return
	}
	defer rc.Close()

	setImageProxyResponseHeaders(c, res.ETag)
	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(size, 10))
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}
