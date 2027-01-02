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
	RegisterModule(newPokemonSyncJobModule)
}

type pokemonSyncJobParams struct {
	Mode       string   `json:"mode,omitempty"` // missing (default), targeted, all
	DexNumbers []int    `json:"dexNumbers,omitempty"`
	Names      []string `json:"names,omitempty"`
	StartDex   int      `json:"startDex,omitempty"`
	EndDex     int      `json:"endDex,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	DryRun     bool     `json:"dryRun"`
	RefreshRaw bool     `json:"refreshRaw"`
	Interval   float64  `json:"interval"`
}

func defaultPokemonSyncJobParams() pokemonSyncJobParams {
	return pokemonSyncJobParams{
		RefreshRaw: true,
		Interval:   1.5,
	}
}

func (p pokemonSyncJobParams) Validate() error {
	if m := strings.TrimSpace(strings.ToLower(p.Mode)); m != "" && m != "missing" && m != "all" && m != "targeted" {
		return fmt.Errorf("invalid mode %q (allowed: missing, targeted, all)", p.Mode)
	}
	if err := validateDexNumbers(p.DexNumbers); err != nil {
		return err
	}
	if p.StartDex < 0 || p.EndDex < 0 {
		return fmt.Errorf("startDex and endDex must be >= 0")
	}
	if p.StartDex > 0 && p.EndDex > 0 && p.StartDex > p.EndDex {
		return fmt.Errorf("startDex must be <= endDex")
	}
	if p.Limit < 0 {
		return fmt.Errorf("limit must be >= 0")
	}
	if p.Interval <= 0 {
		return fmt.Errorf("interval must be > 0")
	}
	return nil
}

var pokemonSyncCommonSpec = CommonJobSpec{
	FlagPrefix:      "pokemon-sync",
	EnabledEnvKeys:  []string{"POKEMON_SYNC_ENABLED"},
	ScheduleEnvKeys: []string{"POKEMON_SYNC_SCHEDULE"},
	RunStartEnvKeys: []string{"POKEMON_SYNC_RUN_ON_START"},
	DefaultEnabled:  true,
	DefaultSchedule: "",
	DefaultRunStart: false,
	Label:           "pokemon-sync",
}

type pokemonSyncJobModule struct {
	common CommonJobConfig
}

func newPokemonSyncJobModule() JobModule {
	return &pokemonSyncJobModule{}
}

func (m *pokemonSyncJobModule) Name() string { return "pokemon-sync" }

func (m *pokemonSyncJobModule) BindFlags(cmd *cobra.Command) {
	m.common.BindFlags(cmd, pokemonSyncCommonSpec)
}

func (m *pokemonSyncJobModule) Register(
	sched *scheduler.Scheduler,
	cfg Config,
	override *JobOverride,
	cmd *cobra.Command,
	st *store.Store,
) error {
	schedCfg := m.common.Resolve(pokemonSyncCommonSpec, override, cmd)
	if !schedCfg.Enabled {
		return nil
	}
	defaults, err := ResolveJobParams(
		defaultPokemonSyncJobParams(),
		override,
		nil,
		func(p *pokemonSyncJobParams) {
			if cfg.DryRun {
				p.DryRun = true
			}
		},
	)
	if err != nil {
		return fmt.Errorf("decode pokemon-sync params: %w", err)
	}
	if err := defaults.Validate(); err != nil {
		return fmt.Errorf("invalid pokemon-sync config: %w", err)
	}

	rawDir := filepath.Join(cfg.RawDir, "wiki52poke")
	return scheduler.Register(sched, scheduler.JobConfig[pokemonSyncJobParams]{
		Name:        m.Name(),
		Description: "Sync pokemon, pokemon_forms, stats, types, abilities, and images from 52Poké Wiki (manual/pipeline triggered by default)",
		Schedule:    schedCfg.Schedule,
		RunOnStart:  schedCfg.RunOnStart,
		Defaults:    func() pokemonSyncJobParams { return defaults },
		Validate:    pokemonSyncJobParams.Validate,
		Fn: func(ctx context.Context, p pokemonSyncJobParams) (any, error) {
			client := wiki52poke.NewClient(rawDir, p.RefreshRaw, time.Duration(p.Interval*float64(time.Second)))
			return datasync.NewPokemonSync(st, client).Sync(ctx, datasync.PokemonSyncRequest{
				Mode:       p.Mode,
				DexNumbers: p.DexNumbers,
				Names:      p.Names,
				StartDex:   p.StartDex,
				EndDex:     p.EndDex,
				Limit:      p.Limit,
				DryRun:     p.DryRun,
			})
		},
	})
}
