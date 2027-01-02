package worker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"

	"github.com/fakedplains/pokemon-localdex/internal/datasync"
	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
)

func TestDefaultConfigAndEnvPrecedence(t *testing.T) {
	t.Setenv("CRAWLER_SCHEDULE", "15 3 * * *")
	t.Setenv("USAGE_SYNC_SCHEDULE", "30 5 * * *")
	t.Setenv("CHAMPIONS_SEASON_SYNC_SCHEDULE", "15 3 * * *")
	t.Setenv("CHAMPIONS_SEASON_SYNC_LEAD_DAYS", "5")
	t.Setenv("CRAWLER_TZ", "UTC")
	t.Setenv("WORKER_TZ", "")
	t.Setenv("CRAWLER_TRIGGER_TOKEN", "legacy-tok")
	t.Setenv("WORKER_TRIGGER_TOKEN", "")

	cfg := DefaultConfig()
	if cfg.Timezone != "UTC" {
		t.Fatalf("expected CRAWLER_TZ fallback, got %q", cfg.Timezone)
	}
	if cfg.TriggerToken != "legacy-tok" {
		t.Fatalf("expected CRAWLER_TRIGGER_TOKEN fallback, got %q", cfg.TriggerToken)
	}

	w, err := New(nil, cfg, nil, nil)
	if err != nil {
		t.Fatalf("worker.New: %v", err)
	}
	byName := map[string]scheduler.JobStatus{}
	for _, st := range w.Statuses() {
		byName[st.Name] = st
	}
	if byName["usage-sync"].Schedule != "30 5 * * *" {
		t.Fatalf("expected USAGE_SYNC_SCHEDULE to take precedence over CRAWLER_SCHEDULE, got %q", byName["usage-sync"].Schedule)
	}
	if byName["champions-season-sync"].Schedule != "15 3 * * *" {
		t.Fatalf("expected CHAMPIONS_SEASON_SYNC_SCHEDULE=15 3 * * *, got %q", byName["champions-season-sync"].Schedule)
	}
	if _, ok := byName["champions-regulation-sync"]; ok {
		t.Fatal("expected champions-regulation-sync to stay disabled by default")
	}
}

func TestWorkerPluginRegistryAndValidation(t *testing.T) {
	w, err := New(nil, DefaultConfig(), nil, nil)
	if err != nil {
		t.Fatalf("worker.New: %v", err)
	}
	statuses := w.Statuses()
	byName := make(map[string]scheduler.JobStatus, len(statuses))
	for _, st := range statuses {
		byName[st.Name] = st
	}
	wantDefaultEnabled := []string{
		"ability-sync", "champions-season-sync", "dex-sync-pipeline", "evolution-sync",
		"field-effect-sync", "form-item-sync", "item-sync", "learnset-sync",
		"move-sync", "pokemon-sync", "usage-sync",
	}
	if len(statuses) != len(wantDefaultEnabled) {
		t.Fatalf("expected %d default enabled jobs, got %d: %+v", len(wantDefaultEnabled), len(statuses), statuses)
	}
	for _, name := range wantDefaultEnabled {
		if _, ok := byName[name]; !ok {
			t.Fatalf("expected default job %q registered", name)
		}
	}
	if _, ok := byName["champions-regulation-sync"]; ok {
		t.Fatal("expected champions-regulation-sync disabled by default")
	}

	t.Run("invalid usage formats", func(t *testing.T) {
		t.Setenv("USAGE_SYNC_FORMATS", "invalid")
		if _, err := New(nil, DefaultConfig(), nil, nil); err == nil {
			t.Fatal("expected error for invalid usage formats")
		}
	})

	t.Run("invalid champions season interval", func(t *testing.T) {
		t.Setenv("CHAMPIONS_SEASON_SYNC_INTERVAL", "0")
		if _, err := New(nil, DefaultConfig(), nil, nil); err == nil {
			t.Fatal("expected error for invalid champions season interval")
		}
	})

	t.Run("invalid champions season leadDays", func(t *testing.T) {
		t.Setenv("CHAMPIONS_SEASON_SYNC_LEAD_DAYS", "0")
		if _, err := New(nil, DefaultConfig(), nil, nil); err == nil {
			t.Fatal("expected error for invalid champions season leadDays")
		}
	})

	t.Run("disable all jobs via json", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.JobsConfigJSON = `{"jobs":{
			"ability-sync":{"enabled":false},"item-sync":{"enabled":false},"move-sync":{"enabled":false},
			"field-effect-sync":{"enabled":false},"pokemon-sync":{"enabled":false},"form-item-sync":{"enabled":false},
			"evolution-sync":{"enabled":false},"learnset-sync":{"enabled":false},"dex-sync-pipeline":{"enabled":false},
			"champions-season-sync":{"enabled":false},"usage-sync":{"enabled":false}
		}}`
		w, err := New(nil, cfg, nil, nil)
		if err != nil {
			t.Fatalf("worker.New with all jobs disabled: %v", err)
		}
		if len(w.Statuses()) != 0 {
			t.Fatalf("expected 0 jobs when all disabled, got %d", len(w.Statuses()))
		}
	})
}

