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
	RegisterModule(newFormItemSyncJobModule)
	RegisterModule(newEvolutionSyncJobModule)
	RegisterModule(newLearnsetSyncJobModule)
}

// ── form-item-sync ──

type formItemSyncJobParams struct {
	IncludeDerived *bool   `json:"includeDerived,omitempty"`
	DryRun         bool    `json:"dryRun"`
	RefreshRaw     bool    `json:"refreshRaw"`
	Interval       float64 `json:"interval"`
}

func defaultFormItemSyncJobParams() formItemSyncJobParams {
	return formItemSyncJobParams{
		RefreshRaw: true,
		Interval:   1.5,
	}
}

func (p formItemSyncJobParams) Validate() error {
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	return nil
}

var formItemSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "form-item-sync",
	EnabledEnvKeys:  []string{"FORM_ITEM_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"FORM_ITEM_SYNC_SCHEDULE"},
	RunStartEnvKeys: []string{"FORM_ITEM_SYNC_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "",
	DefaultRunStart: false,
	Label:           "form-item-sync",
}

type formItemSyncJobModule struct{ common CommonJobConfig }

func newFormItemSyncJobModule() JobModule            { return &formItemSyncJobModule{} }
func (m *formItemSyncJobModule) Name() string        { return "form-item-sync" }
func (m *formItemSyncJobModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, formItemSyncCommonSpec)
}

