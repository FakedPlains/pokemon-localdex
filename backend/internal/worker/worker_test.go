package worker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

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
	if len(statuses) != 2 || statuses[0].Name != "champions-season-sync" || statuses[1].Name != "usage-sync" {
		t.Fatalf("expected [champions-season-sync, usage-sync] registered, got %+v", statuses)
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
		cfg.JobsConfigJSON = `{"jobs":{"champions-season-sync":{"enabled":false},"usage-sync":{"enabled":false}}}`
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

	t.Run("deploy jobs.json is valid", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.JobsConfigPath = filepath.Join("..", "..", "..", "deploy", "worker", "jobs.json")
		w, err := New(nil, cfg, nil, nil)
		if err != nil {
			t.Fatalf("deploy/worker/jobs.json failed validation: %v", err)
		}
		names := make([]string, 0, len(w.Statuses()))
		for _, st := range w.Statuses() {
			names = append(names, st.Name)
		}
		if len(names) != 2 || names[0] != "champions-season-sync" || names[1] != "usage-sync" {
			t.Fatalf("expected enabled jobs [champions-season-sync usage-sync], got %v", names)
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
}
