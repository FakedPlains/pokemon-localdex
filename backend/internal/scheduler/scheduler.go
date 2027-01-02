package scheduler

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"
)

// ErrJobNotFound is returned when triggering an unregistered job name.
var ErrJobNotFound = errors.New("scheduler: job not found")

// ErrInvalidParams is returned when trigger parameters fail a job's ValidateParams check.
var ErrInvalidParams = errors.New("scheduler: invalid job params")

// ErrSchedulerClosing is returned when a trigger arrives after graceful shutdown has begun.
var ErrSchedulerClosing = errors.New("scheduler: closing")

type triggerContextKey struct{}

// TriggerFromContext returns the trigger source ("cron", "manual", "startup", or "")
// associated with the current job execution context.
func TriggerFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(triggerContextKey{}).(string); ok {
		return v
	}
	return ""
}

// Pinger checks downstream dependency health (e.g. PostgreSQL) for /healthz.
// *store.Store implements this interface directly.
type Pinger interface {
	Ping(ctx context.Context) error
}

// NoParams is a marker parameter type for jobs that accept no manual trigger parameters.
// Passing unknown JSON fields to a NoParams job is automatically rejected with 400.
type NoParams struct{}

// JobConfig describes one periodic job registered with the Scheduler.
// P is the strongly-typed JSON parameter struct for manual triggers (use NoParams if none).
// Defaults returns P populated with default values; Register defensively deep-clones the
// returned value before unmarshaling trigger JSON onto it, preventing shared slice/pointer
// mutation or data races across concurrent triggers.
type JobConfig[P any] struct {
	Name        string
	Description string
	Schedule    string
	RunOnStart  bool
	Defaults    func() P
	Validate    func(P) error
	Fn          func(ctx context.Context, params P) (any, error)
}

// jobSpec is the internal type-erased job definition stored inside Scheduler.
type jobSpec struct {
	name         string
	description  string
	schedule     string
	runOnStart   bool
	decodeParams func(rawParams string) (any, error)
	fn           func(ctx context.Context, decodedParams any) (any, error)
}

// Config configures the Scheduler runtime and optional HTTP admin probe server.
type Config struct {
	ServiceName  string
	Timezone     string
	HTTPAddr     string
	TriggerToken string
}

// RunRecord captures telemetry for the most recent execution of a job.
type RunRecord struct {
	Job        string          `json:"job"`
	Trigger    string          `json:"trigger"`
	Params     json.RawMessage `json:"params,omitempty"`
	StartedAt  time.Time       `json:"startedAt"`
	FinishedAt time.Time       `json:"finishedAt"`
	Duration   string          `json:"duration"`
	Success    bool            `json:"success"`
	Result     any             `json:"result,omitempty"`
	Error      string          `json:"error,omitempty"`
}

// JobStatus is the public status view of one registered job returned by /status.
type JobStatus struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Schedule    string     `json:"schedule"`
	Running     bool       `json:"running"`
	TotalRuns   int        `json:"totalRuns"`
	NextRun     *time.Time `json:"nextRun,omitempty"`
	LastRun     *RunRecord `json:"lastRun,omitempty"`
}

type registeredJob struct {
	spec    jobSpec
	entryID cron.EntryID

	mu        sync.Mutex
	running   bool
	totalRuns int
	lastRun   *RunRecord
}

// Scheduler runs registered periodic jobs via cron with per-job single-flight protection
// and exposes /healthz, /status, and POST /trigger[/{job}] HTTP endpoints.
type Scheduler struct {
	cfg    Config
	loc    *time.Location
	pinger Pinger
	cron   *cron.Cron

	mu       sync.RWMutex
	runCtx   context.Context
	closing  bool
	jobs     map[string]*registeredJob
	jobOrder []string

	wg sync.WaitGroup
}

// New validates configuration and constructs a Scheduler.
func New(cfg Config, pinger Pinger) (*Scheduler, error) {
	if strings.TrimSpace(cfg.ServiceName) == "" {
		cfg.ServiceName = "pokemon-localdex-worker"
	}
	if strings.TrimSpace(cfg.Timezone) == "" {
		cfg.Timezone = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", cfg.Timezone, err)
	}

	logger := cron.PrintfLogger(log.New(os.Stdout, "[SCHEDULER-CRON] ", log.LstdFlags))
	c := cron.New(
		cron.WithLocation(loc),
		cron.WithChain(
			cron.Recover(logger),
			cron.SkipIfStillRunning(logger),
		),
	)

	return &Scheduler{
		cfg:    cfg,
		loc:    loc,
		pinger: pinger,
		cron:   c,
		runCtx: context.Background(),
		jobs:   make(map[string]*registeredJob),
	}, nil
}

