package api

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
)

type Server struct {
	svc      *service.Service
	imgProxy *imageProxy
	engine   *gin.Engine
}

type Config struct {
	ImageCacheDir    string
	ImageProxyClient *http.Client
	AllowedOrigins   []string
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
	engine.Use(gin.Recovery())
	engine.Use(requestLoggerMiddleware())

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

	s := &Server{
		svc:      svc,
		imgProxy: newImageProxy(cfg.ImageCacheDir, cfg.ImageProxyClient),
		engine:   engine,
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

		// Search & Name Resolution
		g.GET("/search", s.handleGlobalSearch)
		g.POST("/resolve-names", s.handleResolveNames)

		// Image Proxy (for 52Poke CDN hotlink protection)
		g.GET("/image-proxy", s.handleImageProxy)
		g.HEAD("/image-proxy", s.handleImageProxy)
	}

	mount(s.engine.Group(""))
	mount(s.engine.Group("/api"))

	// Pure API server: return JSON 404 for unknown routes (frontend SPA is deployed separately)
	s.engine.NoRoute(func(c *gin.Context) {
		respondError(c, http.StatusNotFound, "Not Found")
	})
}

func (s *Server) Handler() http.Handler {
	return s.engine
}

func (s *Server) Engine() *gin.Engine {
	return s.engine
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

func respondReadJSON(c *gin.Context, payload any) {
	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, payload)
}

func respondError(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}

func respondPaginated[T any](c *gin.Context, res service.Paginated[T], offset int, limit *int) {
	if limit == nil {
		respondReadJSON(c, gin.H{"data": res.Items})
		return
	}
	body := gin.H{
		"data":    res.Items,
		"offset":  offset,
		"limit":   *limit,
		"hasMore": res.HasMore,
	}
	if res.Total != nil {
		body["total"] = *res.Total
	}
	respondReadJSON(c, body)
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
