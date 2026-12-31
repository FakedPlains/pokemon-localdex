package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	RegisterModule(newCatalogPipelineJobModule)
}

// canonicalPipelineStepOrder defines the strict foreign-key dependency order for catalog sync:
// Layer 0 (dictionaries) -> Layer 1 (pokemon & forms) -> Layer 2 (form-items, evolutions, learnsets).
var canonicalPipelineStepOrder = []string{
	"ability-sync",
	"item-sync",
	"move-sync",
	"field-effect-sync",
	"pokemon-sync",
	"form-item-sync",
	"evolution-sync",
	"learnset-sync",
}

var allowedPipelineSteps = func() map[string]bool {
	m := make(map[string]bool, len(canonicalPipelineStepOrder))
	for _, s := range canonicalPipelineStepOrder {
		m[s] = true
	}
	return m
}()

// PipelineStepResult summarizes one atomic job invocation inside an orchestrated pipeline.
type PipelineStepResult struct {
	Job      string `json:"job"`
	Success  bool   `json:"success"`
	Duration string `json:"duration,omitempty"`
	Result   any    `json:"result,omitempty"`
	Error    string `json:"error,omitempty"`
}

// CatalogPipelineSummary is the lastRun.result payload of catalog-pipeline.
type CatalogPipelineSummary struct {
	DryRun bool                 `json:"dryRun,omitempty"`
	Mode   string               `json:"mode"`
	Steps  []PipelineStepResult `json:"steps"`
}

type catalogPipelineParams struct {
	Mode                string   `json:"mode,omitempty"`                // missing (default), targeted, all
	Steps               []string `json:"steps,omitempty"`               // optional subset; executed in canonical dependency order
	IncludeFieldEffects bool     `json:"includeFieldEffects,omitempty"` // include field-effect-sync when Steps is empty
	DexNumbers          []int    `json:"dexNumbers,omitempty"`
	Names               []string `json:"names,omitempty"`
	StartDex            int      `json:"startDex,omitempty"`
	EndDex              int      `json:"endDex,omitempty"`
	RefreshGen          int      `json:"refreshGen,omitempty"`
	Generations         []int    `json:"generations,omitempty"` // for learnset-sync (default [99])
	Limit               int      `json:"limit,omitempty"`
	StopOnError         *bool    `json:"stopOnError,omitempty"` // default true
	DryRun              bool     `json:"dryRun"`
	RefreshRaw          bool     `json:"refreshRaw"`
	Interval            float64  `json:"interval"`
}

func defaultCatalogPipelineParams() catalogPipelineParams {
	return catalogPipelineParams{
		Mode:        "missing",
		Generations: []int{99},
		RefreshRaw:  true,
		Interval:    1.5,
	}
}