func TestDeclarativeJobsConfigPrecedenceAndErrors(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "jobs.json")
	content := `{
		"jobs": {
			"champions-season-sync": {
				"enabled": true,
				"schedule": "10 2 * * *",
				"params": {
					"leadDays": 5,
					"interval": 2.5
				}
			},
			"champions-regulation-sync": {
				"enabled": false
			},
			"usage-sync": {
				"enabled": true,
				"schedule": "20 5 * * *",
				"params": {
					"season": "M-9",
					"formats": "double",
					"limit": 20
				}
			}
		}
	}`
	if err := os.WriteFile(cfgFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write jobs.json: %v", err)
	}

	t.Run("json overrides defaults", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.JobsConfigPath = cfgFile
		w, err := New(nil, cfg, nil, nil)
		if err != nil {
			t.Fatalf("worker.New: %v", err)
		}
		byName := map[string]scheduler.JobStatus{}
		for _, st := range w.Statuses() {
			byName[st.Name] = st
		}
		if byName["champions-season-sync"].Schedule != "10 2 * * *" {
			t.Fatalf("expected champions-season-sync schedule from jobs.json, got %q", byName["champions-season-sync"].Schedule)
		}
		if _, ok := byName["champions-regulation-sync"]; ok {
			t.Fatal("expected disabled champions-regulation-sync to stay unregistered")
		}
		if byName["usage-sync"].Schedule != "20 5 * * *" {
			t.Fatalf("expected usage-sync schedule from jobs.json, got %q", byName["usage-sync"].Schedule)
		}
	})

	t.Run("precedence default < file < inline < env < flag", func(t *testing.T) {
		t.Setenv("USAGE_SYNC_SCHEDULE", "45 6 * * *")

		mods := InstantiateModules()
		cmd := &cobra.Command{Use: "test-worker"}
		for _, m := range mods {
			m.BindFlags(cmd)
		}
		if err := cmd.Flags().Set("champions-season-schedule", "5 1 * * *"); err != nil {
			t.Fatalf("set champions-season-schedule flag: %v", err)
		}

		cfg := DefaultConfig()
		cfg.JobsConfigPath = cfgFile
		cfg.JobsConfigJSON = `{"jobs":{"champions-season-sync":{"schedule":"15 2 * * *"}}}`

		w, err := New(nil, cfg, mods, cmd)
		if err != nil {
			t.Fatalf("worker.New: %v", err)
		}
		byName := map[string]scheduler.JobStatus{}
		for _, st := range w.Statuses() {
			byName[st.Name] = st
		}
		if byName["champions-season-sync"].Schedule != "5 1 * * *" {
			t.Fatalf("expected CLI flag schedule 5 1 * * *, got %q", byName["champions-season-sync"].Schedule)
		}
		if byName["usage-sync"].Schedule != "45 6 * * *" {
			t.Fatalf("expected env schedule 45 6 * * *, got %q", byName["usage-sync"].Schedule)
		}
	})

	invalidConfigs := []string{
		`{"jobs":{"non-existent-job":{"enabled":true}}}`,
		`{"unknownRoot":123}`,
		`{"jobs":{"champions-season-sync":{"unknownJobField":true}}}`,
		`{"jobs":{"champions-season-sync":{"params":{"unknownParam":1}}}}`,
		`{"jobs":{"usage-sync":{"params":{"formats":"bogus"}}}}`,
	}
	for _, raw := range invalidConfigs {
		cfg := DefaultConfig()
		cfg.JobsConfigJSON = raw
		if _, err := New(nil, cfg, nil, nil); err == nil {
			t.Errorf("expected error for invalid jobs config %s, got nil", raw)
		}
	}

	t.Run("explicit empty schedule in json disables built-in cron", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.JobsConfigJSON = `{"jobs":{
			"champions-regulation-sync":{"enabled":true,"schedule":""},
			"usage-sync":{"schedule":""}
		}}`
		w, err := New(nil, cfg, nil, nil)
		if err != nil {
			t.Fatalf("worker.New with empty schedule override: %v", err)
		}
		byName := make(map[string]scheduler.JobStatus, len(w.Statuses()))
		for _, st := range w.Statuses() {
			byName[st.Name] = st
		}
		if st, ok := byName["champions-regulation-sync"]; !ok || st.Schedule != "" {
			t.Fatalf("expected champions-regulation-sync registered with empty schedule, got ok=%v st=%+v", ok, st)
		}
		if st, ok := byName["usage-sync"]; !ok || st.Schedule != "" {
			t.Fatalf("expected usage-sync built-in cron cleared by empty json schedule, got ok=%v st=%+v", ok, st)
		}
	})

	t.Run("deploy jobs.json is valid", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.JobsConfigPath = filepath.Join("..", "..", "..", "deploy", "worker", "jobs.json")
		w, err := New(nil, cfg, nil, nil)
		if err != nil {
			t.Fatalf("deploy/worker/jobs.json failed validation: %v", err)
		}
		byName := make(map[string]scheduler.JobStatus, len(w.Statuses()))
		for _, st := range w.Statuses() {
			byName[st.Name] = st
		}
		if len(byName) != 11 {
			t.Fatalf("expected 11 enabled jobs in deploy/worker/jobs.json, got %d: %+v", len(byName), w.Statuses())
		}
		if _, ok := byName["champions-regulation-sync"]; ok {
			t.Fatal("expected champions-regulation-sync disabled in deploy/worker/jobs.json")
		}
		if byName["ability-sync"].Schedule != "" || byName["dex-sync-pipeline"].Schedule != "" {
			t.Fatalf("expected manual-only schedule=\"\" for atomic & pipeline jobs, got ability=%q pipeline=%q",
				byName["ability-sync"].Schedule, byName["dex-sync-pipeline"].Schedule)
		}
	})
}

func TestResolveJobParamsPrecedence(t *testing.T) {
	t.Setenv("CHAMPIONS_SEASON_SYNC_LEAD_DAYS", "7")

	mod := newChampionsSeasonSyncModule().(*championsSeasonSyncModule)
	cmd := &cobra.Command{Use: "test-worker"}
	mod.BindFlags(cmd)
	if err := cmd.Flags().Set("champions-season-lead-days", "9"); err != nil {
		t.Fatalf("set flag: %v", err)
	}

	cfgFile := filepath.Join(t.TempDir(), "jobs.json")
	if err := os.WriteFile(cfgFile, []byte(`{"jobs":{"champions-season-sync":{"params":{"leadDays":5,"interval":2.5}}}}`), 0o644); err != nil {
		t.Fatalf("write jobs.json: %v", err)
	}
	cfg, err := LoadJobsConfig(cfgFile, `{"jobs":{"champions-season-sync":{"params":{"refreshRaw":false}}}}`)
	if err != nil {
		t.Fatalf("LoadJobsConfig: %v", err)
	}
	override := cfg.Jobs["champions-season-sync"]

	resolved, err := ResolveJobParams(
		defaultChampionsSeasonSyncParams(),
		&override,
		func(p *championsSeasonSyncParams) {
			if v, ok := lookupEnvIntFirst("CHAMPIONS_SEASON_SYNC_LEAD_DAYS"); ok {
				p.LeadDays = v
			}
		},
		func(p *championsSeasonSyncParams) {
			if flagChanged(cmd, "champions-season-lead-days") {
				p.LeadDays = mod.flags.LeadDays
			}
		},
	)
	if err != nil {
		t.Fatalf("ResolveJobParams: %v", err)
	}
	if resolved.LeadDays != 9 {
		t.Fatalf("expected leadDays=9 from flag, got %d", resolved.LeadDays)
	}
	if resolved.Interval != 2.5 {
		t.Fatalf("expected interval=2.5 preserved from file json, got %v", resolved.Interval)
	}
	if resolved.RefreshRaw {
		t.Fatalf("expected refreshRaw=false from inline json, got true")
	}
}

