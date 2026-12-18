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
	RegisterModule(newChampionsSeasonSyncModule)
}

// championsSeasonSyncParams is the jobs.json and POST /trigger/champions-season-sync payload.
type championsSeasonSyncParams struct {
	LeadDays     int     `json:"leadDays"`
	IgnoreWindow *bool   `json:"ignoreWindow,omitempty"`
	Force        bool    `json:"force"`
	DryRun       bool    `json:"dryRun"`
	RefreshRaw   bool    `json:"refreshRaw"`
	Interval     float64 `json:"interval"`
}

func defaultChampionsSeasonSyncParams() championsSeasonSyncParams {
	return championsSeasonSyncParams{
		LeadDays:   service.DefaultChampionsSyncLeadDays,
		RefreshRaw: true,
		Interval:   1.5,
	}
}

func (p championsSeasonSyncParams) Validate() error {
	if p.LeadDays < 1 || p.LeadDays > 60 {
		return fmt.Errorf("leadDays must be between 1 and 60")
	}
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	return nil
}

func resolveIgnoreWindow(ctx context.Context, explicit *bool) bool {
	if explicit != nil {
		return *explicit
	}
	return scheduler.TriggerFromContext(ctx) == "manual"
}

var championsSeasonSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "champions-season",
	EnabledEnvKeys:  []string{"CHAMPIONS_SEASON_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"CHAMPIONS_SEASON_SYNC_SCHEDULE"},
	RunStartEnvKeys: []string{"CHAMPIONS_SEASON_SYNC_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "30 3 * * *",
	DefaultRunStart: false,
	Label:           "champions-season-sync",
}

type championsSeasonSyncModule struct {
	common CommonJobConfig
	flags  championsSeasonSyncParams
}

func newChampionsSeasonSyncModule() JobModule {
	return &championsSeasonSyncModule{}
}

func (m *championsSeasonSyncModule) Name() string { return "champions-season-sync" }

func (m *championsSeasonSyncModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, championsSeasonSyncCommonSpec)

	base := defaultChampionsSeasonSyncParams()
	m.flags = championsSeasonSyncParams{
		LeadDays:   envIntFirst(base.LeadDays, "CHAMPIONS_SEASON_SYNC_LEAD_DAYS"),
		Interval:   envFloatFirst(base.Interval, "CHAMPIONS_SEASON_SYNC_INTERVAL"),
		RefreshRaw: envBoolFirst(base.RefreshRaw, "CHAMPIONS_SEASON_SYNC_REFRESH_RAW"),
	}

	f := cmd.Flags()
	f.IntVar(&m.flags.LeadDays, "champions-season-lead-days", m.flags.LeadDays, "Days before latest season end_at to open the scheduled window (env CHAMPIONS_SEASON_SYNC_LEAD_DAYS)")
	f.Float64Var(&m.flags.Interval, "champions-season-interval", m.flags.Interval, "Request interval in seconds for 52Poké Wiki (env CHAMPIONS_SEASON_SYNC_INTERVAL)")
	f.BoolVar(&m.flags.RefreshRaw, "champions-season-refresh-raw", m.flags.RefreshRaw, "Refresh 52Poké Wiki snapshots on each scheduled run (env CHAMPIONS_SEASON_SYNC_REFRESH_RAW)")
}

func (m *championsSeasonSyncModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(championsSeasonSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}

	defaults, err := ResolveJobParams(
		defaultChampionsSeasonSyncParams(),
		override,
		func(p *championsSeasonSyncParams) {
			if v, ok := lookupEnvIntFirst("CHAMPIONS_SEASON_SYNC_LEAD_DAYS"); ok {
				p.LeadDays = v
			}
			if v, ok := lookupEnvFloatFirst("CHAMPIONS_SEASON_SYNC_INTERVAL"); ok {
				p.Interval = v
			}
			if v, ok := lookupEnvBoolFirst("CHAMPIONS_SEASON_SYNC_REFRESH_RAW"); ok {
				p.RefreshRaw = v
			}
		},
		func(p *championsSeasonSyncParams) {
			if flagChanged(cmd, "champions-season-lead-days") {
				p.LeadDays = m.flags.LeadDays
			}
			if flagChanged(cmd, "champions-season-interval") {
				p.Interval = m.flags.Interval
			}
			if flagChanged(cmd, "champions-season-refresh-raw") {
				p.RefreshRaw = m.flags.RefreshRaw
			}
			if cfg.DryRun {
				p.DryRun = true
			}
		},
	)
	if err != nil {
		return fmt.Errorf("decode champions-season-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid champions-season-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")
	return scheduler.Register(sched, scheduler.JobConfig[championsSeasonSyncParams]{
		Name:        m.Name(),
		Description: "Sync Champions seasons from 52Poké Wiki; seasons whose regulation is missing are left out of the database and recorded on the run result",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() championsSeasonSyncParams { return defaults },
		Validate:    championsSeasonSyncParams.Validate,
		Fn: func(ctx context.Context, p championsSeasonSyncParams) (any, error) {
			src := wiki52poke.NewChampionsClient(
				rawDir,
				p.RefreshRaw,
				time.Duration(p.Interval*float64(time.Second)),
			)
			return service.NewChampionsSeasonSync(st, src).Sync(ctx, service.ChampionsSeasonSyncRequest{
				LeadDays:     p.LeadDays,
				IgnoreWindow: resolveIgnoreWindow(ctx, p.IgnoreWindow),
				Force:        p.Force,
				DryRun:       p.DryRun,
			})
		},
	})
}
