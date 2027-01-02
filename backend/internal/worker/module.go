package worker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

// JobOverride represents declarative configuration for a single job in jobs.json
// or WORKER_JOBS_JSON. Omitted fields inherit the job module's built-in defaults.
type JobOverride struct {
	Enabled    *bool           `json:"enabled,omitempty"`
	Schedule   *string         `json:"schedule,omitempty"`
	RunOnStart *bool           `json:"runOnStart,omitempty"`
	Params     json.RawMessage `json:"params,omitempty"`

	// paramsLayers holds ordered raw JSON param objects when both file and inline
	// configs specify params, allowing field-level merge via sequential DecodeParams.
	paramsLayers []json.RawMessage
}

// JobsConfig is the root schema for declarative worker job configuration.
type JobsConfig struct {
	Jobs map[string]JobOverride `json:"jobs"`
}

// JobModule is the self-contained plugin contract implemented by every worker job.
// To add a new job: create internal/worker/job_<name>.go, implement JobModule,
// and call RegisterModule in init(). cmd/worker/main.go and worker.go require zero changes.
type JobModule interface {
	Name() string
	BindFlags(cmd *cobra.Command)
	Register(sched *scheduler.Scheduler, cfg Config, override *JobOverride, cmd *cobra.Command, st *store.Store) error
}

// moduleFactories holds all registered job module constructors.
// Factories (rather than singletons) guarantee clean state per CLI invocation / test run.
var moduleFactories []func() JobModule

// RegisterModule appends a JobModule factory to the worker's global plugin registry.
func RegisterModule(factory func() JobModule) {
	if factory == nil {
		return
	}
	moduleFactories = append(moduleFactories, factory)
}

// InstantiateModules returns fresh instances of all registered JobModule plugins sorted by Name().
func InstantiateModules() []JobModule {
	mods := make([]JobModule, 0, len(moduleFactories))
	for _, fn := range moduleFactories {
		mods = append(mods, fn())
	}
	sort.Slice(mods, func(i, j int) bool {
		return mods[i].Name() < mods[j].Name()
	})
	return mods
}

// ── Common Scheduling Config Base (Shared by All Jobs) ──

// CommonJobConfig captures scheduling fields shared by every periodic job.
type CommonJobConfig struct {
	Enabled    bool
	Schedule   string
	RunOnStart bool
}

// CommonJobSpec defines flag/env names and built-in defaults for CommonJobConfig.
type CommonJobSpec struct {
	FlagPrefix      string
	EnabledEnvKeys  []string
	ScheduleEnvKeys []string
	RunStartEnvKeys []string
	DefaultEnabled  bool
	DefaultSchedule string
	DefaultRunStart bool
	Label           string
}

// BindFlags registers --<prefix>-enabled, --<prefix>-schedule, and --<prefix>-run-on-start
// on cmd using built-in defaults overridden by any set env vars (for --help accuracy).
func (c *CommonJobConfig) BindFlags(cmd *cobra.Command, spec CommonJobSpec) {
	c.Enabled = envBoolFirst(spec.DefaultEnabled, spec.EnabledEnvKeys...)
	c.Schedule = envFirst(spec.DefaultSchedule, spec.ScheduleEnvKeys...)
	c.RunOnStart = envBoolFirst(spec.DefaultRunStart, spec.RunStartEnvKeys...)

	f := cmd.Flags()
	f.BoolVar(&c.Enabled, spec.FlagPrefix+"-enabled", c.Enabled,
		fmt.Sprintf("Enable the %s job (env %s)", spec.Label, strings.Join(spec.EnabledEnvKeys, " / ")))
	f.StringVar(&c.Schedule, spec.FlagPrefix+"-schedule", c.Schedule,
		fmt.Sprintf("Cron schedule for %s job (env %s)", spec.Label, strings.Join(spec.ScheduleEnvKeys, " / ")))
	f.BoolVar(&c.RunOnStart, spec.FlagPrefix+"-run-on-start", c.RunOnStart,
		fmt.Sprintf("Run %s immediately on worker startup (env %s)", spec.Label, strings.Join(spec.RunStartEnvKeys, " / ")))
}

// Resolve computes the final scheduling config with strict precedence:
// built-in default < JSON override < env var (if explicitly set) < CLI flag (if explicitly passed).
func (c CommonJobConfig) Resolve(spec CommonJobSpec, override *JobOverride, cmd *cobra.Command) CommonJobConfig {
	out := CommonJobConfig{
		Enabled:    spec.DefaultEnabled,
		Schedule:   spec.DefaultSchedule,
		RunOnStart: spec.DefaultRunStart,
	}

	// 1. Declarative JSON config override
	if override != nil {
		if override.Enabled != nil {
			out.Enabled = *override.Enabled
		}
		if override.Schedule != nil {
			// Explicit "schedule": "" in jobs.json / WORKER_JOBS_JSON clears a non-empty built-in Cron.
			out.Schedule = strings.TrimSpace(*override.Schedule)
		}
		if override.RunOnStart != nil {
			out.RunOnStart = *override.RunOnStart
		}
	}

	// 2. Environment variables (only when explicitly set)
	if v, ok := lookupEnvBoolFirst(spec.EnabledEnvKeys...); ok {
		out.Enabled = v
	}
	if v, ok := lookupEnvFirst(spec.ScheduleEnvKeys...); ok {
		out.Schedule = v
	}
	if v, ok := lookupEnvBoolFirst(spec.RunStartEnvKeys...); ok {
		out.RunOnStart = v
	}

	// 3. Explicit CLI flags
	if flagChanged(cmd, spec.FlagPrefix+"-enabled") {
		out.Enabled = c.Enabled
	}
	if flagChanged(cmd, spec.FlagPrefix+"-schedule") {
		out.Schedule = c.Schedule
	}
	if flagChanged(cmd, spec.FlagPrefix+"-run-on-start") {
		out.RunOnStart = c.RunOnStart
	}

	return out
}