// Register adds a job to the scheduler.
// Job names must be non-empty and unique. Schedule uses standard 5-field cron syntax,
// or empty string for manual/pipeline-only jobs (not scheduled on cron, still reachable
// via POST /trigger/{job}, /status, and RunJobSync).
// Raw JSON trigger params are strictly decoded onto Defaults() and validated before execution.
func Register[P any](s *Scheduler, cfg JobConfig[P]) error {
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		return fmt.Errorf("job name is required")
	}
	if strings.Contains(name, "/") {
		return fmt.Errorf("job name %q must not contain '/'", name)
	}
	if cfg.Fn == nil {
		return fmt.Errorf("job %q handler function is required", name)
	}
	schedule := strings.TrimSpace(cfg.Schedule)

	decodeAndValidate := func(raw string) (P, error) {
		var p P
		if cfg.Defaults != nil {
			// Deep-clone Defaults() before JSON unmarshaling or job execution so callers
			// returning a captured defaults struct cannot suffer in-place slice/pointer
			// corruption or data races across concurrent triggers.
			p = cloneParams(cfg.Defaults())
		}
		if err := DecodeParams(raw, &p); err != nil {
			return p, err
		}
		if cfg.Validate != nil {
			if err := cfg.Validate(p); err != nil {
				return p, err
			}
		}
		return p, nil
	}

	spec := jobSpec{
		name:        name,
		description: cfg.Description,
		schedule:    schedule,
		runOnStart:  cfg.RunOnStart,
		decodeParams: func(raw string) (any, error) {
			return decodeAndValidate(raw)
		},
		fn: func(ctx context.Context, decoded any) (any, error) {
			var p P
			if decoded != nil {
				p = decoded.(P)
			}
			return cfg.Fn(ctx, p)
		},
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.jobs[name]; exists {
		return fmt.Errorf("job %q is already registered", name)
	}

	rj := &registeredJob{spec: spec}
	if schedule != "" {
		entryID, err := s.cron.AddFunc(schedule, func() {
			_, _ = s.RunJob(name, "cron")
		})
		if err != nil {
			return fmt.Errorf("job %q invalid cron schedule %q: %w", name, schedule, err)
		}
		rj.entryID = entryID
	}
	s.jobs[name] = rj
	s.jobOrder = append(s.jobOrder, name)
	return nil
}

// Start starts the internal cron loop without blocking (primarily for tests).
func (s *Scheduler) Start() {
	s.cron.Start()
}

// Stop stops the internal cron loop and waits for active scheduled callbacks to exit.
func (s *Scheduler) Stop() {
	stopCtx := s.cron.Stop()
	<-stopCtx.Done()
}

// RunJob executes one single-flight run of the named job synchronously with default parameters.
// Returns (false, nil) if the job is already running, or (false, ErrJobNotFound) if unknown.
func (s *Scheduler) RunJob(name, trigger string) (bool, error) {
	return s.RunJobWithParams(name, trigger, "")
}

// RunJobWithParams validates rawParams (a JSON object string, or empty for defaults)
// and executes one single-flight run of the named job synchronously.
func (s *Scheduler) RunJobWithParams(name, trigger, rawParams string) (bool, error) {
	rawParams = strings.TrimSpace(rawParams)
	decoded, err := s.prepareJobParams(name, rawParams)
	if err != nil {
		return false, err
	}
	rj, ctx, ok, err := s.acquireJob(name)
	if err != nil || !ok {
		return false, err
	}
	_, _ = s.executeAcquired(rj, ctx, trigger, rawParams, decoded)
	return true, nil
}

// RunJobSync validates rawParams, acquires the target job's single-flight lock, runs it
// synchronously under a context bound to both caller ctx and scheduler shutdown, and returns
// the completed RunRecord. Intended for pipeline orchestrators invoking registered atomic jobs.
// Returns (nil, false, nil) if the target job is already running.
func (s *Scheduler) RunJobSync(ctx context.Context, name, trigger, rawParams string) (*RunRecord, bool, error) {
	rawParams = strings.TrimSpace(rawParams)
	decoded, err := s.prepareJobParams(name, rawParams)
	if err != nil {
		return nil, false, err
	}
	rj, schedCtx, ok, err := s.acquireJob(name)
	if err != nil || !ok {
		return nil, false, err
	}
	effCtx := schedCtx
	if ctx != nil {
		var cancel context.CancelFunc
		effCtx, cancel = context.WithCancel(ctx)
		stopLink := context.AfterFunc(schedCtx, cancel)
		defer func() {
			stopLink()
			cancel()
		}()
	}
	rec, runErr := s.executeAcquired(rj, effCtx, trigger, rawParams, decoded)
	return rec, true, runErr
}