func TestChampionsSyncParamsDecodeAndValidate(t *testing.T) {
	p := defaultChampionsSeasonSyncParams()
	if err := scheduler.DecodeParams("", &p); err != nil {
		t.Fatalf("DecodeParams empty: %v", err)
	}
	if p.LeadDays != 3 || p.IgnoreWindow != nil || !p.RefreshRaw || p.Interval != 1.5 {
		t.Fatalf("unexpected season defaults: %+v", p)
	}

	p = defaultChampionsSeasonSyncParams()
	if err := scheduler.DecodeParams(`{"leadDays":5,"ignoreWindow":false,"force":true,"dryRun":true,"refreshRaw":false,"interval":2.0}`, &p); err != nil {
		t.Fatalf("DecodeParams season override: %v", err)
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("Validate season params: %v", err)
	}
	if p.LeadDays != 5 || p.IgnoreWindow == nil || *p.IgnoreWindow || !p.Force || !p.DryRun || p.RefreshRaw || p.Interval != 2.0 {
		t.Fatalf("unexpected season params: %+v", p)
	}

	for _, raw := range []string{
		`{"unknownField":1}`,
		`{"scopes":"seasons"}`,
		`{"allowShrink":true}`,
		`{"leadDays":0}`,
		`{"leadDays":61}`,
		`{"interval":0}`,
	} {
		p = defaultChampionsSeasonSyncParams()
		err := scheduler.DecodeParams(raw, &p)
		if err == nil {
			err = p.Validate()
		}
		if err == nil {
			t.Errorf("season payload %s: expected error, got nil", raw)
		}
	}

	reg := defaultChampionsRegulationSyncParams()
	if err := scheduler.DecodeParams(`{"leadDays":4,"allowShrink":true,"interval":2}`, &reg); err != nil {
		t.Fatalf("DecodeParams regulation override: %v", err)
	}
	if err := reg.Validate(); err != nil || !reg.AllowShrink || reg.LeadDays != 4 {
		t.Fatalf("unexpected regulation params: %+v err=%v", reg, err)
	}
}

func TestResolveIgnoreWindowByTrigger(t *testing.T) {
	s, err := scheduler.New(scheduler.Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("scheduler.New: %v", err)
	}
	var gotCron, gotManual bool
	if err := scheduler.Register(s, scheduler.JobConfig[championsSeasonSyncParams]{
		Name:     "probe",
		Schedule: "30 3 * * *",
		Defaults: defaultChampionsSeasonSyncParams,
		Validate: championsSeasonSyncParams.Validate,
		Fn: func(ctx context.Context, p championsSeasonSyncParams) (any, error) {
			switch scheduler.TriggerFromContext(ctx) {
			case "cron":
				gotCron = resolveIgnoreWindow(ctx, p.IgnoreWindow)
			case "manual":
				gotManual = resolveIgnoreWindow(ctx, p.IgnoreWindow)
			}
			return nil, nil
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if _, err := s.RunJob("probe", "cron"); err != nil {
		t.Fatalf("RunJob cron: %v", err)
	}
	if _, err := s.RunJob("probe", "manual"); err != nil {
		t.Fatalf("RunJob manual: %v", err)
	}
	if gotCron {
		t.Fatal("expected cron trigger to respect window (ignoreWindow=false)")
	}
	if !gotManual {
		t.Fatal("expected manual trigger to bypass window by default (ignoreWindow=true)")
	}
}

func TestUsageSyncParamsDecodeAndValidate(t *testing.T) {
	p := defaultUsageSyncParams()
	if err := scheduler.DecodeParams("", &p); err != nil {
		t.Fatalf("DecodeParams empty: %v", err)
	}
	if p.Season != "latest" || p.Formats != "single,double" || !p.RefreshRaw || p.Interval != 4.0 {
		t.Fatalf("unexpected defaults: %+v", p)
	}

	p = defaultUsageSyncParams()
	if err := scheduler.DecodeParams(`{"season":"M-8,M-9","formats":"double","limit":10,"pokemon":["pikachu","incineroar"],"dryRun":true,"refreshRaw":false,"interval":1.5}`, &p); err != nil {
		t.Fatalf("DecodeParams override: %v", err)
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("Validate overridden params: %v", err)
	}
	if p.Season != "M-8,M-9" || p.Formats != "double" || p.Limit != 10 || len(p.Pokemon) != 2 || !p.DryRun || p.RefreshRaw || p.Interval != 1.5 {
		t.Fatalf("unexpected overridden params: %+v", p)
	}

	for _, raw := range []string{
		`{"unknownField":"x"}`,
		`{"formats":"single,bogus"}`,
		`{"limit":-1}`,
		`{"interval":0}`,
		`{"snapshotDate":"2026-12-14"}`,
	} {
		p = defaultUsageSyncParams()
		err := scheduler.DecodeParams(raw, &p)
		if err == nil {
			err = p.Validate()
		}
		if err == nil {
			t.Errorf("payload %s: expected error, got nil", raw)
		}
	}
}

func TestTriggerHTTPRejectsInvalidParams(t *testing.T) {
	w, err := New(nil, DefaultConfig(), nil, nil)
	if err != nil {
		t.Fatalf("worker.New: %v", err)
	}

	for _, payload := range []string{`{"unknownKey":123}`, `{"snapshotDate":"2026-12-14"}`, `{broken`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/trigger/usage-sync", strings.NewReader(payload))
		w.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /trigger/usage-sync payload=%s -> HTTP %d, want 400 (body=%s)", payload, rec.Code, rec.Body.String())
		}
	}

	for _, payload := range []string{`{"unknownKey":123}`, `{"scopes":"seasons"}`, `{"leadDays":0}`, `{broken`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/trigger/champions-season-sync", strings.NewReader(payload))
		w.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /trigger/champions-season-sync payload=%s -> HTTP %d, want 400 (body=%s)", payload, rec.Code, rec.Body.String())
		}
	}

	for _, payload := range []string{`{"mode":"bogus"}`, `{"steps":["non-existent"]}`, `{"generations":[0]}`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/trigger/dex-sync-pipeline", strings.NewReader(payload))
		w.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /trigger/dex-sync-pipeline payload=%s -> HTTP %d, want 400 (body=%s)", payload, rec.Code, rec.Body.String())
		}
	}
}

