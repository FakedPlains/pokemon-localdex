package worker

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/datasync"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

func init() {
	RegisterModule(func() JobModule { return newBaseEntityJobModule(abilitySyncJobSpec) })
	RegisterModule(func() JobModule { return newBaseEntityJobModule(itemSyncJobSpec) })
	RegisterModule(func() JobModule { return newBaseEntityJobModule(moveSyncJobSpec) })
	RegisterModule(func() JobModule { return newBaseEntityJobModule(fieldEffectSyncJobSpec) })
}

// baseEntityJobParams is the shared jobs.json / POST /trigger parameter schema for
// independent base-entity sync jobs (ability-sync, item-sync, move-sync, field-effect-sync).
type baseEntityJobParams struct {
	Mode       string   `json:"mode,omitempty"`       // missing (default), targeted, all
	Names      []string `json:"names,omitempty"`      // exact Simplified Chinese names
	RefreshGen int      `json:"refreshGen,omitempty"` // sync entries introduced in this generation
	Limit      int      `json:"limit,omitempty"`      // 0 = unlimited
	DryRun     bool     `json:"dryRun"`
	RefreshRaw bool     `json:"refreshRaw"`
	Interval   float64  `json:"interval"`
}

func defaultBaseEntityJobParams() baseEntityJobParams {
	return baseEntityJobParams{
		RefreshRaw: true,
		Interval:   1.5,
	}
}

func (p baseEntityJobParams) Validate() error {
	if m := strings.TrimSpace(strings.ToLower(p.Mode)); m != "" && m != "missing" && m != "all" && m != "targeted" {
		return fmt.Errorf("invalid mode %q (allowed: missing, targeted, all)", p.Mode)
	}
	if p.RefreshGen < 0 {
		return fmt.Errorf("refreshGen must be >= 0")
	}
	if p.Limit < 0 {
		return fmt.Errorf("limit must be >= 0")
	}
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	return nil
}

type baseEntityJobSpec struct {
	name               string
	description        string
	disallowRefreshGen bool
	commonSpec         CommonJobSpec
	run                func(ctx context.Context, st *store.Store, client *wiki52poke.Client, req datasync.EntitySyncRequest) (*datasync.EntitySyncSummary, error)
}

