package api

import (
	"log"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/fakedplains/pokemon-localdex/internal/imageproxy"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

const (
	maxJSONRequestBodyBytes = 2 << 20 // 2 MiB
	defaultListLimit        = 40
	maxListLimit            = 200
	maxLearnsetLimit        = 500
	maxQueryTextRunes       = 100
	maxCategoryTextRunes    = 50
	maxResolveArrayItems    = 200
	maxLogURIBytes          = 256
)

var setGinModeOnce sync.Once

type Server struct {
	svc                 *service.Service
	imgProxy            *imageproxy.Proxy
	imgProxyLimiter     *ipRateLimiter // strict per-IP budget for cold upstream misses
	imgProxyHitLimiter  *ipRateLimiter // wider per-IP budget for disk/negative cache hits
	battleDamageLimiter *ipRateLimiter // per-IP budget for POST /battle/damage
	battleQuickLimiter  *ipRateLimiter // stricter per-IP budget for POST /battle/damage/quick (up to 64 evals)
	engine              *gin.Engine
}

type Config struct {
	ImageProxy            *imageproxy.Proxy // optional; nil creates a default env-configured proxy
	ImageProxyRateLimit   int               // requests/sec per IP; 0 uses env/default, <0 disables
	BattleDamageRateLimit int               // requests/sec per IP for /battle/damage; 0 uses env/default, <0 disables
	BattleQuickRateLimit  int               // requests/sec per IP for /battle/damage/quick; 0 uses env/default, <0 disables
	AllowedOrigins        []string
	TrustedProxies        []string // CIDR/IP list for Gin SetTrustedProxies; empty disables proxy header trust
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
	setGinModeOnce.Do(func() {
		gin.SetMode(gin.ReleaseMode)
	})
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
	// Mount requestLogger outside CustomRecovery so panicked requests still emit
	// standard access logs with status code and duration.
	engine.Use(requestLoggerMiddleware())
	engine.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		log.Printf("[API] panic recovered (%s %s): %v\n%s",
			c.Request.Method,
			truncateLogURI(c.Request.URL.RequestURI(), maxLogURIBytes),
			recovered,
			debug.Stack(),
		)
		// Never append a JSON error envelope after streaming binary bytes have already started.
		if !c.Writer.Written() {
			respondFail(c, CodeInternalError, msgInternalError)
		}
		c.Abort()
	}))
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
		imgProxy = imageproxy.New(imageproxy.Config{
			CacheDir: strings.TrimSpace(os.Getenv("IMAGE_CACHE_DIR")),
		})
	}
	missRate := resolveImageProxyRateLimit(cfg.ImageProxyRateLimit)
	hitRate := 0
	if missRate > 0 {
		hitRate = missRate * imageProxyHitRateMultiplier
	}
	battleDamageRate := resolveBattleDamageRateLimit(cfg.BattleDamageRateLimit)
	battleQuickRate := resolveBattleQuickRateLimit(cfg.BattleQuickRateLimit)
	s := &Server{
		svc:                 svc,
		imgProxy:            imgProxy,
		imgProxyLimiter:     newIPRateLimiter(missRate),
		imgProxyHitLimiter:  newIPRateLimiter(hitRate),
		battleDamageLimiter: newIPRateLimiter(battleDamageRate),
		battleQuickLimiter:  newIPRateLimiter(battleQuickRate),
		engine:              engine,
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
		g.GET("/champions/seasons/:id/speed-meta", s.handleGetChampionsSpeedMeta)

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
		g.POST("/battle/damage/quick", s.handleBattleDamageQuick)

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

// clampDefaultListLimit bounds catalog and reverse-lookup list endpoints so omitting
// limit falls back to defaultListLimit (40) instead of scanning and serializing the full table.
func clampDefaultListLimit(limit *int) *int {
	if limit == nil {
		v := defaultListLimit
		return &v
	}
	return clampListLimit(limit)
}

func clampLearnsetLimit(limit *int) *int {
	if limit == nil {
		return nil
	}
	v := *limit
	if v <= 0 {
		v = 1
	} else if v > maxLearnsetLimit {
		v = maxLearnsetLimit
	}
	return &v
}

func clampOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}

func truncateLogURI(raw string, maxBytes int) string {
	truncated := false
	s := raw
	if maxBytes > 0 && len(s) > maxBytes {
		cut := maxBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
		truncated = true
	}
	clean := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' {
			return ' '
		}
		return r
	}, s)
	if truncated {
		return clean + "...(truncated)"
	}
	return clean
}

func requestLoggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		path := c.Request.URL.Path
		if path != "/health" && path != "/api/health" {
			uri := truncateLogURI(c.Request.URL.RequestURI(), maxLogURIBytes)
			dur := time.Since(start).Round(time.Microsecond)
			if rawCode, ok := c.Get(ctxBizCodeKey); ok {
				if bizCode, ok := rawCode.(int); ok && bizCode != CodeOK {
					log.Printf("[API] %s %s %d code=%d %s",
						c.Request.Method, uri, c.Writer.Status(), bizCode, dur,
					)
					return
				}
			}
			log.Printf("[API] %s %s %d %s",
				c.Request.Method, uri, c.Writer.Status(), dur,
			)
		}
	}
}