func TestDexSyncPipelineOrderedExecutionAndUnknownAbilityLoop(t *testing.T) {
	sched, err := scheduler.New(scheduler.Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("scheduler.New: %v", err)
	}

	var calls []string
	var pokeRun int
	if err := scheduler.Register(sched, scheduler.JobConfig[baseEntityJobParams]{
		Name:     "ability-sync",
		Defaults: defaultBaseEntityJobParams,
		Validate: baseEntityJobParams.Validate,
		Fn: func(_ context.Context, p baseEntityJobParams) (any, error) {
			calls = append(calls, "ability-sync:"+p.Mode+":"+strings.Join(p.Names, ","))
			return &datasync.EntitySyncSummary{Mode: p.Mode, Upserted: 1}, nil
		},
	}); err != nil {
		t.Fatalf("register ability-sync: %v", err)
	}
	if err := scheduler.Register(sched, scheduler.JobConfig[pokemonSyncJobParams]{
		Name:     "pokemon-sync",
		Defaults: defaultPokemonSyncJobParams,
		Validate: pokemonSyncJobParams.Validate,
		Fn: func(_ context.Context, p pokemonSyncJobParams) (any, error) {
			pokeRun++
			calls = append(calls, "pokemon-sync:"+p.Mode)
			if pokeRun == 1 {
				return &datasync.PokemonSyncSummary{Mode: p.Mode, Upserted: 1, UnknownAbilities: []string{"雷霆跃迁"}}, nil
			}
			return &datasync.PokemonSyncSummary{Mode: p.Mode, Upserted: 1}, nil
		},
	}); err != nil {
		t.Fatalf("register pokemon-sync: %v", err)
	}

	// Pass steps in reverse dependency order — pipeline must still enforce ability-sync -> pokemon-sync,
	// then close the unknownAbilities loop with targeted ability-sync -> second pokemon-sync.
	p := defaultDexSyncPipelineParams()
	p.Mode = "targeted"
	p.DexNumbers = []int{26}
	p.AbilityNames = []string{"静电"}
	p.Steps = []string{"pokemon-sync", "ability-sync"}

	sum, err := executeDexSyncPipeline(context.Background(), sched, p)
	if err != nil {
		t.Fatalf("executeDexSyncPipeline: %v", err)
	}
	wantCalls := []string{
		"ability-sync:targeted:静电",
		"pokemon-sync:targeted",
		"ability-sync:targeted:雷霆跃迁",
		"pokemon-sync:targeted",
	}
	if strings.Join(calls, " -> ") != strings.Join(wantCalls, " -> ") {
		t.Fatalf("unexpected pipeline call order:\n got: %v\nwant: %v", calls, wantCalls)
	}
	if len(sum.Steps) != 4 {
		t.Fatalf("expected 4 recorded pipeline steps, got %d: %+v", len(sum.Steps), sum.Steps)
	}
}

func TestOrchestrateChampionsBackfillOrder(t *testing.T) {
	sched, err := scheduler.New(scheduler.Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("scheduler.New: %v", err)
	}
	var order []string
	registerStub := func(name string, fn func(context.Context, map[string]any) (any, error)) {
		if err := scheduler.Register(sched, scheduler.JobConfig[map[string]any]{
			Name:     name,
			Defaults: func() map[string]any { return map[string]any{} },
			Fn:       fn,
		}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}
	registerStub("ability-sync", func(_ context.Context, p map[string]any) (any, error) {
		order = append(order, "ability-sync")
		return map[string]any{"ok": true}, nil
	})
	registerStub("item-sync", func(_ context.Context, p map[string]any) (any, error) {
		order = append(order, "item-sync")
		return map[string]any{"ok": true}, nil
	})
	registerStub("pokemon-sync", func(_ context.Context, p map[string]any) (any, error) {
		order = append(order, "pokemon-sync")
		return &datasync.PokemonSyncSummary{Upserted: 2}, nil
	})
	registerStub("form-item-sync", func(_ context.Context, p map[string]any) (any, error) {
		order = append(order, "form-item-sync")
		return map[string]any{"ok": true}, nil
	})
	registerStub("learnset-sync", func(_ context.Context, p map[string]any) (any, error) {
		order = append(order, "learnset-sync")
		return map[string]any{"ok": true}, nil
	})
	registerStub("move-sync", func(_ context.Context, p map[string]any) (any, error) {
		order = append(order, "move-sync")
		return map[string]any{"ok": true}, nil
	})

	plan := &datasync.ChampionsBackfillPlan{
		MissingItems:      []string{"雷丘进化石Ｘ"},
		RefreshPokemonDex: []int{6, 26},
		LearnsetDex:       []int{6, 26},
	}
	p := defaultChampionsRegulationSyncParams()
	p.RefreshChanges = true
	steps, err := orchestrateChampionsBackfill(context.Background(), sched, plan, p, true)
	if err != nil {
		t.Fatalf("orchestrateChampionsBackfill: %v", err)
	}
	want := "ability-sync -> item-sync -> pokemon-sync -> form-item-sync -> learnset-sync -> ability-sync -> move-sync"
	if got := strings.Join(order, " -> "); got != want {
		t.Fatalf("unexpected backfill order:\n got: %s\nwant: %s", got, want)
	}
	if len(steps) != 7 {
		t.Fatalf("expected 7 backfill steps, got %d", len(steps))
	}
}

func TestBinaryDependencyBoundaries(t *testing.T) {
	// Architectural boundary guard: verify physical transitive isolation between
	// cmd/worker (1C1G budget, zero battle/Goja/API/service) and cmd/api (zero datasync/source/scheduler).
	backendRoot := filepath.Join("..", "..")
	listDeps := func(pkg string) []string {
		cmd := exec.Command("go", "list", "-deps", pkg)
		cmd.Dir = backendRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go list -deps %s failed: %v\n%s", pkg, err, string(out))
		}
		return strings.Fields(string(out))
	}

	assertNoForbidden := func(pkg string, forbidden []string) {
		deps := listDeps(pkg)
		for _, dep := range deps {
			for _, bad := range forbidden {
				if dep == bad || strings.HasPrefix(dep, bad+"/") {
					t.Errorf("%s violates dependency boundary: transitively imports %s", pkg, dep)
				}
			}
		}
	}

	assertNoForbidden("./cmd/worker", []string{
		"github.com/fakedplains/pokemon-localdex/internal/battle",
		"github.com/fakedplains/pokemon-localdex/internal/api",
		"github.com/fakedplains/pokemon-localdex/internal/service",
		"github.com/dop251/goja",
		"github.com/gin-gonic/gin",
	})
	assertNoForbidden("./cmd/api", []string{
		"github.com/fakedplains/pokemon-localdex/internal/datasync",
		"github.com/fakedplains/pokemon-localdex/internal/source",
		"github.com/fakedplains/pokemon-localdex/internal/scheduler",
		"github.com/fakedplains/pokemon-localdex/internal/worker",
	})
	assertNoForbidden("./internal/source/...", []string{
		"database/sql",
		"gorm.io/gorm",
		"github.com/fakedplains/pokemon-localdex/internal/store",
		"github.com/fakedplains/pokemon-localdex/internal/service",
		"github.com/fakedplains/pokemon-localdex/internal/datasync",
		"github.com/fakedplains/pokemon-localdex/internal/battle",
		"github.com/dop251/goja",
	})
}