// triggerJobAsync validates rawParams, atomically acquires single-flight ownership,
// and launches the job in a goroutine.
func (s *Scheduler) triggerJobAsync(name, trigger, rawParams string) (bool, error) {
	rawParams = strings.TrimSpace(rawParams)
	decoded, err := s.prepareJobParams(name, rawParams)
	if err != nil {
		return false, err
	}
	rj, ctx, ok, err := s.acquireJob(name)
	if err != nil || !ok {
		return false, err
	}
	go func() {
		_, _ = s.executeAcquired(rj, ctx, trigger, rawParams, decoded)
	}()
	return true, nil
}

func (s *Scheduler) prepareJobParams(name, rawParams string) (any, error) {
	s.mu.RLock()
	rj, exists := s.jobs[name]
	s.mu.RUnlock()
	if !exists {
		return nil, fmt.Errorf("%w: %s", ErrJobNotFound, name)
	}
	if rj.spec.decodeParams != nil {
		decoded, err := rj.spec.decodeParams(rawParams)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidParams, err)
		}
		return decoded, nil
	}
	return nil, nil
}

func (s *Scheduler) acquireJob(name string) (*registeredJob, context.Context, bool, error) {
	// Hold s.mu.RLock across the closing check and s.wg.Add(1) so Serve's shutdown path
	// (which acquires s.mu.Lock to set closing=true before calling s.wg.Wait) can never
	// race an incoming trigger against WaitGroup.Wait.
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closing {
		return nil, nil, false, ErrSchedulerClosing
	}
	rj, exists := s.jobs[name]
	if !exists {
		return nil, nil, false, fmt.Errorf("%w: %s", ErrJobNotFound, name)
	}
	ctx := s.runCtx
	if ctx == nil {
		ctx = context.Background()
	}

	rj.mu.Lock()
	if rj.running {
		rj.mu.Unlock()
		return rj, nil, false, nil
	}
	rj.running = true
	s.wg.Add(1)
	rj.mu.Unlock()
	return rj, ctx, true, nil
}

func (s *Scheduler) executeAcquired(rj *registeredJob, ctx context.Context, trigger, rawParams string, decodedParams any) (*RunRecord, error) {
	defer s.wg.Done()

	// Normalize whitespace-only rawParams to "" so lastRun.Params never stores an invalid
	// json.RawMessage (e.g. "   "), which would break /status JSON marshaling.
	rawParams = strings.TrimSpace(rawParams)
	started := time.Now().In(s.loc)
	if rawParams != "" {
		log.Printf("[WORKER] Starting job %q (trigger=%s, params=%s)", rj.spec.name, trigger, rawParams)
	} else {
		log.Printf("[WORKER] Starting job %q (trigger=%s)", rj.spec.name, trigger)
	}

	var recorded bool
	defer func() {
		if !recorded {
			rj.mu.Lock()
			rj.running = false
			rj.mu.Unlock()
		}
	}()

	jobCtx := context.WithValue(ctx, triggerContextKey{}, trigger)
	res, err := func() (out any, fnErr error) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[WORKER] Job %q PANICKED (trigger=%s): %v\n%s", rj.spec.name, trigger, r, debug.Stack())
				out = nil
				fnErr = fmt.Errorf("panic: %v", r)
			}
		}()
		return rj.spec.fn(jobCtx, decodedParams)
	}()
	finished := time.Now().In(s.loc)

	var recordedParams json.RawMessage
	if rawParams != "" {
		recordedParams = json.RawMessage(rawParams)
	}

	rec := &RunRecord{
		Job:        rj.spec.name,
		Trigger:    trigger,
		Params:     recordedParams,
		StartedAt:  started,
		FinishedAt: finished,
		Duration:   finished.Sub(started).Round(time.Millisecond).String(),
		Success:    err == nil,
		Result:     res,
	}
	if err != nil {
		rec.Error = err.Error()
		log.Printf("[WORKER] Job %q FAILED in %s: %v", rj.spec.name, rec.Duration, err)
	} else {
		log.Printf("[WORKER] Job %q SUCCEEDED in %s", rj.spec.name, rec.Duration)
	}

	rj.mu.Lock()
	rj.running = false
	rj.totalRuns++
	rj.lastRun = rec
	recorded = true
	rj.mu.Unlock()
	return rec, err
}

func (s *Scheduler) nextRunTime(entryID cron.EntryID) *time.Time {
	if s.cron == nil || entryID == 0 {
		return nil
	}
	entry := s.cron.Entry(entryID)
	if entry.Next.IsZero() {
		return nil
	}
	t := entry.Next.In(s.loc)
	return &t
}

