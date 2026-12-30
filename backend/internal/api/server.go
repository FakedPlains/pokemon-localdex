package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/imageproxy"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

const (
	maxJSONRequestBodyBytes = 2 << 20 // 2 MiB
	maxListLimit            = 200
	maxResolveArrayItems    = 200
)

type Server struct {
	svc             *service.Service
	imgProxy        *imageproxy.Proxy
	imgProxyLimiter *ipRateLimiter
	engine          *gin.Engine
}

type Config struct {
	ImageProxy          *imageproxy.Proxy // optional; nil creates a default env-configured proxy
	ImageProxyRateLimit int               // requests/sec per IP; 0 uses env/default, <0 disables
	AllowedOrigins      []string
	TrustedProxies      []string // CIDR/IP list for Gin SetTrustedProxies; empty disables proxy header trust
}

func normalizeTrustedProxies(raw []string) []string {
	var proxies []string
	for _, item := range raw {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		proxies = append(proxies, v)
	}
	return proxies
}

func normalizeAllowedOrigins(raw []string) []string {
	var origins []string
	for _, item := range raw {
		v := strings.TrimSpace(item)
		if v == "" {
			continue
		}
		if v == "*" {
			return nil
		}
		origins = append(origins, strings.TrimRight(v, "/"))
	}
	return origins
}

func NewServer(svc *service.Service, cfg Config) *Server {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	trusted := normalizeTrustedProxies(cfg.TrustedProxies)
	if len(trusted) == 0 {
		// Default to trusting no proxies so spoofed X-Forwarded-For headers cannot
		// bypass per-IP rate limiting when exposed directly or running locally.
		if err := engine.SetTrustedProxies(nil); err != nil {
			log.Printf("[API] Warning: failed to disable trusted proxies: %v", err)
		}
	} else if err := engine.SetTrustedProxies(trusted); err != nil {
		log.Printf("[API] Warning: invalid TRUSTED_PROXIES %v (%v); falling back to trusting none", trusted, err)
		_ = engine.SetTrustedProxies(nil)
	}
	engine.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		log.Printf("[API] panic recovered (%s %s): %v", c.Request.Method, c.Request.URL.RequestURI(), recovered)
		respondFail(c, CodeInternalError, msgInternalError)
		c.Abort()
	}))
	engine.Use(requestLoggerMiddleware())
	engine.Use(maxBodyBytesMiddleware(maxJSONRequestBodyBytes))

	corsCfg := cors.Config{
		AllowMethods: []string{"GET", "HEAD", "POST", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept"},
		MaxAge:       12 * time.Hour,
	}
	if allowed := normalizeAllowedOrigins(cfg.AllowedOrigins); len(allowed) == 0 {
		corsCfg.AllowAllOrigins = true
	} else {
		corsCfg.AllowOrigins = allowed
	}
	engine.Use(cors.New(corsCfg))

	engine.Use(gzip.Gzip(
		gzip.BestSpeed,
		gzip.WithExcludedExtensions([]string{
			".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico",
		}),
		gzip.WithExcludedPaths([]string{
			"/image-proxy",
			"/api/image-proxy",
		}),
	))

	imgProxy := cfg.ImageProxy
	if imgProxy == nil {
		imgProxy = imageproxy.New(imageproxy.Config{})
	}
	s := &Server{
		svc:             svc,
		imgProxy:        imgProxy,
		imgProxyLimiter: newIPRateLimiter(resolveImageProxyRateLimit(cfg.ImageProxyRateLimit)),
		engine:          engine,
	}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	mount := func(g *gin.RouterGroup) {
		g.GET("/health", s.handleHealth)

		// Pokemon (grouped under /:id to avoid httprouter static/wildcard sibling conflict)
		poke := g.Group("/pokemon")
		{
			poke.GET("", s.handleListPokemon)
			poke.GET("/:id", s.handlePokemonDispatch)
			poke.GET("/:id/:action", s.handlePokemonActionDispatch)
			poke.GET("/:id/:action/:tail", s.handlePokemonTailDispatch)
		}

		// Champions
		g.GET("/champions/seasons", s.handleListChampionsSeasons)
		g.GET("/champions/seasons/:id/rules", s.handleGetChampionsSeasonRules)

		// Items
		items := g.Group("/items")
		{
			items.GET("", s.handleListItems)
			items.GET("/:id", s.handleGetItem)
			items.GET("/:id/position", s.handleItemPosition)
		}

		// Moves
		moves := g.Group("/moves")
		{
			moves.GET("", s.handleListMoves)
			moves.GET("/:id", s.handleGetMove)
			moves.GET("/:id/position", s.handleMovePosition)
			moves.GET("/:id/pokemon", s.handlePokemonByMove)
		}

		// Abilities
		abilities := g.Group("/abilities")
		{
			abilities.GET("", s.handleListAbilities)
			abilities.GET("/:id", s.handleGetAbility)
			abilities.GET("/:id/position", s.handleAbilityPosition)
			abilities.GET("/:id/pokemon", s.handlePokemonByAbility)
		}

		// Field Effects
		fe := g.Group("/field-effects")
		{
			fe.GET("", s.handleListFieldEffects)
			fe.GET("/:id", s.handleGetFieldEffect)
		}

		// Battle
		g.POST("/battle/damage", s.handleBattleDamage)
		g.POST("/battle/damage/batch", s.handleBattleDamageBatch)

		// Name Resolution
		g.POST("/resolve-names", s.handleResolveNames)

		// Image Proxy (for 52Poke CDN hotlink protection)
		g.GET("/image-proxy", s.handleImageProxy)
		g.HEAD("/image-proxy", s.handleImageProxy)
	}

	mount(s.engine.Group(""))
	mount(s.engine.Group("/api"))

	// Pure API server: return unified JSON envelope for unknown routes (ARCH-08).
	s.engine.NoRoute(func(c *gin.Context) {
		respondFail(c, CodeNotFound, "接口不存在")
	})
}

func (s *Server) Handler() http.Handler {
	return s.engine
}

func (s *Server) Engine() *gin.Engine {
	return s.engine
}

func maxBodyBytesMiddleware(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && (c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPut || c.Request.Method == http.MethodPatch) {
			if c.Request.ContentLength > limit {
				respondFail(c, CodePayloadTooLarge, "请求体过大")
				c.Abort()
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

func clampListLimit(limit *int) *int {
	if limit == nil {
		return nil
	}
	v := *limit
	if v <= 0 {
		v = 1
	} else if v > maxListLimit {
		v = maxListLimit
	}
	return &v
}

func clampOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}

func requestLoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		path := c.Request.URL.Path
		if path != "/health" && path != "/api/health" {
			log.Printf("[API] %s %s %d %s",
				c.Request.Method,
				c.Request.URL.RequestURI(),
				c.Writer.Status(),
				time.Since(start).Round(time.Microsecond),
			)
		}
	}
}

func queryInt(c *gin.Context, key string) *int {
	v := c.Query(key)
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil
	}
	return &n
}

func queryIntDefault(c *gin.Context, key string, def int) int {
	if p := queryInt(c, key); p != nil {
		return *p
	}
	return def
}
