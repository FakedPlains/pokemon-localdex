package main

import (
	"testing"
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
