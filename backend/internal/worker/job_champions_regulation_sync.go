package worker

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/datasync"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	RegisterModule(newChampionsRegulationSyncModule)
}

// championsRegulationSyncParams is the jobs.json and POST /trigger/champions-regulation-sync payload.
type championsRegulationSyncParams struct {
	LeadDays       int     `json:"leadDays"`
	IgnoreWindow   *bool   `json:"ignoreWindow,omitempty"`
	Force          bool    `json:"force"`
	AllowShrink    bool    `json:"allowShrink"`
	AutoBackfill   *bool   `json:"autoBackfill,omitempty"`   // default true: orchestrate atomic jobs before writing pool
	SyncLearnsets  *bool   `json:"syncLearnsets,omitempty"`  // default true: sync gen=99 learnsets for newly pooled species
	RefreshChanges bool    `json:"refreshChanges,omitempty"` // refresh gen=99 move/ability change descriptions
	DryRun         bool    `json:"dryRun"`
	RefreshRaw     bool    `json:"refreshRaw"`
	Interval       float64 `json:"interval"`
}

// ChampionsRegulationJobResult wraps ChampionsSyncSummary at the top JSON level while
// attaching orchestrated backfill steps and post-sync structural calc data gaps.
type ChampionsRegulationJobResult struct {
	*datasync.ChampionsSyncSummary
	BackfillPlan  *datasync.ChampionsBackfillPlan `json:"backfillPlan,omitempty"`
	BackfillSteps []PipelineStepResult            `json:"backfillSteps,omitempty"`
	DataGaps      *datasync.ChampionsDataGaps     `json:"dataGaps,omitempty"`
}

func defaultChampionsRegulationSyncParams() championsRegulationSyncParams {
	return championsRegulationSyncParams{
		LeadDays:   datasync.DefaultChampionsSyncLeadDays,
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
		Description: "Sync Champions regulations, eligible Pokemon, and battle items from 52Poké Wiki (with ordered atomic entity backfill)",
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
			svc := datasync.NewChampionsSync(st, src)
			return executeChampionsRegulationSync(ctx, sched, svc, p)
		},
	})
}

func executeChampionsRegulationSync(
	ctx context.Context,
	sched *scheduler.Scheduler,
	svc *datasync.ChampionsSyncService,
	p championsRegulationSyncParams,
) (*ChampionsRegulationJobResult, error) {
	syncReq := datasync.ChampionsSyncRequest{
		Scopes:       "regulations,items",
		LeadDays:     p.LeadDays,
		IgnoreWindow: resolveIgnoreWindow(ctx, p.IgnoreWindow),
		Force:        p.Force,
		AllowShrink:  p.AllowShrink,
		DryRun:       p.DryRun,
	}

	autoBackfill := p.AutoBackfill == nil || *p.AutoBackfill
	syncLearnsets := p.SyncLearnsets == nil || *p.SyncLearnsets
	out := &ChampionsRegulationJobResult{}

	if autoBackfill {
		plan, err := svc.InspectBackfillPlan(ctx, syncReq)
		if err != nil {
			return out, fmt.Errorf("inspect champions backfill plan: %w", err)
		}
		if plan.SkippedOutsideWindow {
			summary, err := svc.Sync(ctx, syncReq)
			out.ChampionsSyncSummary = summary
			return out, err
		}
		if plan.HasWork() || p.RefreshChanges {
			out.BackfillPlan = plan
			steps, err := orchestrateChampionsBackfill(ctx, sched, plan, p, syncLearnsets)
			out.BackfillSteps = steps
			if err != nil {
				return out, err
			}
		}
	}

	summary, err := svc.Sync(ctx, syncReq)
	out.ChampionsSyncSummary = summary
	if err != nil {
		return out, err
	}

	if summary != nil && !summary.SkippedOutsideWindow {
		var activeCodes []string
		if out.BackfillPlan != nil {
			activeCodes = out.BackfillPlan.ActiveRegulations
		}
		if gaps, gapErr := svc.InspectCalcDataGaps(ctx, activeCodes); gapErr == nil && gaps != nil {
			out.DataGaps = gaps
		}
	}
	return out, nil
}

