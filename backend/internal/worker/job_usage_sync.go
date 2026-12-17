package worker

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler/source/pokechamdb"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	RegisterModule(newUsageSyncModule)
}

// usageSyncParams serves as both the declarative jobs.json params schema and
// the POST /trigger/usage-sync runtime override payload.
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

func defaultUsageSyncParams() usageSyncParams {
	return usageSyncParams{
		Season:     "latest",
		Formats:    "single,double",
		RefreshRaw: true,
		Interval:   4.0,
	}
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

var usageSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "usage",
	EnabledEnvKeys:  []string{"USAGE_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"USAGE_SYNC_SCHEDULE", "CRAWLER_SCHEDULE"},
	RunStartEnvKeys: []string{"USAGE_SYNC_RUN_ON_START", "CRAWLER_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "0 4 * * *",
	DefaultRunStart: false,
	Label:           "usage-sync",
}

type usageSyncModule struct {
	common CommonJobConfig
	flags  usageSyncParams
}

func newUsageSyncModule() JobModule {
	return &usageSyncModule{}
}

func (m *usageSyncModule) Name() string { return "usage-sync" }

func (m *usageSyncModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, usageSyncCommonSpec)

	base := defaultUsageSyncParams()
	m.flags = usageSyncParams{
		Season:     envFirst(base.Season, "USAGE_SYNC_SEASON", "CRAWLER_SEASON"),
		Formats:    envFirst(base.Formats, "USAGE_SYNC_FORMATS", "CRAWLER_USAGE_FORMATS"),
		Interval:   envFloatFirst(base.Interval, "USAGE_SYNC_INTERVAL", "CRAWLER_INTERVAL"),
		RefreshRaw: envBoolFirst(base.RefreshRaw, "USAGE_SYNC_REFRESH_RAW", "CRAWLER_REFRESH_RAW"),
	}

	f := cmd.Flags()
	f.StringVar(&m.flags.Season, "usage-season", m.flags.Season, "Season code(s) (comma-separated, e.g. M-8,M-9) or 'latest' for usage-sync (env USAGE_SYNC_SEASON)")
	f.StringVar(&m.flags.Formats, "usage-formats", m.flags.Formats, "Comma-separated battle formats for usage-sync (env USAGE_SYNC_FORMATS)")
	f.Float64Var(&m.flags.Interval, "usage-interval", m.flags.Interval, "Request interval in seconds for pokechamdb.com (env USAGE_SYNC_INTERVAL)")
	f.BoolVar(&m.flags.RefreshRaw, "usage-refresh-raw", m.flags.RefreshRaw, "Refresh pokechamdb snapshots on each scheduled run (env USAGE_SYNC_REFRESH_RAW)")
}

func (m *usageSyncModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(usageSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}

	defaults, err := ResolveJobParams(
		defaultUsageSyncParams(),
		override,
		func(p *usageSyncParams) {
			if v, ok := lookupEnvFirst("USAGE_SYNC_SEASON", "CRAWLER_SEASON"); ok {
				p.Season = v
			}
			if v, ok := lookupEnvFirst("USAGE_SYNC_FORMATS", "CRAWLER_USAGE_FORMATS"); ok {
				p.Formats = v
			}
			if v, ok := lookupEnvFloatFirst("USAGE_SYNC_INTERVAL", "CRAWLER_INTERVAL"); ok {
				p.Interval = v
			}
			if v, ok := lookupEnvBoolFirst("USAGE_SYNC_REFRESH_RAW", "CRAWLER_REFRESH_RAW"); ok {
				p.RefreshRaw = v
			}
		},
		func(p *usageSyncParams) {
			if flagChanged(cmd, "usage-season") {
				p.Season = m.flags.Season
			}
			if flagChanged(cmd, "usage-formats") {
				p.Formats = m.flags.Formats
			}
			if flagChanged(cmd, "usage-interval") {
				p.Interval = m.flags.Interval
			}
			if flagChanged(cmd, "usage-refresh-raw") {
				p.RefreshRaw = m.flags.RefreshRaw
			}
			if cfg.DryRun {
				p.DryRun = true
			}
		},
	)
	if err != nil {
		return fmt.Errorf("decode usage-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid usage-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "pokechamdb")

	return scheduler.Register(sched, scheduler.JobConfig[usageSyncParams]{
		Name:        m.Name(),
		Description: "Sync daily Champions ranked usage rankings and builds from pokechamdb.com",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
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