func TestWorkerDefaultsNotPollutedByInvalidTriggers(t *testing.T) {
	// Enable champions-regulation-sync with explicit *bool params mirroring deploy/worker/jobs.json.
	cfg := Config{
		Timezone: "Asia/Shanghai",
		JobsConfigJSON: `{
			"jobs": {
				"champions-regulation-sync": {
					"enabled": true,
					"params": {
						"leadDays": 3,
						"autoBackfill": true,
						"syncLearnsets": true,
						"interval": 1.5,
						"refreshRaw": true
					}
				}
			}
		}`,
	}
	w, err := New(nil, cfg, nil, nil)
	if err != nil {
		t.Fatalf("worker.New: %v", err)
	}
	h := w.Handler()

	// Scenario 1: invalid {"generations":[0]} on learnset-sync and dex-sync-pipeline must not
	// overwrite defaults.Generations[0]=99 in-place. Because Validate() checks Generations before
	// Interval, a subsequent {"interval":0} must report the interval error rather than generations(0).
	for _, jobName := range []string{"learnset-sync", "dex-sync-pipeline"} {
		reqBadGen := httptest.NewRequest(http.MethodPost, "/trigger/"+jobName, strings.NewReader(`{"generations":[0]}`))
		recBadGen := httptest.NewRecorder()
		h.ServeHTTP(recBadGen, reqBadGen)
		if recBadGen.Code != http.StatusBadRequest || !strings.Contains(recBadGen.Body.String(), "generations must contain positive integers") {
			t.Fatalf("%s invalid generations response: status=%d body=%s", jobName, recBadGen.Code, recBadGen.Body.String())
		}

		reqBadInterval := httptest.NewRequest(http.MethodPost, "/trigger/"+jobName, strings.NewReader(`{"interval":0}`))
		recBadInterval := httptest.NewRecorder()
		h.ServeHTTP(recBadInterval, reqBadInterval)
		var errBody struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(recBadInterval.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("%s decode error body: %v (%s)", jobName, err, recBadInterval.Body.String())
		}
		if recBadInterval.Code != http.StatusBadRequest || !strings.Contains(errBody.Error, "interval must be > 0") {
			t.Fatalf("%s defaults polluted after invalid generations trigger: status=%d error=%q", jobName, recBadInterval.Code, errBody.Error)
		}
	}

	// Scenario 2: concurrent invalid triggers flipping *bool fields on champions-regulation-sync
	// must be race-free and leave resolved defaults untouched.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				req := httptest.NewRequest(http.MethodPost, "/trigger/champions-regulation-sync", strings.NewReader(`{"autoBackfill":false,"syncLearnsets":false,"leadDays":999}`))
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Errorf("expected 400 for invalid leadDays, got %d (%s)", rec.Code, rec.Body.String())
					return
				}
			}
		}()
	}
	wg.Wait()

	// Verify championsRegulationSyncParams registered via ResolveJobParams preserves *bool defaults
	// after flipping overrides.
	sched, err := scheduler.New(scheduler.Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("scheduler.New: %v", err)
	}
	ov := &JobOverride{Params: json.RawMessage(`{"autoBackfill":true,"syncLearnsets":true}`)}
	resolvedDefaults, err := ResolveJobParams(defaultChampionsRegulationSyncParams(), ov, nil, nil)
	if err != nil {
		t.Fatalf("ResolveJobParams: %v", err)
	}
	var observed championsRegulationSyncParams
	if err := scheduler.Register(sched, scheduler.JobConfig[championsRegulationSyncParams]{
		Name:     "champions-regulation-sync",
		Defaults: func() championsRegulationSyncParams { return resolvedDefaults },
		Validate: championsRegulationSyncParams.Validate,
		Fn: func(_ context.Context, p championsRegulationSyncParams) (any, error) {
			observed = p
			return nil, nil
		},
	}); err != nil {
		t.Fatalf("scheduler.Register: %v", err)
	}

	if _, err := sched.RunJobWithParams("champions-regulation-sync", "manual", `{"autoBackfill":false,"syncLearnsets":false,"leadDays":999}`); err == nil {
		t.Fatal("expected validation error for leadDays=999")
	}
	if _, err := sched.RunJobWithParams("champions-regulation-sync", "manual", `{"autoBackfill":false,"syncLearnsets":false}`); err != nil {
		t.Fatalf("valid override failed: %v", err)
	}
	if observed.AutoBackfill == nil || *observed.AutoBackfill || observed.SyncLearnsets == nil || *observed.SyncLearnsets {
		t.Fatalf("expected override false/false, got autoBackfill=%v syncLearnsets=%v", observed.AutoBackfill, observed.SyncLearnsets)
	}
	if _, err := sched.RunJobWithParams("champions-regulation-sync", "manual", `{}`); err != nil {
		t.Fatalf("default run failed: %v", err)
	}
	if observed.AutoBackfill == nil || !*observed.AutoBackfill || observed.SyncLearnsets == nil || !*observed.SyncLearnsets {
		t.Fatalf("default *bool fields were flipped: autoBackfill=%v syncLearnsets=%v", observed.AutoBackfill, observed.SyncLearnsets)
	}
}