// Statuses returns a snapshot of all registered jobs in registration order.
func (s *Scheduler) Statuses() []JobStatus {
	s.mu.RLock()
	order := append([]string(nil), s.jobOrder...)
	jobList := make([]*registeredJob, 0, len(order))
	for _, name := range order {
		if rj, ok := s.jobs[name]; ok {
			jobList = append(jobList, rj)
		}
	}
	s.mu.RUnlock()

	out := make([]JobStatus, 0, len(jobList))
	for _, rj := range jobList {
		rj.mu.Lock()
		running := rj.running
		totalRuns := rj.totalRuns
		var lastCopy *RunRecord
		if rj.lastRun != nil {
			cp := *rj.lastRun
			if len(rj.lastRun.Params) > 0 {
				cp.Params = append(json.RawMessage(nil), rj.lastRun.Params...)
			}
			lastCopy = &cp
		}
		rj.mu.Unlock()

		out = append(out, JobStatus{
			Name:        rj.spec.name,
			Description: rj.spec.description,
			Schedule:    rj.spec.schedule,
			Running:     running,
			TotalRuns:   totalRuns,
			NextRun:     s.nextRunTime(rj.entryID),
			LastRun:     lastCopy,
		})
	}
	return out
}

// Handler builds the HTTP handler serving /healthz, /status, and POST /trigger[/{job}].
func (s *Scheduler) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if s.pinger != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			if err := s.pinger.Ping(ctx); err != nil {
				log.Printf("[WORKER] Healthz database ping failed: %v", err)
				writeJSON(w, http.StatusServiceUnavailable, map[string]any{
					"ok":      false,
					"service": s.cfg.ServiceName,
					"error":   "database unavailable",
				})
				return
			}
		}
		statuses := s.Statuses()
		anyRunning := false
		for _, st := range statuses {
			if st.Running {
				anyRunning = true
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"service":  s.cfg.ServiceName,
			"timezone": s.cfg.Timezone,
			"running":  anyRunning,
			"jobCount": len(statuses),
		})
	})

	requireAuth := func(w http.ResponseWriter, r *http.Request, op string) bool {
		if s.cfg.TriggerToken == "" {
			return true
		}
		token := extractTriggerToken(r)
		if subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.TriggerToken)) != 1 {
			log.Printf("[WORKER] %s rejected (status=%d, path=%q): unauthorized", op, http.StatusUnauthorized, r.URL.Path)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return false
		}
		return true
	}

	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireAuth(w, r, "Status") {
			return
		}
		statuses := s.Statuses()
		anyRunning := false
		for _, st := range statuses {
			if st.Running {
				anyRunning = true
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"service":  s.cfg.ServiceName,
			"timezone": s.cfg.Timezone,
			"running":  anyRunning,
			"jobs":     statuses,
		})
	})

	triggerHandler := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireAuth(w, r, "Trigger") {
			return
		}

		targetJob := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/trigger"))
		targetJob = strings.Trim(targetJob, "/")
		if targetJob == "" {
			targetJob = strings.TrimSpace(r.URL.Query().Get("job"))
		}

		if targetJob == "" {
			s.mu.RLock()
			order := append([]string(nil), s.jobOrder...)
			s.mu.RUnlock()
			switch len(order) {
			case 0:
				log.Printf("[WORKER] Trigger rejected (status=%d): no jobs registered", http.StatusNotFound)
				writeJSON(w, http.StatusNotFound, map[string]any{"error": "no jobs registered"})
				return
			case 1:
				targetJob = order[0]
			default:
				log.Printf("[WORKER] Trigger rejected (status=%d): job name required (%d jobs registered)", http.StatusBadRequest, len(order))
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error": "multiple jobs registered; specify /trigger/{job} or ?job=<name>",
					"jobs":  order,
				})
				return
			}
		}

		rawParams, err := extractRawTriggerParams(r)
		if err != nil {
			log.Printf("[WORKER] Trigger rejected (status=%d, job=%q): %v", http.StatusBadRequest, targetJob, err)
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}

		started, err := s.triggerJobAsync(targetJob, "manual", rawParams)
		if errors.Is(err, ErrJobNotFound) {
			log.Printf("[WORKER] Trigger rejected (status=%d, job=%q): unknown job", http.StatusNotFound, targetJob)
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": fmt.Sprintf("unknown job %q", targetJob),
			})
			return
		}
		if errors.Is(err, ErrInvalidParams) {
			log.Printf("[WORKER] Trigger rejected (status=%d, job=%q): %v", http.StatusBadRequest, targetJob, err)
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": err.Error(),
				"job":   targetJob,
			})
			return
		}
		if errors.Is(err, ErrSchedulerClosing) {
			log.Printf("[WORKER] Trigger rejected (status=%d, job=%q): scheduler is shutting down", http.StatusServiceUnavailable, targetJob)
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "scheduler is shutting down"})
			return
		}
		if err != nil {
			log.Printf("[WORKER] Trigger job %q failed: %v", targetJob, err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal server error"})
			return
		}
		if !started {
			log.Printf("[WORKER] Trigger rejected (status=%d, job=%q): job is already running", http.StatusConflict, targetJob)
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": fmt.Sprintf("job %q is already running", targetJob),
				"job":   targetJob,
			})
			return
		}

		resp := map[string]any{
			"accepted": true,
			"job":      targetJob,
			"message":  fmt.Sprintf("job %q started", targetJob),
		}
		if rawParams != "" {
			resp["params"] = json.RawMessage(rawParams)
		}
		writeJSON(w, http.StatusAccepted, resp)
	}

	mux.HandleFunc("/trigger", triggerHandler)
	mux.HandleFunc("/trigger/", triggerHandler)

	return mux
}

