package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/datasync"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	RegisterModule(newDexSyncPipelineJobModule)
}

// canonicalPipelineStepOrder defines the strict foreign-key dependency order for full Pokédex sync:
// Layer 0 (base entities) -> Layer 1 (pokemon & forms) -> Layer 2 (form-items, evolutions, learnsets).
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

// DexSyncPipelineSummary is the lastRun.result payload of dex-sync-pipeline.
type DexSyncPipelineSummary struct {
	DryRun bool                 `json:"dryRun,omitempty"`
	Mode   string               `json:"mode"`
	Steps  []PipelineStepResult `json:"steps"`
}

type dexSyncPipelineParams struct {
	Mode                string   `json:"mode,omitempty"`                // missing (default), targeted, all
	Steps               []string `json:"steps,omitempty"`               // optional subset; executed in canonical dependency order
	IncludeFieldEffects bool     `json:"includeFieldEffects,omitempty"` // include field-effect-sync when Steps is empty
	DexNumbers          []int    `json:"dexNumbers,omitempty"`
	Names               []string `json:"names,omitempty"`            // shorthand allowed only when Steps targets a single entity kind
	PokemonNames        []string `json:"pokemonNames,omitempty"`     // targeted species names for pokemon/evolution/learnset steps
	AbilityNames        []string `json:"abilityNames,omitempty"`     // targeted names for ability-sync
	ItemNames           []string `json:"itemNames,omitempty"`        // targeted names for item-sync
	MoveNames           []string `json:"moveNames,omitempty"`        // targeted names for move-sync
	FieldEffectNames    []string `json:"fieldEffectNames,omitempty"` // targeted names for field-effect-sync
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

func pipelineStepEntityKind(step string) string {
	switch step {
	case "ability-sync":
		return "ability"
	case "item-sync":
		return "item"
	case "move-sync":
		return "move"
	case "field-effect-sync":
		return "field-effect"
	case "pokemon-sync", "evolution-sync", "learnset-sync":
		return "pokemon"
	default:
		return ""
	}
}

func (p dexSyncPipelineParams) singleEntityKindForSteps(steps []string) (string, bool) {
	kind := ""
	for _, s := range steps {
		k := pipelineStepEntityKind(s)
		if k == "" {
			continue
		}
		if kind == "" {
			kind = k
		} else if kind != k {
			return "", false
		}
	}
	return kind, kind != ""
}

func validateDexNumbers(dexNumbers []int) error {
	for _, d := range dexNumbers {
		if d <= 0 {
			return fmt.Errorf("dexNumbers must contain positive integers (got %d)", d)
		}
	}
	return nil
}

func hasPositiveInt(values []int) bool {
	for _, v := range values {
		if v > 0 {
			return true
		}
	}
	return false
}

func cleanNonEmptyStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (p dexSyncPipelineParams) stepTargetNames(step string, steps []string) []string {
	var dedicated []string
	switch pipelineStepEntityKind(step) {
	case "ability":
		dedicated = p.AbilityNames
	case "item":
		dedicated = p.ItemNames
	case "move":
		dedicated = p.MoveNames
	case "field-effect":
		dedicated = p.FieldEffectNames
	case "pokemon":
		dedicated = p.PokemonNames
	}
	dedicated = cleanNonEmptyStrings(dedicated)
	names := cleanNonEmptyStrings(p.Names)
	if len(names) == 0 {
		return dedicated
	}
	if soleKind, ok := p.singleEntityKindForSteps(steps); ok && soleKind == pipelineStepEntityKind(step) {
		if len(dedicated) == 0 {
			return names
		}
		merged := make([]string, 0, len(dedicated)+len(names))
		merged = append(merged, dedicated...)
		merged = append(merged, names...)
		return merged
	}
	return dedicated
}

func defaultDexSyncPipelineParams() dexSyncPipelineParams {
	return dexSyncPipelineParams{
		Mode:        "missing",
		Generations: []int{99},
		RefreshRaw:  true,
		Interval:    1.5,
	}
}

func (p dexSyncPipelineParams) hasExplicitPokemonFilter(steps []string) bool {
	return hasPositiveInt(p.DexNumbers) || len(p.stepTargetNames("pokemon-sync", steps)) > 0 || p.StartDex > 0 || p.EndDex > 0
}

func (p dexSyncPipelineParams) Validate() error {
	mode := strings.TrimSpace(strings.ToLower(p.Mode))
	if mode != "" && mode != "missing" && mode != "all" && mode != "targeted" {
		return fmt.Errorf("invalid mode %q (allowed: missing, targeted, all)", p.Mode)
	}
	if mode == "" {
		mode = "missing"
	}
	for _, s := range p.Steps {
		if !allowedPipelineSteps[strings.TrimSpace(s)] {
			return fmt.Errorf("unknown pipeline step %q", s)
		}
	}
	if err := validateDexNumbers(p.DexNumbers); err != nil {
		return err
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
	resolved := resolvePipelineSteps(p.Steps, p.IncludeFieldEffects)
	// Reject ambiguous `names` when steps span multiple entity types so a species name
	// like "皮卡丘" can never be forwarded to ability-sync/item-sync/move-sync.
	if len(p.Names) > 0 {
		if _, single := p.singleEntityKindForSteps(resolved); !single {
			return fmt.Errorf("names is ambiguous across multiple entity steps; specify single-entity steps or use pokemonNames, abilityNames, itemNames, moveNames, or fieldEffectNames")
		}
	}
	// Reject missing-mode runs that invoke evolution-sync/learnset-sync without pokemon-sync
	// and without an explicit filter, preventing accidental full-Pokédex Layer 2 scrapes.
	if mode == "missing" && !p.hasExplicitPokemonFilter(resolved) {
		hasPokemonStep := false
		hasDerivedSpeciesStep := false
		for _, s := range resolved {
			switch s {
			case "pokemon-sync":
				hasPokemonStep = true
			case "evolution-sync", "learnset-sync":
				hasDerivedSpeciesStep = true
			}
		}
		if hasDerivedSpeciesStep && !hasPokemonStep {
			return fmt.Errorf("missing mode with evolution-sync/learnset-sync and without pokemon-sync requires an explicit filter (dexNumbers, pokemonNames, startDex, or endDex) or mode=all")
		}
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

func extractPokemonSyncOutcome(res any) (syncedDex []int, unknownAbilities []string, unknownAbilityDex []int) {
	sum, ok := res.(*datasync.PokemonSyncSummary)
	if !ok || sum == nil {
		return nil, nil, nil
	}
	return sum.SyncedDexNumbers, sum.UnknownAbilities, sum.UnknownAbilityDexNumbers
}

func mergeSortedUniqueInts(dst []int, extra []int) []int {
	if len(extra) == 0 {
		return dst
	}
	seen := make(map[int]bool, len(dst)+len(extra))
	out := make([]int, 0, len(dst)+len(extra))
	for _, v := range dst {
		if v > 0 && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, v := range extra {
		if v > 0 && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Ints(out)
	return out
}

var dexSyncPipelineCommonSpec = CommonJobSpec{
	FlagPrefix:      "dex-sync-pipeline",
	EnabledEnvKeys:  []string{"DEX_SYNC_PIPELINE_ENABLED"},
	ScheduleEnvKeys: []string{"DEX_SYNC_PIPELINE_SCHEDULE"},
	RunStartEnvKeys: []string{"DEX_SYNC_PIPELINE_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "",
	DefaultRunStart: false,
	Label:           "dex-sync-pipeline",
}

type dexSyncPipelineJobModule struct{ common CommonJobConfig }

func newDexSyncPipelineJobModule() JobModule            { return &dexSyncPipelineJobModule{} }
func (m *dexSyncPipelineJobModule) Name() string        { return "dex-sync-pipeline" }
func (m *dexSyncPipelineJobModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, dexSyncPipelineCommonSpec)
}

func (m *dexSyncPipelineJobModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	_ *store.Store,
) error {
	schedCfg := m.common.Resolve(dexSyncPipelineCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}
	defaults, err := ResolveJobParams(defaultDexSyncPipelineParams(), override, nil, func(p *dexSyncPipelineParams) {
		if cfg.DryRun {
			p.DryRun = true
		}
	})
	if err != nil {
		return fmt.Errorf("decode dex-sync-pipeline params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid dex-sync-pipeline config: %w", err)
	}

	return scheduler.Register(sched, scheduler.JobConfig[dexSyncPipelineParams]{
		Name:        m.Name(),
		Description: "Orchestrate all atomic Pokédex sync jobs in dependency order (for new generations like Gen 10+ or full/incremental catch-up)",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() dexSyncPipelineParams { return defaults },
		Validate:    dexSyncPipelineParams.Validate,
		Fn: func(ctx context.Context, p dexSyncPipelineParams) (any, error) {
			return executeDexSyncPipeline(ctx, sched, p)
		},
	})
}

func executeDexSyncPipeline(ctx context.Context, sched *scheduler.Scheduler, p dexSyncPipelineParams) (*DexSyncPipelineSummary, error) {
	mode := strings.TrimSpace(strings.ToLower(p.Mode))
	if mode == "" {
		mode = "missing"
	}
	stopOnError := p.StopOnError == nil || *p.StopOnError
	steps := resolvePipelineSteps(p.Steps, p.IncludeFieldEffects)
	summary := &DexSyncPipelineSummary{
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

	ranPokemonSync := false
	var syncedPokemonDex []int
	pokemonNames := p.stepTargetNames("pokemon-sync", steps)
	hasFilter := p.hasExplicitPokemonFilter(steps)
	explicitStepSet := make(map[string]bool, len(p.Steps))
	for _, s := range p.Steps {
		explicitStepSet[strings.TrimSpace(s)] = true
	}

	for _, stepName := range steps {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		var params any
		switch stepName {
		case "ability-sync", "item-sync", "move-sync", "field-effect-sync":
			stepNames := p.stepTargetNames(stepName, steps)
			if mode == "targeted" && len(stepNames) == 0 && p.RefreshGen == 0 {
				summary.Steps = append(summary.Steps, PipelineStepResult{
					Job:     stepName,
					Success: true,
					Result: map[string]any{
						"skipped": true,
						"reason":  "targeted mode without explicit filter for this entity",
					},
				})
				continue
			}
			stepRefreshGen := p.RefreshGen
			if stepName == "item-sync" {
				// 52Poké's item list has no introduced-generation column, so item-sync rejects refreshGen.
				// In targeted mode with only refreshGen (no item names), skip cleanly instead of aborting the pipeline.
				if mode == "targeted" && len(stepNames) == 0 {
					summary.Steps = append(summary.Steps, PipelineStepResult{
						Job:     stepName,
						Success: true,
						Result: map[string]any{
							"skipped": true,
							"reason":  "item-sync does not support refreshGen without explicit item names",
						},
					})
					continue
				}
				stepRefreshGen = 0
			}
			params = baseEntityJobParams{
				Mode:       mode,
				Names:      stepNames,
				RefreshGen: stepRefreshGen,
				Limit:      p.Limit,
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			}
		case "pokemon-sync":
			if mode == "targeted" && !hasFilter {
				summary.Steps = append(summary.Steps, PipelineStepResult{
					Job:     stepName,
					Success: true,
					Result: map[string]any{
						"skipped": true,
						"reason":  "targeted mode without explicit pokemon filter",
					},
				})
				continue
			}
			params = pokemonSyncJobParams{
				Mode:       mode,
				DexNumbers: p.DexNumbers,
				Names:      pokemonNames,
				StartDex:   p.StartDex,
				EndDex:     p.EndDex,
				Limit:      p.Limit,
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			}
		case "form-item-sync":
			if mode == "targeted" && !explicitStepSet["form-item-sync"] {
				summary.Steps = append(summary.Steps, PipelineStepResult{
					Job:     stepName,
					Success: true,
					Result: map[string]any{
						"skipped": true,
						"reason":  "targeted mode skips global form-item-sync unless explicitly requested in steps",
					},
				})
				continue
			}
			params = formItemSyncJobParams{
				DryRun:     p.DryRun,
				RefreshRaw: p.RefreshRaw,
				Interval:   p.Interval,
			}
		case "evolution-sync", "learnset-sync":
			// Layer 2 species-scoped jobs have no built-in "missing" mode and default to scanning
			// the entire Pokédex when filters are empty. Scope them explicitly by pipeline mode:
			// - missing + ran pokemon-sync: sync only newly synced species (skip when 0).
			// - missing without pokemon-sync & without filter: fail closed.
			// - targeted without filter: skip to match Layer 0/1 targeted semantics.
			dexNumbers := p.DexNumbers
			names := pokemonNames
			startDex := p.StartDex
			endDex := p.EndDex
			limit := p.Limit
			switch mode {
			case "missing":
				if ranPokemonSync {
					if len(syncedPokemonDex) == 0 {
						summary.Steps = append(summary.Steps, PipelineStepResult{
							Job:     stepName,
							Success: true,
							Result: map[string]any{
								"skipped": true,
								"reason":  "no new pokemon synced in missing mode",
							},
						})
						continue
					}
					dexNumbers = syncedPokemonDex
					names = nil
					startDex = 0
					endDex = 0
					limit = 0
				} else if !hasFilter {
					err := fmt.Errorf("%s cannot run in missing mode without pokemon-sync or explicit filter", stepName)
					summary.Steps = append(summary.Steps, PipelineStepResult{
						Job:     stepName,
						Success: false,
						Error:   err.Error(),
					})
					if recordErr(err) {
						return summary, firstErr
					}
					continue
				}
			case "targeted":
				if !hasFilter {
					summary.Steps = append(summary.Steps, PipelineStepResult{
						Job:     stepName,
						Success: true,
						Result: map[string]any{
							"skipped": true,
							"reason":  "targeted mode without explicit pokemon filter",
						},
					})
					continue
				}
			}

			if stepName == "evolution-sync" {
				params = evolutionSyncJobParams{
					DexNumbers: dexNumbers,
					Names:      names,
					StartDex:   startDex,
					EndDex:     endDex,
					Limit:      limit,
					DryRun:     p.DryRun,
					RefreshRaw: p.RefreshRaw,
					Interval:   p.Interval,
				}
			} else {
				params = learnsetSyncJobParams{
					DexNumbers:  dexNumbers,
					Names:       names,
					StartDex:    startDex,
					EndDex:      endDex,
					Generations: p.Generations,
					Limit:       limit,
					DryRun:      p.DryRun,
					RefreshRaw:  p.RefreshRaw,
					Interval:    p.Interval,
				}
			}
		}

		res, err := runOrchestratedStep(ctx, sched, stepName, params)
		summary.Steps = append(summary.Steps, res)
		if stepName == "pokemon-sync" {
			ranPokemonSync = true
		}
		if recordErr(err) {
			return summary, firstErr
		}

		// Close the loop when pokemon-sync discovers brand-new abilities not yet on the list page
		// (e.g. Legends: Z-A Megas debuting new Champions abilities): fetch those abilities by name
		// and re-run pokemon-sync in targeted mode for only the affected species (reusing the fresh
		// local snapshot) so ability_id foreign keys are linked without skipping newly inserted
		// rows in missing mode or re-scraping the entire Pokédex in all mode.
		if stepName == "pokemon-sync" && err == nil {
			syncedDex, unknown, unknownDex := extractPokemonSyncOutcome(res.Result)
			syncedPokemonDex = mergeSortedUniqueInts(syncedPokemonDex, syncedDex)

			if !p.DryRun && len(unknown) > 0 {
				abRes, abErr := runOrchestratedStep(ctx, sched, "ability-sync", baseEntityJobParams{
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
					targetDex := unknownDex
					if len(targetDex) == 0 {
						targetDex = syncedDex
					}
					backfillParams := pokemonSyncJobParams{
						Mode:       "targeted",
						DexNumbers: targetDex,
						DryRun:     p.DryRun,
						RefreshRaw: false,
						Interval:   p.Interval,
					}
					if len(backfillParams.DexNumbers) == 0 && hasFilter {
						backfillParams.DexNumbers = p.DexNumbers
						backfillParams.Names = pokemonNames
						backfillParams.StartDex = p.StartDex
						backfillParams.EndDex = p.EndDex
					}
					if len(backfillParams.DexNumbers) > 0 || len(backfillParams.Names) > 0 ||
						backfillParams.StartDex > 0 || backfillParams.EndDex > 0 {
						reRes, reErr := runOrchestratedStep(ctx, sched, "pokemon-sync", backfillParams)
						summary.Steps = append(summary.Steps, reRes)
						if recordErr(reErr) {
							return summary, firstErr
						}
						if reErr == nil {
							reSynced, _, _ := extractPokemonSyncOutcome(reRes.Result)
							syncedPokemonDex = mergeSortedUniqueInts(syncedPokemonDex, reSynced)
						}
					}
				}
			}
		}
	}

	return summary, firstErr
}
