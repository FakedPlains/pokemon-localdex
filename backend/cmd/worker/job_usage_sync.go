package main

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler/source/pokechamdb"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

// usageSyncParams defines the JSON-serializable runtime parameters for the usage-sync job.
// Omitted fields retain the worker's default configuration.
type usageSyncParams struct {
	Season       string   `json:"season"`
	Formats      string   `json:"formats"`
	EventID      string   `json:"eventId"`
	Limit        int      `json:"limit"`
	Pokemon      []string `json:"pokemon"`
	DryRun       bool     `json:"dryRun"`
	RefreshRaw   bool     `json:"refreshRaw"`
	Interval     float64  `json:"interval"`
	SnapshotDate string   `json:"snapshotDate"`
}

func (p usageSyncParams) Validate() error {
	if _, err := service.ValidateUsageFormats(p.Formats); err != nil {
		return err
	}
	if p.Limit < 0 {
		return fmt.Errorf("limit must be >= 0")
	}
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	if _, _, err := service.ParseUsageSnapshotDate(p.SnapshotDate); err != nil {
		return err
	}
	return nil
}

func registerUsageSyncJob(sched *scheduler.Scheduler, cfg workerConfig, st *store.Store) error {
	if !cfg.UsageSync.Enabled {
		return nil
	}

	defaults := usageSyncParams{
		Season:     cfg.UsageSync.Season,
		Formats:    cfg.UsageSync.Formats,
		DryRun:     cfg.DryRun,
		RefreshRaw: cfg.UsageSync.RefreshRaw,
		Interval:   cfg.UsageSync.Interval,
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid usage-sync default config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "pokechamdb")

	return scheduler.Register(sched, scheduler.JobConfig[usageSyncParams]{
		Name:        "usage-sync",
		Description: "Sync daily Champions ranked usage rankings and builds from pokechamdb.com",
		Schedule:    cfg.UsageSync.Schedule,
		RunOnStart:  cfg.UsageSync.RunOnStart,
		Defaults:    func() usageSyncParams { return defaults },
		Validate:    usageSyncParams.Validate,
		Fn: func(ctx context.Context, p usageSyncParams) (any, error) {
			// Instantiate a fresh pokechamdb client per cycle so per-run snapshot
			// deduplication covers single+double without skipping the next day's refresh.
			src := pokechamdb.NewClient(
				rawDir,
				p.RefreshRaw,
				time.Duration(p.Interval*float64(time.Second)),
			)
			return service.NewUsageSync(st, src).Sync(ctx, service.UsageSyncRequest{
				Season:       p.Season,
				Formats:      p.Formats,
				EventID:      p.EventID,
				Limit:        p.Limit,
				Pokemon:      p.Pokemon,
				DryRun:       p.DryRun,
				SnapshotDate: p.SnapshotDate,
			})
		},
	})
}