// Serve starts the cron scheduler and optional HTTP probe server, blocking until ctx
// is cancelled or SIGINT/SIGTERM is received, then cancels any active jobs and drains gracefully.
func (s *Scheduler) Serve(ctx context.Context) error {
	runCtx, cancelRun := context.WithCancel(ctx)
	s.mu.Lock()
	s.runCtx = runCtx
	s.closing = false
	startupJobs := make([]string, 0, len(s.jobOrder))
	for _, name := range s.jobOrder {
		if rj, ok := s.jobs[name]; ok && rj.spec.runOnStart {
			startupJobs = append(startupJobs, name)
		}
	}
	s.mu.Unlock()

	var httpServer *http.Server
	httpErrCh := make(chan error, 1)
	if s.cfg.HTTPAddr != "" {
		if s.cfg.TriggerToken == "" && !isLoopbackAddr(s.cfg.HTTPAddr) {
			log.Printf("[WORKER] WARNING: HTTP server listening on non-loopback address %q without WORKER_TRIGGER_TOKEN", s.cfg.HTTPAddr)
		}
		httpServer = &http.Server{
			Addr:              s.cfg.HTTPAddr,
			Handler:           s.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
		}
		go func() {
			log.Printf("[WORKER] Health/status HTTP server listening on %s (/healthz, /status, POST /trigger[/{job}])", s.cfg.HTTPAddr)
			if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				httpErrCh <- err
			}
		}()
	}

	s.cron.Start()
	defer func() {
		// Deterministic shutdown sequence: stop accepting new jobs -> shut down HTTP -> stop cron -> cancel running -> wait.
		s.mu.Lock()
		s.closing = true
		s.mu.Unlock()

		if httpServer != nil {
			shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = httpServer.Shutdown(shutCtx)
			cancel()
		}
		stopCtx := s.cron.Stop()
		<-stopCtx.Done()
		cancelRun()
		s.wg.Wait()
	}()

	for _, st := range s.Statuses() {
		nextStr := "none"
		if st.NextRun != nil {
			nextStr = st.NextRun.Format(time.RFC3339)
		}
		log.Printf("[WORKER] Scheduled job %q (schedule=%q, tz=%s, nextRun=%s)",
			st.Name, st.Schedule, s.cfg.Timezone, nextStr)
	}

	for _, name := range startupJobs {
		_, _ = s.triggerJobAsync(name, "startup", "")
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	select {
	case err := <-httpErrCh:
		return err
	case <-ctx.Done():
		log.Printf("[WORKER] Context cancelled, shutting down...")
	case sig := <-sigCh:
		log.Printf("[WORKER] Received %s, shutting down gracefully...", sig)
	}

	return nil
}

// extractTriggerToken parses case-insensitive "Authorization: Bearer <token>",
// falling back to X-Trigger-Token when Authorization is absent or uses another scheme.
func extractTriggerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) >= 7 && strings.EqualFold(auth[:7], "bearer ") {
		if tok := strings.TrimSpace(auth[7:]); tok != "" {
			return tok
		}
	}
	return strings.TrimSpace(r.Header.Get("X-Trigger-Token"))
}

func isLoopbackAddr(addr string) bool {
	host := addr
	if idx := strings.LastIndex(addr, ":"); idx >= 0 {
		host = addr[:idx]
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	return host == "127.0.0.1" || host == "::1" || strings.EqualFold(host, "localhost")
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