var (
	abilitySyncJobSpec = baseEntityJobSpec{
		name:        "ability-sync",
		description: "Sync abilities and ability_generation_records from 52Poké Wiki (manual/pipeline triggered by default)",
		commonSpec: CommonJobSpec{
			FlagPrefix:      "ability-sync",
			EnabledEnvKeys:  []string{"ABILITY_SYNC_ENABLED"},
			ScheduleEnvKeys: []string{"ABILITY_SYNC_SCHEDULE"},
			RunStartEnvKeys: []string{"ABILITY_SYNC_RUN_ON_START"},
			DefaultEnabled:  true,
			DefaultSchedule: "",
			DefaultRunStart: false,
			Label:           "ability-sync",
		},
		run: func(ctx context.Context, st *store.Store, client *wiki52poke.Client, req datasync.EntitySyncRequest) (*datasync.EntitySyncSummary, error) {
			return datasync.NewAbilitySync(st, client).Sync(ctx, req)
		},
	}
	itemSyncJobSpec = baseEntityJobSpec{
		name:               "item-sync",
		description:        "Sync items and item_generation_records from 52Poké Wiki (manual/pipeline triggered by default)",
		disallowRefreshGen: true,
		commonSpec: CommonJobSpec{
			FlagPrefix:      "item-sync",
			EnabledEnvKeys:  []string{"ITEM_SYNC_ENABLED"},
			ScheduleEnvKeys: []string{"ITEM_SYNC_SCHEDULE"},
			RunStartEnvKeys: []string{"ITEM_SYNC_RUN_ON_START"},
			DefaultEnabled:  true,
			DefaultSchedule: "",
			DefaultRunStart: false,
			Label:           "item-sync",
		},
		run: func(ctx context.Context, st *store.Store, client *wiki52poke.Client, req datasync.EntitySyncRequest) (*datasync.EntitySyncSummary, error) {
			return datasync.NewItemSync(st, client).Sync(ctx, req)
		},
	}
	moveSyncJobSpec = baseEntityJobSpec{
		name:        "move-sync",
		description: "Sync moves and move_generation_records from 52Poké Wiki (manual/pipeline triggered by default)",
		commonSpec: CommonJobSpec{
			FlagPrefix:      "move-sync",
			EnabledEnvKeys:  []string{"MOVE_SYNC_ENABLED"},
			ScheduleEnvKeys: []string{"MOVE_SYNC_SCHEDULE"},
			RunStartEnvKeys: []string{"MOVE_SYNC_RUN_ON_START"},
			DefaultEnabled:  true,
			DefaultSchedule: "",
			DefaultRunStart: false,
			Label:           "move-sync",
		},
		run: func(ctx context.Context, st *store.Store, client *wiki52poke.Client, req datasync.EntitySyncRequest) (*datasync.EntitySyncSummary, error) {
			return datasync.NewMoveSync(st, client).Sync(ctx, req)
		},
	}
	fieldEffectSyncJobSpec = baseEntityJobSpec{
		name:        "field-effect-sync",
		description: "Sync field_effects and field_effect_generation_records from 52Poké Wiki (manual/pipeline triggered by default)",
		commonSpec: CommonJobSpec{
			FlagPrefix:      "field-effect-sync",
			EnabledEnvKeys:  []string{"FIELD_EFFECT_SYNC_ENABLED"},
			ScheduleEnvKeys: []string{"FIELD_EFFECT_SYNC_SCHEDULE"},
			RunStartEnvKeys: []string{"FIELD_EFFECT_SYNC_RUN_ON_START"},
			DefaultEnabled:  true,
			DefaultSchedule: "",
			DefaultRunStart: false,
			Label:           "field-effect-sync",
		},
		run: func(ctx context.Context, st *store.Store, client *wiki52poke.Client, req datasync.EntitySyncRequest) (*datasync.EntitySyncSummary, error) {
			return datasync.NewFieldEffectSync(st, client).Sync(ctx, req)
		},
	}
)

type baseEntityJobModule struct {
	spec   baseEntityJobSpec
	common CommonJobConfig
}

func newBaseEntityJobModule(spec baseEntityJobSpec) JobModule {
	return &baseEntityJobModule{spec: spec}
}

func (m *baseEntityJobModule) Name() string { return m.spec.name }

func (m *baseEntityJobModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, m.spec.commonSpec)
}

func (m *baseEntityJobModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(m.spec.commonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}
	defaults, err := ResolveJobParams(
		defaultBaseEntityJobParams(),
		override,
		nil,
		func(p *baseEntityJobParams) {
			if cfg.DryRun {
				p.DryRun = true
			}
		},
	)
	if err != nil {
		return fmt.Errorf("decode %s params: %w", m.spec.name, err)
	}
	validateParams := func(p baseEntityJobParams) error {
		if err := p.Validate(); err != nil {
			return err
		}
		if m.spec.disallowRefreshGen && p.RefreshGen > 0 {
			return fmt.Errorf("%s does not support refreshGen (52Poké item list has no introduced generation column); use mode=missing, mode=all, or explicit names", m.spec.name)
		}
		return nil
	}
	if err := validateParams(defaults); err != nil {
		return fmt.Errorf("invalid %s config: %w", m.spec.name, err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")
	runFn := m.spec.run
	return scheduler.Register(sched, scheduler.JobConfig[baseEntityJobParams]{
		Name:        m.spec.name,
		Description: m.spec.description,
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() baseEntityJobParams { return defaults },
		Validate:    validateParams,
		Fn: func(ctx context.Context, p baseEntityJobParams) (any, error) {
			client := wiki52poke.NewClient(rawDir, p.RefreshRaw, time.Duration(p.Interval*float64(time.Second)))
			return runFn(ctx, st, client, datasync.EntitySyncRequest{
				Mode:       p.Mode,
				Names:      p.Names,
				RefreshGen: p.RefreshGen,
				Limit:      p.Limit,
				DryRun:     p.DryRun,
			})
		},
	})
}
