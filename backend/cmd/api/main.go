package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/api"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

func redactDSN(dsn string) string {
	if u, err := url.Parse(dsn); err == nil && u.User != nil {
		if _, hasPass := u.User.Password(); hasPass {
			u.User = url.UserPassword(u.User.Username(), "***")
			return u.String()
		}
	}
	return dsn
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	var host, port, databaseURL, imageCacheDir, allowedOrigins string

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
			srv := api.NewServer(svc, api.Config{
				ImageCacheDir:  imageCacheDir,
				AllowedOrigins: strings.Split(allowedOrigins, ","),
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
				log.Printf("[API] Pokemon LocalDex Go API server (Gin + GORM, driver=%s) listening on http://%s (db=%s, imageCache=%s, cors=%s)",
					st.Driver(), addr, redactDSN(dbTarget), imageCacheDir, allowedOrigins)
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

	if err := rootCmd.Execute(); err != nil {
		log.Fatalf("[API] %v", err)
	}
}
