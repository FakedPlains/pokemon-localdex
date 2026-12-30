package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/api"
	"github.com/fakedplains/pokemon-localdex/internal/imageproxy"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"github.com/spf13/cobra"
)

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	utils.InitShanghaiLocal()

	var host, port, databaseURL, imageCacheDir, allowedOrigins, trustedProxies string

	rootCmd := &cobra.Command{
		Use:   "localdex-api",
		Short: "Pokemon LocalDex Go HTTP API Server (Gin + GORM + PostgreSQL)",
		RunE: func(cmd *cobra.Command, args []string) error {
			dbTarget := strings.TrimSpace(databaseURL)
			if dbTarget == "" {
				return fmt.Errorf("PostgreSQL DATABASE_URL (or --database-url) is required")
			}
			st, err := store.Open(dbTarget)
			if err != nil {
				return err
			}
			defer st.Close()

			svc := service.New(st)
			warmupCtx, warmupCancel := context.WithTimeout(context.Background(), 15*time.Second)
			if err := svc.WarmupBattleEngine(warmupCtx); err != nil {
				log.Printf("[API] Warning: battle engine warmup failed: %v", err)
			} else {
				log.Printf("[API] Battle engine warmed up successfully")
			}
			warmupCancel()

			imgProxy := imageproxy.New(imageproxy.Config{
				CacheDir: imageCacheDir,
			})
			srv := api.NewServer(svc, api.Config{
				ImageProxy:     imgProxy,
				AllowedOrigins: strings.Split(allowedOrigins, ","),
				TrustedProxies: strings.Split(trustedProxies, ","),
			})

			addr := host + ":" + port
			httpServer := &http.Server{
				Addr:              addr,
				Handler:           srv.Handler(),
				ReadHeaderTimeout: 10 * time.Second,
				ReadTimeout:       30 * time.Second,
				WriteTimeout:      60 * time.Second,
				IdleTimeout:       120 * time.Second,
			}

			errCh := make(chan error, 1)
			go func() {
				trustedLabel := strings.TrimSpace(trustedProxies)
				if trustedLabel == "" {
					trustedLabel = "none"
				}
				log.Printf("[API] Pokemon LocalDex Go API server (Gin + GORM, driver=%s) listening on http://%s (db=%s, imageCache=%s, cors=%s, trustedProxies=%s)",
					st.Driver(), addr, utils.RedactDSN(dbTarget), imageCacheDir, allowedOrigins, trustedLabel)
				if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					errCh <- err
				}
			}()

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			select {
			case err := <-errCh:
				return err
			case sig := <-sigCh:
				log.Printf("[API] Received %s, shutting down gracefully...", sig)
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				return httpServer.Shutdown(ctx)
			}
		},
	}

	rootCmd.Flags().StringVar(&host, "host", envOr("HOST", "0.0.0.0"), "HTTP bind host")
	rootCmd.Flags().StringVar(&port, "port", envOr("PORT", "3030"), "HTTP listen port")
	rootCmd.Flags().StringVar(&databaseURL, "database-url", envOr("DATABASE_URL", ""), "PostgreSQL connection URL (env DATABASE_URL)")
	rootCmd.Flags().StringVar(&imageCacheDir, "image-cache", envOr("IMAGE_CACHE_DIR", "data/cache/images"), "Disk cache directory for proxied images")
	rootCmd.Flags().StringVar(&allowedOrigins, "allowed-origins", envOr("ALLOWED_ORIGINS", "*"), "Comma-separated CORS allowed origins (or '*' for all)")
	rootCmd.Flags().StringVar(&trustedProxies, "trusted-proxies", envOr("TRUSTED_PROXIES", ""), "Comma-separated trusted reverse proxy IPs/CIDRs for X-Forwarded-For (empty trusts none)")

	if err := rootCmd.Execute(); err != nil {
		log.Fatalf("[API] %v", err)
	}
}