func (p catalogPipelineParams) Validate() error {
	if m := strings.TrimSpace(strings.ToLower(p.Mode)); m != "" && m != "missing" && m != "all" && m != "targeted" {
		return fmt.Errorf("invalid mode %q (allowed: missing, targeted, all)", p.Mode)
	}
	for _, s := range p.Steps {
		if !allowedPipelineSteps[strings.TrimSpace(s)] {
			return fmt.Errorf("unknown pipeline step %q", s)
		}
	}
	if p.StartDex < 0 || p.EndDex < 0 || p.RefreshGen < 0 || p.Limit < 0 {
		return fmt.Errorf("startDex, endDex, refreshGen, and limit must be >= 0")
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

func resolvePipelineSteps(requested []string, includeFieldEffects bool) []string {
	if len(requested) == 0 {
		out := make([]string, 0, len(canonicalPipelineStepOrder))
		for _, step := range canonicalPipelineStepOrder {
			if step == "field-effect-sync" && !includeFieldEffects {
				continue
			}
			out = append(out, step)
		}
		return out
	}
	want := make(map[string]bool, len(requested))
	for _, s := range requested {
		want[strings.TrimSpace(s)] = true
	}
	// Always execute selected steps in canonical dependency order to preserve FK consistency.
	out := make([]string, 0, len(want))
	for _, step := range canonicalPipelineStepOrder {
		if want[step] {
			out = append(out, step)
		}
	}
	return out
}

// runOrchestratedStep invokes a registered atomic job synchronously through sched.RunJobSync,
// preserving its per-job single-flight lock and /status telemetry.
func runOrchestratedStep(ctx context.Context, sched *scheduler.Scheduler, jobName string, params any) (PipelineStepResult, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return PipelineStepResult{Job: jobName, Success: false, Error: err.Error()}, err
	}
	rec, ran, runErr := sched.RunJobSync(ctx, jobName, "pipeline", string(raw))
	if errors.Is(runErr, scheduler.ErrJobNotFound) {
		msg := fmt.Sprintf("step %q is not registered/enabled", jobName)
		return PipelineStepResult{Job: jobName, Success: false, Error: msg}, errors.New(msg)
	}
	if !ran && runErr == nil {
		msg := fmt.Sprintf("step %q is already running (single-flight conflict)", jobName)
		return PipelineStepResult{Job: jobName, Success: false, Error: msg}, errors.New(msg)
	}
	step := PipelineStepResult{
		Job:     jobName,
		Success: runErr == nil && (rec == nil || rec.Success),
	}
	if rec != nil {
		step.Duration = rec.Duration
		step.Result = rec.Result
		step.Error = rec.Error
	}
	if runErr != nil && step.Error == "" {
		step.Error = runErr.Error()
	}
	return step, runErr
}

func extractUnknownAbilities(res any) []string {
	if sum, ok := res.(*service.PokemonSyncSummary); ok && sum != nil {
		return sum.UnknownAbilities
	}
	return nil
}

var catalogPipelineCommonSpec = CommonJobSpec{
	FlagPrefix:      "catalog-pipeline",
	EnabledEnvKeys:  []string{"CATALOG_PIPELINE_ENABLED"},
	ScheduleEnvKeys: []string{"CATALOG_PIPELINE_SCHEDULE"},
	RunStartEnvKeys: []string{"CATALOG_PIPELINE_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "",
	DefaultRunStart: false,
	Label:           "catalog-pipeline",
}

type catalogPipelineJobModule struct{ common CommonJobConfig }

func newCatalogPipelineJobModule() JobModule            { return &catalogPipelineJobModule{} }
func (m *catalogPipelineJobModule) Name() string        { return "catalog-pipeline" }
func (m *catalogPipelineJobModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, catalogPipelineCommonSpec)
}

func (m *catalogPipelineJobModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	_ *store.Store,
) error {
	schedCfg := m.common.Resolve(catalogPipelineCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}
	defaults, err := ResolveJobParams(defaultCatalogPipelineParams(), override, nil, func(p *catalogPipelineParams) {
		if cfg.DryRun {
			p.DryRun = true
		}
	})
	if err != nil {
		return fmt.Errorf("decode catalog-pipeline params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid catalog-pipeline config: %w", err)
	}

	return scheduler.Register(sched, scheduler.JobConfig[catalogPipelineParams]{
		Name:        m.Name(),
		Description: "Orchestrate atomic catalog sync jobs in dependency order (for new generations like Gen 10+ or full/incremental catch-up)",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() catalogPipelineParams { return defaults },
		Validate:    catalogPipelineParams.Validate,
		Fn: func(ctx context.Context, p catalogPipelineParams) (any, error) {
			return executeCatalogPipeline(ctx, sched, p)
		},
	})
}

func executeCatalogPipeline(ctx context.Context, sched *scheduler.Scheduler, p catalogPipelineParams) (*CatalogPipelineSummary, error) {
	mode := strings.TrimSpace(strings.ToLower(p.Mode))
	if mode == "" {
		mode = "missing"
	}
	stopOnError := p.StopOnError == nil || *p.StopOnError
	steps := resolvePipelineSteps(p.Steps, p.IncludeFieldEffects)
	summary := &CatalogPipelineSummary{
		DryRun: p.DryRun,
		Mode:   mode,
		Steps:  make([]PipelineStepResult, 0, len(steps)),
	}

	var firstErr error
	recordErr := func(err error) bool {
		if err == nil {
			return false
		}
		if firstErr == nil {
			firstErr = err
		}
		return stopOnError
	}

	for _, stepName := range steps {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		var params any
		switch stepName {
		case "ability-sync", "item-sync", "move-sync", "field-effect-sync":
			params = catalogEntityJobParams{
				Mode:       mode,
				Names:      p.Names,
				RefreshGen: p.RefreshGen,
				Limit:      p.Limit,
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			}
		case "pokemon-sync":
			params = pokemonSyncJobParams{
				Mode:       mode,
				DexNumbers: p.DexNumbers,
				Names:      p.Names,
				StartDex:   p.StartDex,
				EndDex:     p.EndDex,
				Limit:      p.Limit,
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			}
		case "form-item-sync":
			params = formItemSyncJobParams{
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			}
		case "evolution-sync":
			params = evolutionSyncJobParams{
				DexNumbers: p.DexNumbers,
				Names:      p.Names,
				StartDex:   p.StartDex,
				EndDex:     p.EndDex,
				Limit:      p.Limit,
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			}
		case "learnset-sync":
			params = learnsetSyncJobParams{
				DexNumbers:  p.DexNumbers,
				Names:       p.Names,
				StartDex:    p.StartDex,
				EndDex:      p.EndDex,
				Generations: p.Generations,
				Limit:       p.Limit,
				DryRun:      p.DryRun,
				RefreshRaw:  p.RefreshRaw,
				Interval:    p.Interval,
			}
		}

		res, err := runOrchestratedStep(ctx, sched, stepName, params)
		summary.Steps = append(summary.Steps, res)
		if recordErr(err) {
			return summary, firstErr
		}

		// Close the loop when pokemon-sync discovers brand-new abilities not yet on the list page
		// (e.g. Legends: Z-A Megas debuting new Champions abilities): fetch those abilities by name
		// and re-run pokemon-sync so ability_id foreign keys are fully linked in one pipeline pass.
		if stepName == "pokemon-sync" && err == nil && !p.DryRun {
			if unknown := extractUnknownAbilities(res.Result); len(unknown) > 0 {
				abRes, abErr := runOrchestratedStep(ctx, sched, "ability-sync", catalogEntityJobParams{
					Mode:       "targeted",
					Names:      unknown,
					DryRun:     p.DryRun,
					RefreshRaw: p.RefreshRaw,
					Interval:   p.Interval,
				})
				summary.Steps = append(summary.Steps, abRes)
				if recordErr(abErr) {
					return summary, firstErr
				}
				if abErr == nil {
					reRes, reErr := runOrchestratedStep(ctx, sched, "pokemon-sync", params)
					summary.Steps = append(summary.Steps, reRes)
					if recordErr(reErr) {
						return summary, firstErr
					}
				}
			}
		}
	}

	return summary, firstErr
}