func (m *formItemSyncJobModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(formItemSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}
	defaults, err := ResolveJobParams(defaultFormItemSyncJobParams(), override, nil, func(p *formItemSyncJobParams) {
		if cfg.DryRun {
			p.DryRun = true
		}
	})
	if err != nil {
		return fmt.Errorf("decode form-item-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid form-item-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")
	return scheduler.Register(sched, scheduler.JobConfig[formItemSyncJobParams]{
		Name:        m.Name(),
		Description: "Bind required held items (Mega Stones, Primal Orbs, Plates, etc.) onto pokemon_forms (manual/pipeline triggered by default)",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() formItemSyncJobParams { return defaults },
		Validate:    formItemSyncJobParams.Validate,
		Fn: func(ctx context.Context, p formItemSyncJobParams) (any, error) {
			client := wiki52poke.NewCatalogClient(rawDir, p.RefreshRaw, time.Duration(p.Interval*float64(time.Second)))
			return service.NewFormItemSync(st, client).Sync(ctx, service.FormItemSyncRequest{
				IncludeDerived: p.IncludeDerived,
				DryRun:         p.DryRun,
			})
		},
	})
}

// ── evolution-sync ──

type evolutionSyncJobParams struct {
	DexNumbers         []int    `json:"dexNumbers,omitempty"`
	Names              []string `json:"names,omitempty"`
	StartDex           int      `json:"startDex,omitempty"`
	EndDex             int      `json:"endDex,omitempty"`
	Limit              int      `json:"limit,omitempty"`
	IncludeFormChanges *bool    `json:"includeFormChanges,omitempty"`
	DryRun             bool     `json:"dryRun"`
	RefreshRaw         bool     `json:"refreshRaw"`
	Interval           float64  `json:"interval"`
}

func defaultEvolutionSyncJobParams() evolutionSyncJobParams {
	return evolutionSyncJobParams{
		RefreshRaw: true,
		Interval:   1.5,
	}
}

func (p evolutionSyncJobParams) Validate() error {
	if p.StartDex < 0 || p.EndDex < 0 || p.Limit < 0 {
		return fmt.Errorf("startDex, endDex, and limit must be >= 0")
	}
	if p.StartDex > 0 && p.EndDex > 0 && p.StartDex > p.EndDex {
		return fmt.Errorf("startDex must be <= endDex")
	}
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	return nil
}

var evolutionSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "evolution-sync",
	EnabledEnvKeys:  []string{"EVOLUTION_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"EVOLUTION_SYNC_SCHEDULE"},
	RunStartEnvKeys: []string{"EVOLUTION_SYNC_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "",
	DefaultRunStart: false,
	Label:           "evolution-sync",
}

type evolutionSyncJobModule struct{ common CommonJobConfig }

func newEvolutionSyncJobModule() JobModule            { return &evolutionSyncJobModule{} }
func (m *evolutionSyncJobModule) Name() string        { return "evolution-sync" }
func (m *evolutionSyncJobModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, evolutionSyncCommonSpec)
}

func (m *evolutionSyncJobModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(evolutionSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}
	defaults, err := ResolveJobParams(defaultEvolutionSyncJobParams(), override, nil, func(p *evolutionSyncJobParams) {
		if cfg.DryRun {
			p.DryRun = true
		}
	})
	if err != nil {
		return fmt.Errorf("decode evolution-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid evolution-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")
	return scheduler.Register(sched, scheduler.JobConfig[evolutionSyncJobParams]{
		Name:        m.Name(),
		Description: "Sync evolution_chains and synthetic form-change rows from 52Poké Wiki (manual/pipeline triggered by default)",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() evolutionSyncJobParams { return defaults },
		Validate:    evolutionSyncJobParams.Validate,
		Fn: func(ctx context.Context, p evolutionSyncJobParams) (any, error) {
			client := wiki52poke.NewCatalogClient(rawDir, p.RefreshRaw, time.Duration(p.Interval*float64(time.Second)))
			return service.NewEvolutionSync(st, client).Sync(ctx, service.EvolutionSyncRequest{
				DexNumbers:         p.DexNumbers,
				Names:              p.Names,
				StartDex:           p.StartDex,
				EndDex:             p.EndDex,
				Limit:              p.Limit,
				IncludeFormChanges: p.IncludeFormChanges,
				DryRun:             p.DryRun,
			})
		},
	})
}

// ── learnset-sync ──

type learnsetSyncJobParams struct {
	DexNumbers  []int    `json:"dexNumbers,omitempty"`
	Names       []string `json:"names,omitempty"`
	StartDex    int      `json:"startDex,omitempty"`
	EndDex      int      `json:"endDex,omitempty"`
	Generations []int    `json:"generations,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	DryRun      bool     `json:"dryRun"`
	RefreshRaw  bool     `json:"refreshRaw"`
	Interval    float64  `json:"interval"`
}

func defaultLearnsetSyncJobParams() learnsetSyncJobParams {
	return learnsetSyncJobParams{
		Generations: []int{99},
		RefreshRaw:  true,
		Interval:    1.5,
	}
}

func (p learnsetSyncJobParams) Validate() error {
	if p.StartDex < 0 || p.EndDex < 0 || p.Limit < 0 {
		return fmt.Errorf("startDex, endDex, and limit must be >= 0")
	}
	if p.StartDex > 0 && p.EndDex > 0 && p.StartDex > p.EndDex {
		return fmt.Errorf("startDex must be <= endDex")
	}
	for _, g := range p.Generations {
		if g <= 0 {
			return fmt.Errorf("generations must contain positive integers (got %d)", g)
		}
	}
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	return nil
}

var learnsetSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "learnset-sync",
	EnabledEnvKeys:  []string{"LEARNSET_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"LEARNSET_SYNC_SCHEDULE"},
	RunStartEnvKeys: []string{"LEARNSET_SYNC_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "",
	DefaultRunStart: false,
	Label:           "learnset-sync",
}

type learnsetSyncJobModule struct{ common CommonJobConfig }

func newLearnsetSyncJobModule() JobModule            { return &learnsetSyncJobModule{} }
func (m *learnsetSyncJobModule) Name() string        { return "learnset-sync" }
func (m *learnsetSyncJobModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, learnsetSyncCommonSpec)
}

func (m *learnsetSyncJobModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(learnsetSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}
	defaults, err := ResolveJobParams(defaultLearnsetSyncJobParams(), override, nil, func(p *learnsetSyncJobParams) {
		if cfg.DryRun {
			p.DryRun = true
		}
	})
	if err != nil {
		return fmt.Errorf("decode learnset-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid learnset-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")
	return scheduler.Register(sched, scheduler.JobConfig[learnsetSyncJobParams]{
		Name:        m.Name(),
		Description: "Sync pokemon_moves learnsets by generation (e.g. 99=Champions, 10=Gen10) from 52Poké Wiki (manual/pipeline triggered by default)",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() learnsetSyncJobParams { return defaults },
		Validate:    learnsetSyncJobParams.Validate,
		Fn: func(ctx context.Context, p learnsetSyncJobParams) (any, error) {
			client := wiki52poke.NewCatalogClient(rawDir, p.RefreshRaw, time.Duration(p.Interval*float64(time.Second)))
			return service.NewLearnsetSync(st, client).Sync(ctx, service.LearnsetSyncRequest{
				DexNumbers:  p.DexNumbers,
				Names:       p.Names,
				StartDex:    p.StartDex,
				EndDex:      p.EndDex,
				Generations: p.Generations,
				Limit:       p.Limit,
				DryRun:      p.DryRun,
			})
		},
	})
}
