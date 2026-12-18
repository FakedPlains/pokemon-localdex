package main

import "testing"

func TestWorkerFlagsExist(t *testing.T) {
	cmd := newRootCmd()
	for _, name := range []string{
		"database-url",
		"raw-dir",
		"timezone",
		"http-addr",
		"trigger-token",
		"jobs-config",
		"dry-run",
		"champions-season-enabled",
		"champions-season-schedule",
		"champions-season-lead-days",
		"champions-season-interval",
		"champions-season-refresh-raw",
		"champions-season-run-on-start",
		"champions-regulation-enabled",
		"champions-regulation-schedule",
		"champions-regulation-lead-days",
		"champions-regulation-interval",
		"champions-regulation-refresh-raw",
		"champions-regulation-run-on-start",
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
