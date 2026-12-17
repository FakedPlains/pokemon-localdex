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
	RegisterModule(newChampionsSyncModule)
}

// championsSyncParams serves as both the declarative jobs.json params schema and
// the POST /trigger/champions-sync runtime override payload.
type championsSyncParams struct {
	Scopes       string  `json:"scopes"`
	LeadDays     int     `json:"leadDays"`
	IgnoreWindow *bool   `json:"ignoreWindow,omitempty"`
	Force        bool    `json:"force"`
	AllowShrink  bool    `json:"allowShrink"`
	DryRun       bool    `json:"dryRun"`
	RefreshRaw   bool    `json:"refreshRaw"`
	Interval     float64 `json:"interval"`
}

func defaultChampionsSyncParams() championsSyncParams {
	return championsSyncParams{
		Scopes:     "seasons,regulations,items",
		LeadDays:   service.DefaultChampionsSyncLeadDays,
		RefreshRaw: true,
		Interval:   1.5,
	}
}

func (p championsSyncParams) Validate() error {
	if _, err := service.ValidateChampionsSyncScopes(p.Scopes); err != nil {
		return err
	}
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

var championsSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "champions",
	EnabledEnvKeys:  []string{"CHAMPIONS_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"CHAMPIONS_SYNC_SCHEDULE"},
	RunStartEnvKeys: []string{"CHAMPIONS_SYNC_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "30 3 * * *",
	DefaultRunStart: false,
	Label:           "champions-sync",
}

type championsSyncModule struct {
	common CommonJobConfig
	flags  championsSyncParams
}

func newChampionsSyncModule() JobModule {
	return &championsSyncModule{}
}

func (m *championsSyncModule) Name() string { return "champions-sync" }

func (m *championsSyncModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, championsSyncCommonSpec)

	base := defaultChampionsSyncParams()
	m.flags = championsSyncParams{
		Scopes:     envFirst(base.Scopes, "CHAMPIONS_SYNC_SCOPES"),
		LeadDays:   envIntFirst(base.LeadDays, "CHAMPIONS_SYNC_LEAD_DAYS"),
		Interval:   envFloatFirst(base.Interval, "CHAMPIONS_SYNC_INTERVAL"),
		RefreshRaw: envBoolFirst(base.RefreshRaw, "CHAMPIONS_SYNC_REFRESH_RAW"),
	}

	f := cmd.Flags()
	f.IntVar(&m.flags.LeadDays, "champions-lead-days", m.flags.LeadDays, "Days before latest end_at to open scheduled champions-sync window (env CHAMPIONS_SYNC_LEAD_DAYS)")
	f.StringVar(&m.flags.Scopes, "champions-scopes", m.flags.Scopes, "Comma-separated scopes for champions-sync: seasons,regulations,items (env CHAMPIONS_SYNC_SCOPES)")
	f.Float64Var(&m.flags.Interval, "champions-interval", m.flags.Interval, "Request interval in seconds for 52Poké Wiki (env CHAMPIONS_SYNC_INTERVAL)")
	f.BoolVar(&m.flags.RefreshRaw, "champions-refresh-raw", m.flags.RefreshRaw, "Refresh 52Poké Wiki snapshots on each scheduled run (env CHAMPIONS_SYNC_REFRESH_RAW)")
}

func (m *championsSyncModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(championsSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}

	defaults, err := ResolveJobParams(
		defaultChampionsSyncParams(),
		override,
		func(p *championsSyncParams) {
			if v, ok := lookupEnvFirst("CHAMPIONS_SYNC_SCOPES"); ok {
				p.Scopes = v
			}
			if v, ok := lookupEnvIntFirst("CHAMPIONS_SYNC_LEAD_DAYS"); ok {
				p.LeadDays = v
			}
			if v, ok := lookupEnvFloatFirst("CHAMPIONS_SYNC_INTERVAL"); ok {
				p.Interval = v
			}
			if v, ok := lookupEnvBoolFirst("CHAMPIONS_SYNC_REFRESH_RAW"); ok {
				p.RefreshRaw = v
			}
		},
		func(p *championsSyncParams) {
			if flagChanged(cmd, "champions-scopes") {
				p.Scopes = m.flags.Scopes
			}
			if flagChanged(cmd, "champions-lead-days") {
				p.LeadDays = m.flags.LeadDays
			}
			if flagChanged(cmd, "champions-interval") {
				p.Interval = m.flags.Interval
			}
			if flagChanged(cmd, "champions-refresh-raw") {
				p.RefreshRaw = m.flags.RefreshRaw
			}
			if cfg.DryRun {
				p.DryRun = true
			}
		},
	)
	if err != nil {
		return fmt.Errorf("decode champions-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid champions-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")

	return scheduler.Register(sched, scheduler.JobConfig[championsSyncParams]{
		Name:        m.Name(),
		Description: "Sync Champions seasons, regulations, eligible Pokemon & battle items from 52Poké Wiki (dynamic end_at lead-day window)",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() championsSyncParams { return defaults },
		Validate:    championsSyncParams.Validate,
		Fn: func(ctx context.Context, p championsSyncParams) (any, error) {
			src := wiki52poke.NewChampionsClient(
				rawDir,
				p.RefreshRaw,
				time.Duration(p.Interval*float64(time.Second)),
			)
			return service.NewChampionsSync(st, src).Sync(ctx, service.ChampionsSyncRequest{
				Scopes:       p.Scopes,
				LeadDays:     p.LeadDays,
				IgnoreWindow: resolveIgnoreWindow(ctx, p.IgnoreWindow),
				Force:        p.Force,
				AllowShrink:  p.AllowShrink,
				DryRun:       p.DryRun,
			})
		},
	})
}