func TestDexSyncPipelineMissingAndAllModeSafety(t *testing.T) {
	registerPipelineStubs := func(
		t *testing.T,
		pokeFn func(context.Context, pokemonSyncJobParams) (any, error),
		evoCalls *[]evolutionSyncJobParams,
		lsCalls *[]learnsetSyncJobParams,
		abCalls *[]baseEntityJobParams,
	) *scheduler.Scheduler {
		t.Helper()
		sched, err := scheduler.New(scheduler.Config{Timezone: "Asia/Shanghai"}, nil)
		if err != nil {
			t.Fatalf("scheduler.New: %v", err)
		}
		for _, name := range []string{"ability-sync", "item-sync", "move-sync", "field-effect-sync"} {
			jobName := name
			if err := scheduler.Register(sched, scheduler.JobConfig[baseEntityJobParams]{
				Name:     jobName,
				Defaults: defaultBaseEntityJobParams,
				Validate: baseEntityJobParams.Validate,
				Fn: func(_ context.Context, p baseEntityJobParams) (any, error) {
					if jobName == "ability-sync" && abCalls != nil {
						*abCalls = append(*abCalls, p)
					}
					return &datasync.EntitySyncSummary{Mode: p.Mode}, nil
				},
			}); err != nil {
				t.Fatalf("register %s: %v", jobName, err)
			}
		}
		if err := scheduler.Register(sched, scheduler.JobConfig[pokemonSyncJobParams]{
			Name:     "pokemon-sync",
			Defaults: defaultPokemonSyncJobParams,
			Validate: pokemonSyncJobParams.Validate,
			Fn:       pokeFn,
		}); err != nil {
			t.Fatalf("register pokemon-sync: %v", err)
		}
		if err := scheduler.Register(sched, scheduler.JobConfig[formItemSyncJobParams]{
			Name:     "form-item-sync",
			Defaults: defaultFormItemSyncJobParams,
			Validate: formItemSyncJobParams.Validate,
			Fn: func(_ context.Context, _ formItemSyncJobParams) (any, error) {
				return &datasync.FormItemSyncSummary{}, nil
			},
		}); err != nil {
			t.Fatalf("register form-item-sync: %v", err)
		}
		if err := scheduler.Register(sched, scheduler.JobConfig[evolutionSyncJobParams]{
			Name:     "evolution-sync",
			Defaults: defaultEvolutionSyncJobParams,
			Validate: evolutionSyncJobParams.Validate,
			Fn: func(_ context.Context, p evolutionSyncJobParams) (any, error) {
				if evoCalls != nil {
					*evoCalls = append(*evoCalls, p)
				}
				return &datasync.EvolutionSyncSummary{}, nil
			},
		}); err != nil {
			t.Fatalf("register evolution-sync: %v", err)
		}
		if err := scheduler.Register(sched, scheduler.JobConfig[learnsetSyncJobParams]{
			Name:     "learnset-sync",
			Defaults: defaultLearnsetSyncJobParams,
			Validate: learnsetSyncJobParams.Validate,
			Fn: func(_ context.Context, p learnsetSyncJobParams) (any, error) {
				if lsCalls != nil {
					*lsCalls = append(*lsCalls, p)
				}
				return &datasync.LearnsetSyncSummary{}, nil
			},
		}); err != nil {
			t.Fatalf("register learnset-sync: %v", err)
		}
		return sched
	}

	t.Run("default missing mode with 0 new pokemon skips evolution-sync and learnset-sync", func(t *testing.T) {
		var evoCalls []evolutionSyncJobParams
		var lsCalls []learnsetSyncJobParams
		sched := registerPipelineStubs(t, func(_ context.Context, p pokemonSyncJobParams) (any, error) {
			return &datasync.PokemonSyncSummary{Mode: p.Mode, Matched: 0, Upserted: 0}, nil
		}, &evoCalls, &lsCalls, nil)

		p := defaultDexSyncPipelineParams()
		if err := p.Validate(); err != nil {
			t.Fatalf("default params Validate: %v", err)
		}
		sum, err := executeDexSyncPipeline(context.Background(), sched, p)
		if err != nil {
			t.Fatalf("executeDexSyncPipeline: %v", err)
		}
		if len(evoCalls) != 0 || len(lsCalls) != 0 {
			t.Fatalf("expected 0 Layer 2 calls when 0 new pokemon synced, got evo=%+v ls=%+v", evoCalls, lsCalls)
		}
		skippedJobs := map[string]bool{}
		for _, step := range sum.Steps {
			if m, ok := step.Result.(map[string]any); ok && m["skipped"] == true {
				skippedJobs[step.Job] = true
			}
		}
		if !skippedJobs["evolution-sync"] || !skippedJobs["learnset-sync"] {
			t.Fatalf("expected evolution-sync and learnset-sync recorded as skipped, steps=%+v", sum.Steps)
		}
	})

	t.Run("missing mode with new pokemon and unknownAbilities backfills targeted without refreshRaw and scopes Layer 2", func(t *testing.T) {
		var pokeCalls []pokemonSyncJobParams
		var evoCalls []evolutionSyncJobParams
		var lsCalls []learnsetSyncJobParams
		var abCalls []baseEntityJobParams

		sched := registerPipelineStubs(t, func(_ context.Context, p pokemonSyncJobParams) (any, error) {
			pokeCalls = append(pokeCalls, p)
			if len(pokeCalls) == 1 {
				return &datasync.PokemonSyncSummary{
					Mode:                     p.Mode,
					Upserted:                 2,
					SyncedDexNumbers:         []int{1026, 1027},
					UnknownAbilities:         []string{"雷霆跃迁"},
					UnknownAbilityDexNumbers: []int{1027},
				}, nil
			}
			return &datasync.PokemonSyncSummary{
				Mode:             p.Mode,
				Upserted:         1,
				SyncedDexNumbers: p.DexNumbers,
			}, nil
		}, &evoCalls, &lsCalls, &abCalls)

		p := defaultDexSyncPipelineParams()
		if _, err := executeDexSyncPipeline(context.Background(), sched, p); err != nil {
			t.Fatalf("executeDexSyncPipeline: %v", err)
		}
		if len(pokeCalls) != 2 {
			t.Fatalf("expected 2 pokemon-sync calls, got %d: %+v", len(pokeCalls), pokeCalls)
		}
		reRun := pokeCalls[1]
		if reRun.Mode != "targeted" || len(reRun.DexNumbers) != 1 || reRun.DexNumbers[0] != 1027 || reRun.RefreshRaw {
			t.Fatalf("expected targeted backfill for [1027] with refreshRaw=false, got %+v", reRun)
		}
		if len(evoCalls) != 1 || len(evoCalls[0].DexNumbers) != 2 || evoCalls[0].DexNumbers[0] != 1026 || evoCalls[0].DexNumbers[1] != 1027 {
			t.Fatalf("expected evolution-sync scoped to [1026 1027], got %+v", evoCalls)
		}
		if len(lsCalls) != 1 || len(lsCalls[0].DexNumbers) != 2 || lsCalls[0].DexNumbers[0] != 1026 || lsCalls[0].DexNumbers[1] != 1027 {
			t.Fatalf("expected learnset-sync scoped to [1026 1027], got %+v", lsCalls)
		}
	})

	t.Run("all mode unknownAbilities backfill runs targeted for affected species only", func(t *testing.T) {
		var pokeCalls []pokemonSyncJobParams
		sched := registerPipelineStubs(t, func(_ context.Context, p pokemonSyncJobParams) (any, error) {
			pokeCalls = append(pokeCalls, p)
			if len(pokeCalls) == 1 {
				return &datasync.PokemonSyncSummary{
					Mode:                     p.Mode,
					Upserted:                 1025,
					SyncedDexNumbers:         []int{1, 26},
					UnknownAbilities:         []string{"雷霆跃迁"},
					UnknownAbilityDexNumbers: []int{26},
				}, nil
			}
			return &datasync.PokemonSyncSummary{Mode: p.Mode, Upserted: 1, SyncedDexNumbers: p.DexNumbers}, nil
		}, nil, nil, nil)

		p := defaultDexSyncPipelineParams()
		p.Mode = "all"
		p.Steps = []string{"pokemon-sync"}
		if _, err := executeDexSyncPipeline(context.Background(), sched, p); err != nil {
			t.Fatalf("executeDexSyncPipeline: %v", err)
		}
		if len(pokeCalls) != 2 {
			t.Fatalf("expected 2 pokemon-sync calls, got %d", len(pokeCalls))
		}
		if pokeCalls[1].Mode != "targeted" || len(pokeCalls[1].DexNumbers) != 1 || pokeCalls[1].DexNumbers[0] != 26 || pokeCalls[1].RefreshRaw {
			t.Fatalf("all-mode backfill must target [26] with refreshRaw=false (never re-scrape all), got %+v", pokeCalls[1])
		}
	})

	t.Run("missing mode skipping pokemon-sync without filter is rejected by Validate", func(t *testing.T) {
		p := defaultDexSyncPipelineParams()
		p.Steps = []string{"evolution-sync", "learnset-sync"}
		if err := p.Validate(); err == nil {
			t.Fatal("expected Validate error when missing mode runs Layer 2 without pokemon-sync or explicit filter")
		}
		p.StartDex = 1026
		if err := p.Validate(); err != nil {
			t.Fatalf("expected Validate to pass with explicit startDex, got %v", err)
		}
	})

	t.Run("targeted mode without filter skips Layer 2 instead of full scrape", func(t *testing.T) {
		var evoCalls []evolutionSyncJobParams
		var lsCalls []learnsetSyncJobParams
		sched := registerPipelineStubs(t, func(_ context.Context, p pokemonSyncJobParams) (any, error) {
			return &datasync.PokemonSyncSummary{Mode: p.Mode}, nil
		}, &evoCalls, &lsCalls, nil)

		p := defaultDexSyncPipelineParams()
		p.Mode = "targeted"
		p.Steps = []string{"evolution-sync", "learnset-sync"}
		if _, err := executeDexSyncPipeline(context.Background(), sched, p); err != nil {
			t.Fatalf("executeDexSyncPipeline: %v", err)
		}
		if len(evoCalls) != 0 || len(lsCalls) != 0 {
			t.Fatalf("targeted mode without filter must skip Layer 2, got evo=%+v ls=%+v", evoCalls, lsCalls)
		}
	})

	t.Run("targeted mode rejects ambiguous names across entity kinds and scopes pokemonNames cleanly", func(t *testing.T) {
		ambiguous := defaultDexSyncPipelineParams()
		ambiguous.Mode = "targeted"
		ambiguous.Names = []string{"皮卡丘"}
		if err := ambiguous.Validate(); err == nil {
			t.Fatal("expected Validate error when ambiguous names spans multiple entity steps")
		}

		// Single-entity steps still accept shorthand `names`.
		singleStep := defaultDexSyncPipelineParams()
		singleStep.Mode = "targeted"
		singleStep.Steps = []string{"ability-sync"}
		singleStep.Names = []string{"冠军之力"}
		if err := singleStep.Validate(); err != nil {
			t.Fatalf("single-entity shorthand names should validate, got %v", err)
		}

		// Entity-scoped `pokemonNames` runs pokemon/evolution/learnset and skips unrelated dictionary steps.
		var pokeCalls []pokemonSyncJobParams
		var evoCalls []evolutionSyncJobParams
		var lsCalls []learnsetSyncJobParams
		var abCalls []baseEntityJobParams
		sched := registerPipelineStubs(t, func(_ context.Context, p pokemonSyncJobParams) (any, error) {
			pokeCalls = append(pokeCalls, p)
			return &datasync.PokemonSyncSummary{Mode: p.Mode, Upserted: 1, SyncedDexNumbers: []int{25}}, nil
		}, &evoCalls, &lsCalls, &abCalls)

		scoped := defaultDexSyncPipelineParams()
		scoped.Mode = "targeted"
		scoped.PokemonNames = []string{"皮卡丘"}
		if err := scoped.Validate(); err != nil {
			t.Fatalf("scoped pokemonNames Validate: %v", err)
		}
		if _, err := executeDexSyncPipeline(context.Background(), sched, scoped); err != nil {
			t.Fatalf("executeDexSyncPipeline(scoped): %v", err)
		}
		if len(abCalls) != 0 {
			t.Fatalf("ability-sync must be skipped when only pokemonNames is set, got %+v", abCalls)
		}
		if len(pokeCalls) != 1 || len(pokeCalls[0].Names) != 1 || pokeCalls[0].Names[0] != "皮卡丘" {
			t.Fatalf("pokemon-sync must receive pokemonNames=[皮卡丘], got %+v", pokeCalls)
		}
		if len(evoCalls) != 1 || len(lsCalls) != 1 {
			t.Fatalf("evolution-sync and learnset-sync must run for pokemonNames, got evo=%d ls=%d", len(evoCalls), len(lsCalls))
		}
	})

	t.Run("targeted refreshGen skips item-sync cleanly and forwards refreshGen to supported entities", func(t *testing.T) {
		var abCalls []baseEntityJobParams
		sched := registerPipelineStubs(t, func(_ context.Context, p pokemonSyncJobParams) (any, error) {
			return &datasync.PokemonSyncSummary{Mode: p.Mode}, nil
		}, nil, nil, &abCalls)

		p := defaultDexSyncPipelineParams()
		p.Mode = "targeted"
		p.Steps = []string{"ability-sync", "item-sync"}
		p.RefreshGen = 10
		if err := p.Validate(); err != nil {
			t.Fatalf("Validate: %v", err)
		}
		summary, err := executeDexSyncPipeline(context.Background(), sched, p)
		if err != nil {
			t.Fatalf("executeDexSyncPipeline(refreshGen): %v", err)
		}
		if len(abCalls) != 1 || abCalls[0].RefreshGen != 10 {
			t.Fatalf("ability-sync must receive refreshGen=10, got %+v", abCalls)
		}
		var itemSkipped bool
		for _, step := range summary.Steps {
			if step.Job == "item-sync" {
				if m, ok := step.Result.(map[string]any); ok && m["skipped"] == true {
					itemSkipped = true
				}
			}
		}
		if !itemSkipped {
			t.Fatalf("expected item-sync to be skipped in targeted refreshGen-only pipeline, got steps=%+v", summary.Steps)
		}
	})
}

