package worker

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/scheduler"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/spf13/cobra"
)

// Config holds worker-wide runtime settings shared by all job modules.
type Config struct {
	DatabaseURL    string
	RawDir         string
	Timezone       string
	HTTPAddr       string
	TriggerToken   string
	JobsConfigPath string
	JobsConfigJSON string
	DryRun         bool
}

// DefaultConfig populates Config from standard WORKER_* (and legacy CRAWLER_*) environment variables.
func DefaultConfig() Config {
	return Config{
		DatabaseURL:    strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RawDir:         envFirst("data/raw", "WORKER_RAW_DIR", "RAW_DIR"),
		Timezone:       envFirst("Asia/Shanghai", "WORKER_TZ", "CRAWLER_TZ", "TZ"),
		HTTPAddr:       envFirst("127.0.0.1:3031", "WORKER_HTTP_ADDR", "CRAWLER_HTTP_ADDR"),
		TriggerToken:   envFirst("", "WORKER_TRIGGER_TOKEN", "CRAWLER_TRIGGER_TOKEN"),
		JobsConfigPath: envFirst("", "WORKER_JOBS_CONFIG"),
		JobsConfigJSON: envFirst("", "WORKER_JOBS_JSON"),
	}
}

// Worker owns the configured Scheduler and registered job modules.
// It mirrors internal/api.Server as the application-level entrypoint for background jobs.
type Worker struct {
	sched *scheduler.Scheduler
}

// New validates declarative JSON job config, builds the underlying Scheduler,
// and registers every enabled JobModule plugin.
// If mods is nil, all globally registered modules are instantiated automatically.
func New(st *store.Store, cfg Config, mods []JobModule, cmd *cobra.Command) (*Worker, error) {
	if mods == nil {
		mods = InstantiateModules()
	}

	jobsCfg, err := LoadJobsConfig(cfg.JobsConfigPath, cfg.JobsConfigJSON)
	if err != nil {
		return nil, err
	}

	known := make(map[string]bool, len(mods))
	for _, m := range mods {
		known[m.Name()] = true
	}
	if len(jobsCfg.Jobs) > 0 {
		var unknown []string
		for name := range jobsCfg.Jobs {
			if !known[name] {
				unknown = append(unknown, name)
			}
		}
		if len(unknown) > 0 {
			sort.Strings(unknown)
			return nil, fmt.Errorf("jobs config contains unknown job(s): %s", strings.Join(unknown, ", "))
		}
	}

	sched, err := scheduler.New(scheduler.Config{
		ServiceName:  "pokemon-localdex-worker",
		Timezone:     cfg.Timezone,
		HTTPAddr:     cfg.HTTPAddr,
		TriggerToken: cfg.TriggerToken,
	}, st)
	if err != nil {
		return nil, err
	}

	for _, m := range mods {
		var ovPtr *JobOverride
		if ov, ok := jobsCfg.Jobs[m.Name()]; ok {
			cp := ov
			ovPtr = &cp
		}
		if err := m.Register(sched, cfg, ovPtr, cmd, st); err != nil {
			return nil, fmt.Errorf("register job %q: %w", m.Name(), err)
		}
	}

	return &Worker{sched: sched}, nil
}

// Serve runs the cron scheduler and probe HTTP server until ctx is cancelled or a signal arrives.
func (w *Worker) Serve(ctx context.Context) error {
	return w.sched.Serve(ctx)
}

// Handler returns the HTTP probe/admin handler (/healthz, /status, POST /trigger[/{job}]).
func (w *Worker) Handler() http.Handler {
	return w.sched.Handler()
}

// Statuses returns the current status snapshot of all registered jobs.
func (w *Worker) Statuses() []scheduler.JobStatus {
	return w.sched.Statuses()
}

// Scheduler exposes the underlying scheduler instance for advanced wiring or tests.
func (w *Worker) Scheduler() *scheduler.Scheduler {
	return w.sched
}
