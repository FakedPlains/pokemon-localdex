package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler/source/pokechamdb"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"github.com/spf13/cobra"
)

type workerConfig struct {
	DatabaseURL  string
	RawDir       string
	Timezone     string
	HTTPAddr     string
	TriggerToken string
	DryRun       bool

	UsageSync usageSyncJobConfig
}

type usageSyncJobConfig struct {
	Enabled    bool
	Schedule   string
	Season     string
	Formats    string
	Interval   float64
	RefreshRaw bool
	RunOnStart bool
}

func envFirst(fallback string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return fallback
}

func envBoolFirst(fallback bool, keys ...string) bool {
	for _, k := range keys {
		v := strings.TrimSpace(strings.ToLower(os.Getenv(k)))
		switch v {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	return fallback
}

func envFloatFirst(fallback float64, keys ...string) float64 {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if parsed, err := strconv.ParseFloat(v, 64); err == nil && parsed > 0 {
				return parsed
			}
		}
	}
	return fallback
}

func defaultWorkerConfig() workerConfig {
	return workerConfig{
		DatabaseURL:  strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RawDir:       envFirst("data/raw", "WORKER_RAW_DIR", "RAW_DIR"),
		Timezone:     envFirst("Asia/Shanghai", "WORKER_TZ", "CRAWLER_TZ", "TZ"),
		HTTPAddr:     envFirst(":3031", "WORKER_HTTP_ADDR", "CRAWLER_HTTP_ADDR"),
		TriggerToken: envFirst("", "WORKER_TRIGGER_TOKEN", "CRAWLER_TRIGGER_TOKEN"),
		UsageSync: usageSyncJobConfig{
			Enabled:    envBoolFirst(true, "USAGE_SYNC_ENABLED"),
			Schedule:   envFirst("0 4 * * *", "USAGE_SYNC_SCHEDULE", "CRAWLER_SCHEDULE"),
			Season:     envFirst("latest", "USAGE_SYNC_SEASON", "CRAWLER_SEASON"),
			Formats:    envFirst("single,double", "USAGE_SYNC_FORMATS", "CRAWLER_USAGE_FORMATS"),
			Interval:   envFloatFirst(4.0, "USAGE_SYNC_INTERVAL", "CRAWLER_INTERVAL"),
			RefreshRaw: envBoolFirst(true, "USAGE_SYNC_REFRESH_RAW", "CRAWLER_REFRESH_RAW"),
			RunOnStart: envBoolFirst(false, "USAGE_SYNC_RUN_ON_START", "CRAWLER_RUN_ON_START"),
		},
	}
}

func buildScheduler(cfg workerConfig, st *store.Store) (*scheduler.Scheduler, error) {
	sched, err := scheduler.New(scheduler.Config{
		ServiceName:  "pokemon-localdex-worker",
		Timezone:     cfg.Timezone,
		HTTPAddr:     cfg.HTTPAddr,
		TriggerToken: cfg.TriggerToken,
	}, st)
	if err != nil {
		return nil, err
	}

	if cfg.UsageSync.Enabled {
		if len(service.ParseUsageFormats(cfg.UsageSync.Formats)) == 0 {
			return nil, fmt.Errorf("no valid usage formats specified in %q", cfg.UsageSync.Formats)
		}
		usageCfg := cfg.UsageSync
		rawDir := filepath.Join(cfg.RawDir, "pokechamdb")
		dryRun := cfg.DryRun

		if err := sched.Register(scheduler.JobConfig{
			Name:        "usage-sync",
			Description: "Sync daily Champions ranked usage rankings and builds from pokechamdb.com",
			Schedule:    usageCfg.Schedule,
			RunOnStart:  usageCfg.RunOnStart,
			Fn: func(ctx context.Context) (any, error) {
				// Instantiate a fresh pokechamdb client per cycle so per-run snapshot
				// deduplication covers single+double without skipping the next day's refresh.
				src := pokechamdb.NewClient(
					rawDir,
					usageCfg.RefreshRaw,
					time.Duration(usageCfg.Interval*float64(time.Second)),
				)
				return service.NewUsageSync(st, src).Sync(ctx, service.UsageSyncRequest{
					Season:  usageCfg.Season,
					Formats: usageCfg.Formats,
					DryRun:  dryRun,
				})
			},
		}); err != nil {
			return nil, err
		}
	}

	return sched, nil
}