// orchestrateChampionsBackfill invokes independent atomic jobs in strict dependency order:
// ability-sync -> item-sync -> pokemon-sync (+ unknownAbilities backfill loop) -> form-item-sync
// -> learnset-sync (gen=99) -> optional gen=99 change descriptions.
func orchestrateChampionsBackfill(
	ctx context.Context,
	sched *scheduler.Scheduler,
	plan *datasync.ChampionsBackfillPlan,
	p championsRegulationSyncParams,
	syncLearnsets bool,
) ([]PipelineStepResult, error) {
	var steps []PipelineStepResult
	needPokemonRefresh := len(plan.RefreshPokemonDex) > 0 || len(plan.RefreshPokemonNames) > 0

	if needPokemonRefresh {
		res, err := runOrchestratedStep(ctx, sched, "ability-sync", baseEntityJobParams{
			Mode:       "missing",
			DryRun:     p.DryRun,
			RefreshRaw: p.RefreshRaw,
			Interval:   p.Interval,
		})
		steps = append(steps, res)
		if err != nil {
			return steps, err
		}
	}

	if len(plan.MissingItems) > 0 {
		res, err := runOrchestratedStep(ctx, sched, "item-sync", baseEntityJobParams{
			Mode:       "targeted",
			Names:      plan.MissingItems,
			DryRun:     p.DryRun,
			RefreshRaw: p.RefreshRaw,
			Interval:   p.Interval,
		})
		steps = append(steps, res)
		if err != nil {
			return steps, err
		}
	}

	if needPokemonRefresh {
		pokeParams := pokemonSyncJobParams{
			Mode:       "targeted",
			DexNumbers: plan.RefreshPokemonDex,
			Names:      plan.RefreshPokemonNames,
			DryRun:     p.DryRun,
			RefreshRaw: p.RefreshRaw,
			Interval:   p.Interval,
		}
		res, err := runOrchestratedStep(ctx, sched, "pokemon-sync", pokeParams)
		steps = append(steps, res)
		if err != nil {
			return steps, err
		}
		// If any refreshed form (e.g. a Z-A Mega newly entering Champions) references an ability
		// not yet indexed on 特性列表, fetch it directly by name and re-sync only the affected
		// species (reusing the fresh local raw snapshot) to link ability_id cleanly.
		if !p.DryRun {
			_, unknown, unknownDex := extractPokemonSyncOutcome(res.Result)
			if len(unknown) > 0 {
				abRes, abErr := runOrchestratedStep(ctx, sched, "ability-sync", baseEntityJobParams{
					Mode:       "targeted",
					Names:      unknown,
					DryRun:     p.DryRun,
					RefreshRaw: p.RefreshRaw,
					Interval:   p.Interval,
				})
				steps = append(steps, abRes)
				if abErr != nil {
					return steps, abErr
				}
				rePokeParams := pokeParams
				rePokeParams.RefreshRaw = false
				if len(unknownDex) > 0 {
					rePokeParams.DexNumbers = unknownDex
					rePokeParams.Names = nil
				}
				reRes, reErr := runOrchestratedStep(ctx, sched, "pokemon-sync", rePokeParams)
				steps = append(steps, reRes)
				if reErr != nil {
					return steps, reErr
				}
			}
		}
	}

	if len(plan.MissingItems) > 0 || needPokemonRefresh {
		res, err := runOrchestratedStep(ctx, sched, "form-item-sync", formItemSyncJobParams{
			DryRun:     p.DryRun,
			RefreshRaw: p.RefreshRaw,
			Interval:   p.Interval,
		})
		steps = append(steps, res)
		if err != nil {
			return steps, err
		}
	}

	if syncLearnsets && len(plan.LearnsetDex) > 0 {
		res, err := runOrchestratedStep(ctx, sched, "learnset-sync", learnsetSyncJobParams{
			DexNumbers:  plan.LearnsetDex,
			Generations: []int{99},
			DryRun:      p.DryRun,
			RefreshRaw:  p.RefreshRaw,
			Interval:    p.Interval,
		})
		steps = append(steps, res)
		if err != nil {
			return steps, err
		}
	}

	if p.RefreshChanges {
		for _, jobName := range []string{"ability-sync", "move-sync"} {
			res, err := runOrchestratedStep(ctx, sched, jobName, baseEntityJobParams{
				Mode:       "targeted",
				RefreshGen: 99,
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			})
			steps = append(steps, res)
			if err != nil {
				return steps, err
			}
		}
	}

	return steps, nil
}