func (o *JobOverride) paramRawLayers() []json.RawMessage {
	if o == nil {
		return nil
	}
	if len(o.paramsLayers) > 0 {
		return o.paramsLayers
	}
	if len(bytes.TrimSpace(o.Params)) > 0 {
		return []json.RawMessage{o.Params}
	}
	return nil
}

// ResolveJobParams merges a job's strongly-typed parameter struct in strict precedence:
// built-in default < JSON override.params (file then inline) < env vars (if set) < CLI flags (if passed).
// JSON params reuse scheduler.DecodeParams so jobs.json and POST /trigger/{job} share one schema.
func ResolveJobParams[P any](
	defaults P,
	override *JobOverride,
	applyEnv func(*P),
	applyFlags func(*P),
) (P, error) {
	p := defaults
	for _, layer := range override.paramRawLayers() {
		raw := strings.TrimSpace(string(layer))
		if raw == "" || raw == "null" {
			continue
		}
		if err := scheduler.DecodeParams(raw, &p); err != nil {
			return p, err
		}
	}
	if applyEnv != nil {
		applyEnv(&p)
	}
	if applyFlags != nil {
		applyFlags(&p)
	}
	return p, nil
}

// ── Declarative JSON Loader ──

// LoadJobsConfig loads and merges optional file-based (WORKER_JOBS_CONFIG / --jobs-config)
// and inline (WORKER_JOBS_JSON) declarative job configuration.
func LoadJobsConfig(path, inlineJSON string) (*JobsConfig, error) {
	merged := &JobsConfig{
		Jobs: make(map[string]JobOverride),
	}

	trimmedPath := strings.TrimSpace(path)
	if trimmedPath != "" {
		data, err := os.ReadFile(trimmedPath)
		if err != nil {
			return nil, fmt.Errorf("read jobs config %q: %w", trimmedPath, err)
		}
		fileCfg, err := decodeJobsConfig(data)
		if err != nil {
			return nil, fmt.Errorf("parse jobs config %q: %w", trimmedPath, err)
		}
		for name, ov := range fileCfg.Jobs {
			merged.Jobs[name] = ov
		}
	}

	trimmedInline := strings.TrimSpace(inlineJSON)
	if trimmedInline != "" {
		inlineCfg, err := decodeJobsConfig([]byte(trimmedInline))
		if err != nil {
			return nil, fmt.Errorf("parse WORKER_JOBS_JSON: %w", err)
		}
		for name, ov := range inlineCfg.Jobs {
			if prev, exists := merged.Jobs[name]; exists {
				merged.Jobs[name] = mergeJobOverride(prev, ov)
			} else {
				merged.Jobs[name] = ov
			}
		}
	}

	return merged, nil
}

func decodeJobsConfig(data []byte) (*JobsConfig, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return &JobsConfig{Jobs: map[string]JobOverride{}}, nil
	}
	var cfg JobsConfig
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing JSON content")
	}
	if cfg.Jobs == nil {
		cfg.Jobs = map[string]JobOverride{}
	}
	return &cfg, nil
}

func mergeJobOverride(base, overlay JobOverride) JobOverride {
	out := base
	if overlay.Enabled != nil {
		out.Enabled = overlay.Enabled
	}
	if overlay.Schedule != nil {
		out.Schedule = overlay.Schedule
	}
	if overlay.RunOnStart != nil {
		out.RunOnStart = overlay.RunOnStart
	}
	layers := append([]json.RawMessage{}, base.paramRawLayers()...)
	layers = append(layers, overlay.paramRawLayers()...)
	if len(layers) > 0 {
		out.paramsLayers = layers
		out.Params = layers[len(layers)-1]
	}
	return out
}

// ── Env & Flag Helpers ──

func flagChanged(cmd *cobra.Command, name string) bool {
	return cmd != nil && cmd.Flags().Changed(name)
}

func lookupEnvFirst(keys ...string) (string, bool) {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v, true
		}
	}
	return "", false
}

func envFirst(fallback string, keys ...string) string {
	if v, ok := lookupEnvFirst(keys...); ok {
		return v
	}
	return fallback
}

func lookupEnvBoolFirst(keys ...string) (bool, bool) {
	for _, k := range keys {
		v := strings.TrimSpace(strings.ToLower(os.Getenv(k)))
		switch v {
		case "1", "true", "yes", "on":
			return true, true
		case "0", "false", "no", "off":
			return false, true
		}
	}
	return false, false
}

func envBoolFirst(fallback bool, keys ...string) bool {
	if v, ok := lookupEnvBoolFirst(keys...); ok {
		return v
	}
	return fallback
}

func lookupEnvIntFirst(keys ...string) (int, bool) {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if parsed, err := strconv.Atoi(v); err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}

func envIntFirst(fallback int, keys ...string) int {
	if v, ok := lookupEnvIntFirst(keys...); ok {
		return v
	}
	return fallback
}

func lookupEnvFloatFirst(keys ...string) (float64, bool) {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if parsed, err := strconv.ParseFloat(v, 64); err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}

func envFloatFirst(fallback float64, keys ...string) float64 {
	if v, ok := lookupEnvFloatFirst(keys...); ok {
		return v
	}
	return fallback
}
