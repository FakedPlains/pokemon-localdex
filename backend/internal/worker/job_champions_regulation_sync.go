package worker

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	RegisterModule(newChampionsRegulationSyncModule)
}

// championsRegulationSyncParams is the jobs.json and POST /trigger/champions-regulation-sync payload.
type championsRegulationSyncParams struct {
	LeadDays     int     `json:"leadDays"`
	IgnoreWindow *bool   `json:"ignoreWindow,omitempty"`
	Force        bool    `json:"force"`
	AllowShrink  bool    `json:"allowShrink"`
	DryRun       bool    `json:"dryRun"`
	RefreshRaw   bool    `json:"refreshRaw"`
	Interval     float64 `json:"interval"`
}

func defaultChampionsRegulationSyncParams() championsRegulationSyncParams {
	return championsRegulationSyncParams{
		LeadDays:   service.DefaultChampionsSyncLeadDays,
		RefreshRaw: true,
		Interval:   1.5,
	}
}

func (p championsRegulationSyncParams) Validate() error {
	if p.LeadDays < 1 || p.LeadDays > 60 {
		return fmt.Errorf("leadDays must be between 1 and 60")
	}
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	return nil
}

var championsRegulationSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "champions-regulation",
	EnabledEnvKeys:  []string{"CHAMPIONS_REGULATION_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"CHAMPIONS_REGULATION_SYNC_SCHEDULE"},
	RunStartEnvKeys: []string{"CHAMPIONS_REGULATION_SYNC_RUN_ON_START"},
	DefaultEnabled:  false,
	DefaultSchedule: "0 3 * * *",
	DefaultRunStart: false,
	Label:           "champions-regulation-sync",
}

type championsRegulationSyncModule struct {
	common CommonJobConfig
	flags  championsRegulationSyncParams
}

func newChampionsRegulationSyncModule() JobModule {
	return &championsRegulationSyncModule{}
}

func (m *championsRegulationSyncModule) Name() string { return "champions-regulation-sync" }

func (m *championsRegulationSyncModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, championsRegulationSyncCommonSpec)

	base := defaultChampionsRegulationSyncParams()
	m.flags = championsRegulationSyncParams{
		LeadDays:   envIntFirst(base.LeadDays, "CHAMPIONS_REGULATION_SYNC_LEAD_DAYS"),
		Interval:   envFloatFirst(base.Interval, "CHAMPIONS_REGULATION_SYNC_INTERVAL"),
		RefreshRaw: envBoolFirst(base.RefreshRaw, "CHAMPIONS_REGULATION_SYNC_REFRESH_RAW"),
	}

	f := cmd.Flags()
	f.IntVar(&m.flags.LeadDays, "champions-regulation-lead-days", m.flags.LeadDays, "Days before latest regulation end_at to open the scheduled window (env CHAMPIONS_REGULATION_SYNC_LEAD_DAYS)")
	f.Float64Var(&m.flags.Interval, "champions-regulation-interval", m.flags.Interval, "Request interval in seconds for 52Poké Wiki (env CHAMPIONS_REGULATION_SYNC_INTERVAL)")
	f.BoolVar(&m.flags.RefreshRaw, "champions-regulation-refresh-raw", m.flags.RefreshRaw, "Refresh 52Poké Wiki snapshots on each scheduled run (env CHAMPIONS_REGULATION_SYNC_REFRESH_RAW)")
}

func (m *championsRegulationSyncModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(championsRegulationSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}

	defaults, err := ResolveJobParams(
		defaultChampionsRegulationSyncParams(),
		override,
		func(p *championsRegulationSyncParams) {
			if v, ok := lookupEnvIntFirst("CHAMPIONS_REGULATION_SYNC_LEAD_DAYS"); ok {
				p.LeadDays = v
			}
			if v, ok := lookupEnvFloatFirst("CHAMPIONS_REGULATION_SYNC_INTERVAL"); ok {
				p.Interval = v
			}
			if v, ok := lookupEnvBoolFirst("CHAMPIONS_REGULATION_SYNC_REFRESH_RAW"); ok {
				p.RefreshRaw = v
			}
		},
		func(p *championsRegulationSyncParams) {
			if flagChanged(cmd, "champions-regulation-lead-days") {
				p.LeadDays = m.flags.LeadDays
			}
			if flagChanged(cmd, "champions-regulation-interval") {
				p.Interval = m.flags.Interval
			}
			if flagChanged(cmd, "champions-regulation-refresh-raw") {
				p.RefreshRaw = m.flags.RefreshRaw
			}
			if cfg.DryRun {
				p.DryRun = true
			}
		},
	)
	if err != nil {
		return fmt.Errorf("decode champions-regulation-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid champions-regulation-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")
	return scheduler.Register(sched, scheduler.JobConfig[championsRegulationSyncParams]{
		Name:        m.Name(),
		Description: "Sync Champions regulations, eligible Pokemon, and battle items from 52Poké Wiki",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() championsRegulationSyncParams { return defaults },
		Validate:    championsRegulationSyncParams.Validate,
		Fn: func(ctx context.Context, p championsRegulationSyncParams) (any, error) {
			src := wiki52poke.NewChampionsClient(
				rawDir,
				p.RefreshRaw,
				time.Duration(p.Interval*float64(time.Second)),
			)
			return service.NewChampionsSync(st, src).Sync(ctx, service.ChampionsSyncRequest{
				Scopes:       "regulations,items",
				LeadDays:     p.LeadDays,
				IgnoreWindow: resolveIgnoreWindow(ctx, p.IgnoreWindow),
				Force:        p.Force,
				AllowShrink:  p.AllowShrink,
				DryRun:       p.DryRun,
			})
		},
	})
}
