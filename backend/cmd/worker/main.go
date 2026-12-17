package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"github.com/fakedplains/pokemon-localdex/internal/worker"
	"github.com/spf13/cobra"
)

func newRootCmd() *cobra.Command {
	cfg := worker.DefaultConfig()
	mods := worker.InstantiateModules()

	cmd := &cobra.Command{
		Use:   "localdex-worker",
		Short: "LocalDex Scheduled Task Worker — runs periodic background jobs with /healthz, /status & /trigger",
		Long: `Runs LocalDex scheduled background jobs via cron and exposes an HTTP probe/admin server
(/healthz, /status, POST /trigger[/{job}]).

Jobs are self-contained plugins under internal/worker/ registered via worker.RegisterModule,
and can be configured declaratively via JSON (--jobs-config / WORKER_JOBS_CONFIG / WORKER_JOBS_JSON),
env vars, or CLI flags.`,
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

			w, err := worker.New(st, cfg, mods, cmd)
			if err != nil {
				return err
			}
			return w.Serve(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&cfg.DatabaseURL, "database-url", cfg.DatabaseURL, "PostgreSQL connection URL (env DATABASE_URL)")
	f.StringVar(&cfg.RawDir, "raw-dir", cfg.RawDir, "Raw snapshot cache directory (env WORKER_RAW_DIR / RAW_DIR)")
	f.StringVar(&cfg.Timezone, "timezone", cfg.Timezone, "IANA timezone for cron schedules (env WORKER_TZ / TZ)")
	f.StringVar(&cfg.HTTPAddr, "http-addr", cfg.HTTPAddr, "HTTP probe/admin listen address, empty to disable (env WORKER_HTTP_ADDR)")
	f.StringVar(&cfg.TriggerToken, "trigger-token", cfg.TriggerToken, "Optional Bearer token protecting POST /trigger (env WORKER_TRIGGER_TOKEN)")
	f.StringVar(&cfg.JobsConfigPath, "jobs-config", cfg.JobsConfigPath, "Optional path to declarative jobs JSON config file (env WORKER_JOBS_CONFIG)")
	f.BoolVar(&cfg.DryRun, "dry-run", false, "Run all jobs in dry-run mode without writing to database")

	for _, m := range mods {
		m.BindFlags(cmd)
	}

	return cmd
}

func main() {
	utils.InitShanghaiLocal()

	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}
