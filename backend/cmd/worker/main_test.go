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
		"champions-enabled",
		"champions-schedule",
		"champions-lead-days",
		"champions-scopes",
		"champions-interval",
		"champions-refresh-raw",
		"champions-run-on-start",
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