func TestItemSyncRejectsRefreshGenAtTriggerValidation(t *testing.T) {
	sched, err := scheduler.New(scheduler.Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("scheduler.New: %v", err)
	}
	mod := newBaseEntityJobModule(itemSyncJobSpec)
	if err := mod.Register(sched, Config{RawDir: t.TempDir()}, nil, nil, nil); err != nil {
		t.Fatalf("Register item-sync: %v", err)
	}
	if _, err := sched.RunJobWithParams("item-sync", "manual", `{"refreshGen":99}`); !errors.Is(err, scheduler.ErrInvalidParams) {
		t.Fatalf("expected ErrInvalidParams for item-sync refreshGen=99, got %v", err)
	}
}

func TestDexSyncFilterValidationRejectsInvalidDexNumbersAndBlankNames(t *testing.T) {
	t.Run("dexNumbers <= 0 rejected across pipeline and species jobs", func(t *testing.T) {
		for _, bad := range [][]int{{0}, {-1}, {25, 0}} {
			pp := defaultDexSyncPipelineParams()
			pp.Mode = "missing"
			pp.Steps = []string{"evolution-sync"}
			pp.DexNumbers = bad
			if err := pp.Validate(); err == nil {
				t.Fatalf("dexSyncPipelineParams.Validate() should reject dexNumbers=%v", bad)
			}

			pokeP := defaultPokemonSyncJobParams()
			pokeP.DexNumbers = bad
			if err := pokeP.Validate(); err == nil {
				t.Fatalf("pokemonSyncJobParams.Validate() should reject dexNumbers=%v", bad)
			}

			evoP := defaultEvolutionSyncJobParams()
			evoP.DexNumbers = bad
			if err := evoP.Validate(); err == nil {
				t.Fatalf("evolutionSyncJobParams.Validate() should reject dexNumbers=%v", bad)
			}

			lsP := defaultLearnsetSyncJobParams()
			lsP.DexNumbers = bad
			if err := lsP.Validate(); err == nil {
				t.Fatalf("learnsetSyncJobParams.Validate() should reject dexNumbers=%v", bad)
			}
		}
	})

	t.Run("missing mode rejects blank-only pokemonNames or shorthand names for Layer 2", func(t *testing.T) {
		p := defaultDexSyncPipelineParams()
		p.Mode = "missing"
		p.Steps = []string{"evolution-sync"}
		p.PokemonNames = []string{"  ", "\t"}
		if err := p.Validate(); err == nil {
			t.Fatal("expected Validate error when missing mode has only blank pokemonNames")
		}

		p2 := defaultDexSyncPipelineParams()
		p2.Mode = "missing"
		p2.Steps = []string{"learnset-sync"}
		p2.Names = []string{"   "}
		if err := p2.Validate(); err == nil {
			t.Fatal("expected Validate error when missing mode has only blank shorthand names")
		}
	})

	t.Run("targeted mode skips Layer 2 for blank-only pokemonNames and trims valid names", func(t *testing.T) {
		var lsCalls []learnsetSyncJobParams
		sched, err := scheduler.New(scheduler.Config{Timezone: "Asia/Shanghai"}, nil)
		if err != nil {
			t.Fatalf("scheduler.New: %v", err)
		}
		if err := scheduler.Register(sched, scheduler.JobConfig[learnsetSyncJobParams]{
			Name:     "learnset-sync",
			Defaults: defaultLearnsetSyncJobParams,
			Validate: learnsetSyncJobParams.Validate,
			Fn: func(_ context.Context, p learnsetSyncJobParams) (any, error) {
				lsCalls = append(lsCalls, p)
				return &datasync.LearnsetSyncSummary{}, nil
			},
		}); err != nil {
			t.Fatalf("register learnset-sync: %v", err)
		}

		blank := defaultDexSyncPipelineParams()
		blank.Mode = "targeted"
		blank.Steps = []string{"learnset-sync"}
		blank.PokemonNames = []string{"  ", ""}
		if err := blank.Validate(); err != nil {
			t.Fatalf("targeted blank Validate: %v", err)
		}
		sum, err := executeDexSyncPipeline(context.Background(), sched, blank)
		if err != nil {
			t.Fatalf("executeDexSyncPipeline(blank): %v", err)
		}
		if len(lsCalls) != 0 {
			t.Fatalf("blank-only pokemonNames must skip learnset-sync, got calls=%+v", lsCalls)
		}
		if len(sum.Steps) != 1 || sum.Steps[0].Job != "learnset-sync" {
			t.Fatalf("expected 1 skipped learnset-sync step, got %+v", sum.Steps)
		}

		trimmed := defaultDexSyncPipelineParams()
		trimmed.Mode = "targeted"
		trimmed.Steps = []string{"learnset-sync"}
		trimmed.PokemonNames = []string{" 皮卡丘 ", "  "}
		if _, err := executeDexSyncPipeline(context.Background(), sched, trimmed); err != nil {
			t.Fatalf("executeDexSyncPipeline(trimmed): %v", err)
		}
		if len(lsCalls) != 1 || len(lsCalls[0].Names) != 1 || lsCalls[0].Names[0] != "皮卡丘" {
			t.Fatalf("expected trimmed pokemonNames=[皮卡丘], got %+v", lsCalls)
		}
	})
}
