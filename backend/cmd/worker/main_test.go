package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
)

func TestWorkerFlagsExist(t *testing.T) {
	cmd := newRootCmd()
	for _, name := range []string{
		"database-url",
		"raw-dir",
		"timezone",
		"http-addr",
		"trigger-token",
		"dry-run",
		"usage-enabled",
		"usage-schedule",
		"usage-season",
		"usage-formats",
		"usage-interval",
		"usage-refresh-raw",
		"usage-run-on-start",
	} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("missing expected worker flag --%s", name)
		}
	}
}

func TestDefaultWorkerConfigEnvPrecedenceAndFallback(t *testing.T) {
	t.Setenv("CRAWLER_SCHEDULE", "15 3 * * *")
	t.Setenv("USAGE_SYNC_SCHEDULE", "30 5 * * *")
	t.Setenv("CRAWLER_TZ", "UTC")
	t.Setenv("WORKER_TZ", "")
	t.Setenv("CRAWLER_TRIGGER_TOKEN", "legacy-tok")
	t.Setenv("WORKER_TRIGGER_TOKEN", "")

	cfg := defaultWorkerConfig()
	if cfg.UsageSync.Schedule != "30 5 * * *" {
		t.Fatalf("expected USAGE_SYNC_SCHEDULE to take precedence over CRAWLER_SCHEDULE, got %q", cfg.UsageSync.Schedule)
	}
	if cfg.Timezone != "UTC" {
		t.Fatalf("expected CRAWLER_TZ fallback, got %q", cfg.Timezone)
	}
	if cfg.TriggerToken != "legacy-tok" {
		t.Fatalf("expected CRAWLER_TRIGGER_TOKEN fallback, got %q", cfg.TriggerToken)
	}
}

func TestBuildSchedulerRegistersUsageSyncJob(t *testing.T) {
	cfg := defaultWorkerConfig()
	cfg.UsageSync.Enabled = true
	cfg.UsageSync.Schedule = "0 4 * * *"
	cfg.UsageSync.Formats = "single,double"

	sched, err := buildScheduler(cfg, nil)
	if err != nil {
		t.Fatalf("buildScheduler: %v", err)
	}
	statuses := sched.Statuses()
	if len(statuses) != 1 || statuses[0].Name != "usage-sync" {
		t.Fatalf("expected usage-sync job registered, got %+v", statuses)
	}

	cfg.UsageSync.Formats = "invalid"
	if _, err := buildScheduler(cfg, nil); err == nil {
		t.Fatal("expected error for invalid usage formats")
	}

	cfg.UsageSync.Enabled = false
	sched, err = buildScheduler(cfg, nil)
	if err != nil {
		t.Fatalf("buildScheduler with usage disabled: %v", err)
	}
	if len(sched.Statuses()) != 0 {
		t.Fatalf("expected 0 jobs when usage-sync disabled, got %d", len(sched.Statuses()))
	}
}

func TestUsageSyncParamsDecodeAndValidate(t *testing.T) {
	defaults := func() usageSyncParams {
		return usageSyncParams{
			Season:     "latest",
			Formats:    "single,double",
			RefreshRaw: true,
			Interval:   4.0,
		}
	}

	// Empty raw string keeps defaults
	p := defaults()
	if err := scheduler.DecodeParams("", &p); err != nil {
		t.Fatalf("DecodeParams empty: %v", err)
	}
	if p.Season != "latest" || p.Formats != "single,double" || !p.RefreshRaw || p.Interval != 4.0 {
		t.Fatalf("unexpected defaults: %+v", p)
	}

	// Partial JSON overrides only provided fields
	p = defaults()
	if err := scheduler.DecodeParams(`{"season":"M-9","formats":"double","limit":10,"pokemon":["pikachu","incineroar"],"dryRun":true,"refreshRaw":false,"interval":1.5,"snapshotDate":"2026-12-14"}`, &p); err != nil {
		t.Fatalf("DecodeParams override: %v", err)
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("Validate overridden params: %v", err)
	}
	if p.Season != "M-9" || p.Formats != "double" || p.Limit != 10 || len(p.Pokemon) != 2 || !p.DryRun || p.RefreshRaw || p.Interval != 1.5 || p.SnapshotDate != "2026-12-14" {
		t.Fatalf("unexpected overridden params: %+v", p)
	}

	// Invalid inputs fail decode or validate
	invalidPayloads := []string{
		`{"unknownField":"x"}`,
		`{"formats":"single,bogus"}`,
		`{"limit":-1}`,
		`{"interval":0}`,
		`{"snapshotDate":"2026/12/14"}`,
	}
	for _, raw := range invalidPayloads {
		p = defaults()
		err := scheduler.DecodeParams(raw, &p)
		if err == nil {
			err = p.Validate()
		}
		if err == nil {
			t.Errorf("payload %s: expected error, got nil", raw)
		}
	}
}

func TestUsageSyncTriggerHTTPRejectsInvalidParams(t *testing.T) {
	cfg := defaultWorkerConfig()
	cfg.UsageSync.Enabled = true
	cfg.UsageSync.Schedule = "0 4 * * *"
	cfg.UsageSync.Formats = "single,double"

	sched, err := buildScheduler(cfg, nil)
	if err != nil {
		t.Fatalf("buildScheduler: %v", err)
	}

	for _, payload := range []string{`{"unknownKey":123}`, `{"snapshotDate":"bad"}`, `{broken`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/trigger/usage-sync", strings.NewReader(payload))
		sched.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /trigger/usage-sync payload=%s -> HTTP %d, want 400 (body=%s)", payload, rec.Code, rec.Body.String())
		}
	}
}
