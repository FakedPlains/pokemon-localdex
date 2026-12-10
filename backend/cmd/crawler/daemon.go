package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/spf13/cobra"
)

type daemonConfig struct {
	Schedule     string
	Timezone     string
	Season       string
	Formats      string
	IntervalSec  float64
	RefreshRaw   bool
	RunOnStart   bool
	HTTPAddr     string
	TriggerToken string
}

type daemonRunRecord struct {
	Trigger    string            `json:"trigger"`
	StartedAt  time.Time         `json:"startedAt"`
	FinishedAt time.Time         `json:"finishedAt"`
	Duration   string            `json:"duration"`
	Season     string            `json:"season,omitempty"`
	Formats    []string          `json:"formats,omitempty"`
	Results    []usageFormatStat `json:"results,omitempty"`
	Success    bool              `json:"success"`
	Error      string            `json:"error,omitempty"`
}

type crawlerDaemon struct {
	app   *appContext
	cfg   daemonConfig
	loc   *time.Location
	cron  *cron.Cron
	jobID cron.EntryID

	runFn func(ctx context.Context) (*usageRunSummary, error)

	mu        sync.Mutex
	running   bool
	totalRuns int
	lastRun   *daemonRunRecord
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBoolOrDefault(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func envFloatOrDefault(key string, fallback float64) float64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseFloat(v, 64); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func newDaemonCmd(app *appContext) *cobra.Command {
	defaultTZ := envOrDefault("CRAWLER_TZ", envOrDefault("TZ", "Asia/Shanghai"))
	cfg := daemonConfig{}

	cmd := &cobra.Command{
		Use:   "daemon",
		Short: "Run scheduled daily usage crawler daemon with /healthz & /status HTTP server",
		Long: `Runs an independent long-lived crawler daemon scheduled via cron (default: daily at 04:00).
Currently crawls the latest Champions season's single & double usage rankings and builds from pokechamdb.com
and writes results directly to the configured database (DATABASE_URL / PostgreSQL).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			d, err := newCrawlerDaemon(app, cfg)
			if err != nil {
				return err
			}
			return d.Serve(cmd.Context())
		},
	}

	f := cmd.Flags()
	f.StringVar(&cfg.Schedule, "schedule", envOrDefault("CRAWLER_SCHEDULE", "0 4 * * *"), "Cron schedule expression (5-field standard cron, env CRAWLER_SCHEDULE)")
	f.StringVar(&cfg.Timezone, "timezone", defaultTZ, "IANA timezone for cron schedule (env CRAWLER_TZ / TZ)")
	f.StringVar(&cfg.Season, "season", envOrDefault("CRAWLER_SEASON", "latest"), "Season code to crawl, or 'latest' for automatic detection (env CRAWLER_SEASON)")
	f.StringVar(&cfg.Formats, "formats", envOrDefault("CRAWLER_USAGE_FORMATS", "single,double"), "Comma-separated battle formats to crawl (env CRAWLER_USAGE_FORMATS)")
	f.Float64Var(&cfg.IntervalSec, "interval", envFloatOrDefault("CRAWLER_INTERVAL", 4.0), "Request interval in seconds for pokechamdb.com (env CRAWLER_INTERVAL)")
	f.BoolVar(&cfg.RefreshRaw, "refresh-raw", envBoolOrDefault("CRAWLER_REFRESH_RAW", true), "Refresh pokechamdb snapshots on each scheduled run (env CRAWLER_REFRESH_RAW)")
	f.BoolVar(&cfg.RunOnStart, "run-on-start", envBoolOrDefault("CRAWLER_RUN_ON_START", false), "Trigger one crawl cycle immediately after daemon startup (env CRAWLER_RUN_ON_START)")
	f.StringVar(&cfg.HTTPAddr, "http-addr", envOrDefault("CRAWLER_HTTP_ADDR", ":3031"), "HTTP health/status listen address, empty to disable (env CRAWLER_HTTP_ADDR)")
	f.StringVar(&cfg.TriggerToken, "trigger-token", strings.TrimSpace(os.Getenv("CRAWLER_TRIGGER_TOKEN")), "Optional Bearer token required by POST /trigger (env CRAWLER_TRIGGER_TOKEN)")

	return cmd
}

func newCrawlerDaemon(app *appContext, cfg daemonConfig) (*crawlerDaemon, error) {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", cfg.Timezone, err)
	}
	formats := parseUsageFormats(cfg.Formats)
	if len(formats) == 0 {
		return nil, fmt.Errorf("no valid usage formats specified in %q", cfg.Formats)
	}

	d := &crawlerDaemon{
		app: app,
		cfg: cfg,
		loc: loc,
	}
	d.runFn = func(ctx context.Context) (*usageRunSummary, error) {
		opts := app.opts
		opts.refreshRaw = cfg.RefreshRaw
		return execUsage(app.db, opts, cfg.Season, cfg.Formats, "", 0, cfg.IntervalSec, nil)
	}

	logger := cron.PrintfLogger(log.New(os.Stdout, "[CRAWLER-CRON] ", log.LstdFlags))
	c := cron.New(
		cron.WithLocation(loc),
		cron.WithChain(
			cron.Recover(logger),
			cron.SkipIfStillRunning(logger),
		),
	)
	entryID, err := c.AddFunc(cfg.Schedule, func() {
		d.runCycle("cron")
	})
	if err != nil {
		return nil, fmt.Errorf("invalid cron schedule %q: %w", cfg.Schedule, err)
	}
	d.cron = c
	d.jobID = entryID
	return d, nil
}

func (d *crawlerDaemon) runCycle(trigger string) bool {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		log.Printf("[CRAWLER-DAEMON] Skipping %s trigger: another crawl cycle is already running", trigger)
		return false
	}
	d.running = true
	d.mu.Unlock()

	started := time.Now().In(d.loc)
	log.Printf("[CRAWLER-DAEMON] Starting usage crawl cycle (trigger=%s, season=%s, formats=%s, refreshRaw=%v, dryRun=%v)",
		trigger, d.cfg.Season, d.cfg.Formats, d.cfg.RefreshRaw, d.app.opts.dryRun)

	summary, err := d.runFn(context.Background())
	finished := time.Now().In(d.loc)

	rec := &daemonRunRecord{
		Trigger:    trigger,
		StartedAt:  started,
		FinishedAt: finished,
		Duration:   finished.Sub(started).Round(time.Millisecond).String(),
		Success:    err == nil,
	}
	if summary != nil {
		rec.Season = summary.SeasonCode
		rec.Formats = summary.Formats
		rec.Results = summary.Results
	}
	if err != nil {
		rec.Error = err.Error()
		log.Printf("[CRAWLER-DAEMON] Usage crawl cycle FAILED in %s: %v", rec.Duration, err)
	} else {
		log.Printf("[CRAWLER-DAEMON] Usage crawl cycle SUCCEEDED in %s (season=%s, formats=%v)",
			rec.Duration, rec.Season, rec.Formats)
	}

	d.mu.Lock()
	d.running = false
	d.totalRuns++
	d.lastRun = rec
	d.mu.Unlock()
	return true
}

func (d *crawlerDaemon) nextRunTime() *time.Time {
	if d.cron == nil {
		return nil
	}
	entry := d.cron.Entry(d.jobID)
	if entry.Next.IsZero() {
		return nil
	}
	t := entry.Next.In(d.loc)
	return &t
}

func (d *crawlerDaemon) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if d.app != nil && d.app.db != nil {
			if err := d.app.db.PingContext(ctx); err != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]any{
					"ok":      false,
					"service": "pokemon-localdex-crawler",
					"error":   err.Error(),
				})
				return
			}
		}
		d.mu.Lock()
		running := d.running
		d.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"service":  "pokemon-localdex-crawler",
			"schedule": d.cfg.Schedule,
			"timezone": d.cfg.Timezone,
			"running":  running,
			"nextRun":  d.nextRunTime(),
		})
	})

	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		d.mu.Lock()
		running := d.running
		totalRuns := d.totalRuns
		var lastCopy *daemonRunRecord
		if d.lastRun != nil {
			cp := *d.lastRun
			lastCopy = &cp
		}
		d.mu.Unlock()

		writeJSON(w, http.StatusOK, map[string]any{
			"service":   "pokemon-localdex-crawler",
			"schedule":  d.cfg.Schedule,
			"timezone":  d.cfg.Timezone,
			"season":    d.cfg.Season,
			"formats":   parseUsageFormats(d.cfg.Formats),
			"running":   running,
			"totalRuns": totalRuns,
			"nextRun":   d.nextRunTime(),
			"lastRun":   lastCopy,
		})
	})

	mux.HandleFunc("/trigger", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if d.cfg.TriggerToken != "" {
			auth := strings.TrimSpace(r.Header.Get("Authorization"))
			token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			if token == "" {
				token = strings.TrimSpace(r.Header.Get("X-Trigger-Token"))
			}
			if subtle.ConstantTimeCompare([]byte(token), []byte(d.cfg.TriggerToken)) != 1 {
				writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
				return
			}
		}

		d.mu.Lock()
		if d.running {
			d.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": "a crawl cycle is already running",
			})
			return
		}
		d.mu.Unlock()

		go d.runCycle("manual")
		writeJSON(w, http.StatusAccepted, map[string]any{
			"accepted": true,
			"message":  "usage crawl cycle started",
		})
	})

	return mux
}

func (d *crawlerDaemon) Serve(ctx context.Context) error {
	d.cron.Start()
	defer func() {
		stopCtx := d.cron.Stop()
		<-stopCtx.Done()
	}()

	var httpServer *http.Server
	httpErrCh := make(chan error, 1)
	if d.cfg.HTTPAddr != "" {
		httpServer = &http.Server{
			Addr:              d.cfg.HTTPAddr,
			Handler:           d.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
		}
		go func() {
			log.Printf("[CRAWLER-DAEMON] Health/status HTTP server listening on %s (/healthz, /status, POST /trigger)", d.cfg.HTTPAddr)
			if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				httpErrCh <- err
			}
		}()
	}

	next := d.nextRunTime()
	nextStr := "none"
	if next != nil {
		nextStr = next.Format(time.RFC3339)
	}
	log.Printf("[CRAWLER-DAEMON] Scheduler started (schedule=%q, tz=%s, season=%s, formats=%s, nextRun=%s)",
		d.cfg.Schedule, d.cfg.Timezone, d.cfg.Season, d.cfg.Formats, nextStr)

	if d.cfg.RunOnStart {
		go d.runCycle("startup")
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-httpErrCh:
		return err
	case <-ctx.Done():
		log.Printf("[CRAWLER-DAEMON] Context cancelled, shutting down...")
	case sig := <-sigCh:
		log.Printf("[CRAWLER-DAEMON] Received %s, shutting down gracefully...", sig)
	}

	if httpServer != nil {
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutCtx)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