func newRootCmd() *cobra.Command {
	cfg := defaultWorkerConfig()

	cmd := &cobra.Command{
		Use:   "localdex-worker",
		Short: "LocalDex Scheduled Task Worker — runs periodic background jobs with /healthz, /status & /trigger",
		Long: `Runs LocalDex scheduled background jobs via cron and exposes an HTTP probe/admin server
(/healthz, /status, POST /trigger[/{job}]).

Currently registers the Champions ranked usage sync job (usage-sync) and serves as the unified
host for future periodic background tasks (daily digests, snapshot rollups, maintenance jobs, etc.).`,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			dbURL := strings.TrimSpace(cfg.DatabaseURL)
			if dbURL == "" {
				return fmt.Errorf("PostgreSQL DATABASE_URL (or --database-url) is required")
			}
			st, err := store.Open(dbURL)
			if err != nil {
				return fmt.Errorf("open store: %w", err)
			}
			defer st.Close()

			sched, err := buildScheduler(cfg, st)
			if err != nil {
				return err
			}
			return sched.Serve(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&cfg.DatabaseURL, "database-url", cfg.DatabaseURL, "PostgreSQL connection URL (env DATABASE_URL)")
	f.StringVar(&cfg.RawDir, "raw-dir", cfg.RawDir, "Raw snapshot cache directory (env WORKER_RAW_DIR / RAW_DIR)")
	f.StringVar(&cfg.Timezone, "timezone", cfg.Timezone, "IANA timezone for cron schedules (env WORKER_TZ / TZ)")
	f.StringVar(&cfg.HTTPAddr, "http-addr", cfg.HTTPAddr, "HTTP probe/admin listen address, empty to disable (env WORKER_HTTP_ADDR)")
	f.StringVar(&cfg.TriggerToken, "trigger-token", cfg.TriggerToken, "Optional Bearer token protecting POST /trigger (env WORKER_TRIGGER_TOKEN)")
	f.BoolVar(&cfg.DryRun, "dry-run", false, "Run jobs in dry-run mode without writing to database")

	f.BoolVar(&cfg.UsageSync.Enabled, "usage-enabled", cfg.UsageSync.Enabled, "Enable the Champions usage-sync job (env USAGE_SYNC_ENABLED)")
	f.StringVar(&cfg.UsageSync.Schedule, "usage-schedule", cfg.UsageSync.Schedule, "Cron schedule for usage-sync job (env USAGE_SYNC_SCHEDULE)")
	f.StringVar(&cfg.UsageSync.Season, "usage-season", cfg.UsageSync.Season, "Season code or 'latest' for usage-sync (env USAGE_SYNC_SEASON)")
	f.StringVar(&cfg.UsageSync.Formats, "usage-formats", cfg.UsageSync.Formats, "Comma-separated battle formats for usage-sync (env USAGE_SYNC_FORMATS)")
	f.Float64Var(&cfg.UsageSync.Interval, "usage-interval", cfg.UsageSync.Interval, "Request interval in seconds for pokechamdb.com (env USAGE_SYNC_INTERVAL)")
	f.BoolVar(&cfg.UsageSync.RefreshRaw, "usage-refresh-raw", cfg.UsageSync.RefreshRaw, "Refresh pokechamdb snapshots on each scheduled run (env USAGE_SYNC_REFRESH_RAW)")
	f.BoolVar(&cfg.UsageSync.RunOnStart, "usage-run-on-start", cfg.UsageSync.RunOnStart, "Run usage-sync immediately on worker startup (env USAGE_SYNC_RUN_ON_START)")

	return cmd
}

func main() {
	utils.InitShanghaiLocal()

	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
