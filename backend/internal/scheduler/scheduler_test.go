package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type stubPinger struct {
	err error
}

func (p stubPinger) Ping(context.Context) error { return p.err }

func TestNewAndRegisterValidation(t *testing.T) {
	if _, err := New(Config{Timezone: "Invalid/Zone"}, nil); err == nil {
		t.Fatal("expected error for invalid timezone")
	}

	s, err := New(Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	noop := func(context.Context, NoParams) (any, error) { return nil, nil }
	if err := Register(s, JobConfig[NoParams]{Name: "", Schedule: "0 4 * * *", Fn: noop}); err == nil {
		t.Fatal("expected error for empty job name")
	}
	if err := Register(s, JobConfig[NoParams]{Name: "bad/name", Schedule: "0 4 * * *", Fn: noop}); err == nil {
		t.Fatal("expected error for job name with slash")
	}
	if err := Register(s, JobConfig[NoParams]{Name: "no-fn", Schedule: "0 4 * * *"}); err == nil {
		t.Fatal("expected error for nil handler")
	}
	if err := Register(s, JobConfig[NoParams]{Name: "bad-cron", Schedule: "not a cron", Fn: noop}); err == nil {
		t.Fatal("expected error for invalid cron expression")
	}
	if err := Register(s, JobConfig[NoParams]{Name: "usage-sync", Schedule: "0 4 * * *", Fn: noop}); err != nil {
		t.Fatalf("Register valid job: %v", err)
	}
	if err := Register(s, JobConfig[NoParams]{Name: "usage-sync", Schedule: "0 5 * * *", Fn: noop}); err == nil {
		t.Fatal("expected error for duplicate job name")
	}
}

func TestEndpointsSingleJobHealthStatusAndTrigger(t *testing.T) {
	var runs atomic.Int32
	s, err := New(Config{
		ServiceName:  "test-worker",
		Timezone:     "Asia/Shanghai",
		TriggerToken: "secret-token",
	}, stubPinger{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := Register(s, JobConfig[NoParams]{
		Name:        "usage-sync",
		Description: "Sync daily ranked usage",
		Schedule:    "0 4 * * *",
		Fn: func(ctx context.Context, _ NoParams) (any, error) {
			runs.Add(1)
			return map[string]any{"season": "M-9"}, nil
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	s.Start()
	defer s.Stop()
	h := s.Handler()

	// GET /healthz
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("decode /healthz: %v", err)
	}
	if health["ok"] != true || health["service"] != "test-worker" || health["jobCount"] != float64(1) {
		t.Fatalf("unexpected /healthz payload: %v", health)
	}

	// POST /trigger without token -> 401
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST /trigger without token = %d, want 401", rec.Code)
	}

	// POST /trigger on NoParams job with unexpected param -> 400
	badReq := httptest.NewRequest(http.MethodPost, "/trigger", strings.NewReader(`{"unexpected":1}`))
	badReq.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, badReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /trigger NoParams with unexpected field = %d, want 400", rec.Code)
	}

	// POST /trigger with case-insensitive bearer token -> 202 (defaults to sole job)
	req := httptest.NewRequest(http.MethodPost, "/trigger", nil)
	req.Header.Set("Authorization", "bearer secret-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /trigger with token = %d, want 202 (body=%s)", rec.Code, rec.Body.String())
	}

	// Non-Bearer Authorization falls back to X-Trigger-Token
	fbReq := httptest.NewRequest(http.MethodPost, "/trigger", nil)
	fbReq.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	fbReq.Header.Set("X-Trigger-Token", "secret-token")
	if got := extractTriggerToken(fbReq); got != "secret-token" {
		t.Fatalf("extractTriggerToken fallback = %q, want secret-token", got)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runs.Load() >= 1 && !s.Statuses()[0].Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if runs.Load() != 1 {
		t.Fatalf("expected 1 run, got %d", runs.Load())
	}

	// GET /status requires auth when TriggerToken is configured
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /status without token = %d, want 401", rec.Code)
	}

	// GET /status with valid Bearer token reflects completed run
	rec = httptest.NewRecorder()
	statusReq := httptest.NewRequest(http.MethodGet, "/status", nil)
	statusReq.Header.Set("Authorization", "Bearer secret-token")
	h.ServeHTTP(rec, statusReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /status = %d, want 200", rec.Code)
	}
	var status struct {
		Service string      `json:"service"`
		Jobs    []JobStatus `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode /status: %v", err)
	}
	if len(status.Jobs) != 1 || status.Jobs[0].TotalRuns != 1 || status.Jobs[0].LastRun == nil || !status.Jobs[0].LastRun.Success || status.Jobs[0].NextRun == nil {
		t.Fatalf("unexpected /status payload: %+v", status)
	}
}

func TestMultiJobIndependentConcurrencyAndTriggerRouting(t *testing.T) {
	startedA := make(chan struct{})
	releaseA := make(chan struct{})
	var runsB atomic.Int32

	s, err := New(Config{Timezone: "Asia/Shanghai"}, stubPinger{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := Register(s, JobConfig[NoParams]{
		Name:     "job-a",
		Schedule: "0 4 * * *",
		Fn: func(ctx context.Context, _ NoParams) (any, error) {
			close(startedA)
			<-releaseA
			return "done-a", nil
		},
	}); err != nil {
		t.Fatalf("Register job-a: %v", err)
	}
	if err := Register(s, JobConfig[NoParams]{
		Name:     "job-b",
		Schedule: "30 7 * * *",
		Fn: func(ctx context.Context, _ NoParams) (any, error) {
			runsB.Add(1)
			return "done-b", nil
		},
	}); err != nil {
		t.Fatalf("Register job-b: %v", err)
	}

	h := s.Handler()

	// Multiple jobs registered: POST /trigger without job name -> 400
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /trigger ambiguous = %d, want 400", rec.Code)
	}

	// Unknown job -> 404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST /trigger/unknown = %d, want 404", rec.Code)
	}

	// Start job-a
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger/job-a", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /trigger/job-a = %d, want 202", rec.Code)
	}
	<-startedA

	// Triggering job-a again while running -> 409 Conflict
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger/job-a", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate POST /trigger/job-a = %d, want 409", rec.Code)
	}

	// Meanwhile job-b can run independently via ?job=job-b -> 202
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger?job=job-b", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /trigger?job=job-b while job-a running = %d, want 202", rec.Code)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && runsB.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if runsB.Load() != 1 {
		t.Fatalf("expected job-b to complete independently, runsB=%d", runsB.Load())
	}

	close(releaseA)
	s.wg.Wait()
}

func TestHealthzReturns503WhenPingFails(t *testing.T) {
	s, err := New(Config{Timezone: "UTC"}, stubPinger{err: errors.New("db down")})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /healthz on ping error = %d, want 503", rec.Code)
	}
}

func TestServeGracefulShutdownCancelsActiveJob(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})

	s, err := New(Config{Timezone: "UTC"}, stubPinger{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := Register(s, JobConfig[NoParams]{
		Name:       "slow-job",
		Schedule:   "0 4 * * *",
		RunOnStart: true,
		Fn: func(ctx context.Context, _ NoParams) (any, error) {
			close(started)
			<-ctx.Done()
			close(cancelled)
			return nil, ctx.Err()
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- s.Serve(ctx)
	}()

	<-started
	cancel()

	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("active job context was not cancelled on shutdown")
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not exit promptly after shutdown")
	}
}

func TestRegisterTriggerParamsDefaultsAndErrors(t *testing.T) {
	type syncParams struct {
		Season  string `json:"season"`
		Formats string `json:"formats"`
		Limit   int    `json:"limit"`
		DryRun  bool   `json:"dryRun"`
	}

	var mu sync.Mutex
	var got syncParams
	var runs atomic.Int32

	s, err := New(Config{Timezone: "Asia/Shanghai"}, stubPinger{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := Register(s, JobConfig[syncParams]{
		Name:     "sync-job",
		Schedule: "0 4 * * *",
		Defaults: func() syncParams {
			return syncParams{Season: "latest", Formats: "single,double", Limit: 0, DryRun: false}
		},
		Validate: func(p syncParams) error {
			if p.Limit < 0 {
				return errors.New("limit must be >= 0")
			}
			return nil
		},
		Fn: func(ctx context.Context, p syncParams) (any, error) {
			mu.Lock()
			got = p
			mu.Unlock()
			runs.Add(1)
			return "ok", nil
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	h := s.Handler()

	// All invalid cases must fail synchronously with 400 and never run the job
	badPayloads := []string{
		"{bad json",
		`["array"]`,
		`{"unknownField":123}`,
		`{"limit":"not-an-int"}`,
		`{"limit":-5}`,
	}
	for _, payload := range badPayloads {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger/sync-job", strings.NewReader(payload)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("payload %q: got HTTP %d, want 400 (body=%s)", payload, rec.Code, rec.Body.String())
		}
	}
	if runs.Load() != 0 {
		t.Fatalf("job should not have executed on invalid params, runs=%d", runs.Load())
	}

	// Empty body -> uses Defaults cleanly
	if started, err := s.RunJob("sync-job", "cron"); err != nil || !started {
		t.Fatalf("RunJob defaults = (%v, %v)", started, err)
	}
	mu.Lock()
	if got.Season != "latest" || got.Formats != "single,double" || got.Limit != 0 || got.DryRun {
		t.Fatalf("expected defaults on empty params, got %+v", got)
	}
	mu.Unlock()

	// Partial JSON body -> overrides only specified fields, keeps remaining defaults
	req := httptest.NewRequest(http.MethodPost, "/trigger/sync-job", strings.NewReader(`{"season":"M-9","limit":5,"dryRun":true}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("trigger with JSON body = %d, want 202 (body=%s)", rec.Code, rec.Body.String())
	}

	var accepted struct {
		Accepted bool       `json:"accepted"`
		Job      string     `json:"job"`
		Params   syncParams `json:"params"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil {
		t.Fatalf("decode 202 response: %v", err)
	}
	if !accepted.Accepted || accepted.Job != "sync-job" || accepted.Params.Season != "M-9" || accepted.Params.Limit != 5 {
		t.Fatalf("unexpected 202 response: %+v", accepted)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runs.Load() >= 2 && !s.Statuses()[0].Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if got.Season != "M-9" || got.Formats != "single,double" || got.Limit != 5 || !got.DryRun {
		t.Fatalf("expected partial override onto defaults, got %+v", got)
	}
	mu.Unlock()

	// GET /status records lastRun.params as valid JSON
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
	var status struct {
		Jobs []JobStatus `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode /status: %v", err)
	}
	if status.Jobs[0].LastRun == nil || len(status.Jobs[0].LastRun.Params) == 0 {
		t.Fatalf("expected lastRun.params recorded, got %+v", status.Jobs[0].LastRun)
	}

	// Query form ?params=<json> also works
	q := url.QueryEscape(`{"formats":"double"}`)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger/sync-job?params="+q, nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("trigger with ?params= = %d, want 202 (body=%s)", rec.Code, rec.Body.String())
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runs.Load() >= 3 && !s.Statuses()[0].Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if got.Season != "latest" || got.Formats != "double" {
		t.Fatalf("expected ?params= override onto defaults, got %+v", got)
	}
	mu.Unlock()
}

func TestManualTriggerRecoversFromPanicAndUnlocksJob(t *testing.T) {
	var attempts atomic.Int32
	s, err := New(Config{Timezone: "Asia/Shanghai"}, stubPinger{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := Register(s, JobConfig[NoParams]{
		Name:     "flaky-job",
		Schedule: "0 4 * * *",
		Fn: func(ctx context.Context, _ NoParams) (any, error) {
			if attempts.Add(1) == 1 {
				panic("unexpected nil deref")
			}
			return "recovered-ok", nil
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	h := s.Handler()

	// 1st manual trigger panics in background goroutine — process must survive and release lock
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger/flaky-job", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("first POST /trigger/flaky-job = %d, want 202", rec.Code)
	}
	s.wg.Wait()

	statuses := s.Statuses()
	if len(statuses) != 1 {
		t.Fatalf("expected 1 status, got %d", len(statuses))
	}
	st := statuses[0]
	if st.Running {
		t.Fatalf("job should not remain running after panic")
	}
	if st.TotalRuns != 1 || st.LastRun == nil || st.LastRun.Success || !strings.Contains(st.LastRun.Error, "unexpected nil deref") {
		t.Fatalf("unexpected status after panic: %+v (lastRun=%+v)", st, st.LastRun)
	}

	// 2nd manual trigger must succeed cleanly (lock was properly released)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger/flaky-job", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("second POST /trigger/flaky-job = %d, want 202", rec.Code)
	}
	s.wg.Wait()

	st = s.Statuses()[0]
	if st.Running || st.TotalRuns != 2 || st.LastRun == nil || !st.LastRun.Success || st.LastRun.Result != "recovered-ok" {
		t.Fatalf("unexpected status after recovery run: %+v (lastRun=%+v)", st, st.LastRun)
	}
}

func TestManualOnlyJobAndRunJobSyncOrchestration(t *testing.T) {
	type stepParams struct {
		Tag string `json:"tag"`
	}

	s, err := New(Config{Timezone: "Asia/Shanghai"}, stubPinger{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	blockCh := make(chan struct{})
	startedCh := make(chan struct{})
	if err := Register(s, JobConfig[stepParams]{
		Name:     "ability-sync",
		Schedule: "", // manual / pipeline-only job
		Defaults: func() stepParams { return stepParams{Tag: "default"} },
		Fn: func(ctx context.Context, p stepParams) (any, error) {
			if p.Tag == "block" {
				close(startedCh)
				select {
				case <-blockCh:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			if p.Tag == "fail" {
				return map[string]any{"partial": 1}, errors.New("upstream error")
			}
			return map[string]any{"tag": p.Tag, "trigger": TriggerFromContext(ctx)}, nil
		},
	}); err != nil {
		t.Fatalf("Register manual-only job: %v", err)
	}

	s.Start()
	defer s.Stop()

	// Manual-only job appears in /status with empty Schedule and nil NextRun.
	statuses := s.Statuses()
	if len(statuses) != 1 || statuses[0].Schedule != "" || statuses[0].NextRun != nil {
		t.Fatalf("unexpected manual-only job status: %+v", statuses)
	}

	// Synchronous orchestration call returns completed RunRecord and updates /status.
	rec, ran, err := s.RunJobSync(context.Background(), "ability-sync", "pipeline", `{"tag":"champ"}`)
	if err != nil || !ran || rec == nil || !rec.Success {
		t.Fatalf("RunJobSync ok = (%+v, %v, %v)", rec, ran, err)
	}
	resMap, ok := rec.Result.(map[string]any)
	if !ok || resMap["tag"] != "champ" || resMap["trigger"] != "pipeline" {
		t.Fatalf("unexpected RunJobSync result: %+v", rec.Result)
	}

	// Error run still returns non-nil RunRecord with Success=false and original error.
	errRec, ran, err := s.RunJobSync(context.Background(), "ability-sync", "pipeline", `{"tag":"fail"}`)
	if err == nil || !ran || errRec == nil || errRec.Success {
		t.Fatalf("expected error + non-nil failed RunRecord, got (%+v, %v, %v)", errRec, ran, err)
	}

	// Single-flight contention returns (nil, false, nil) while job is running; caller ctx cancel unblocks it.
	cancelCtx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan error, 1)
	go func() {
		_, _, runErr := s.RunJobSync(cancelCtx, "ability-sync", "pipeline", `{"tag":"block"}`)
		doneCh <- runErr
	}()
	<-startedCh

	dupRec, dupRan, dupErr := s.RunJobSync(context.Background(), "ability-sync", "pipeline", `{"tag":"other"}`)
	if dupErr != nil || dupRan || dupRec != nil {
		t.Fatalf("expected single-flight skip (nil, false, nil), got (%+v, %v, %v)", dupRec, dupRan, dupErr)
	}

	cancel()
	if gotErr := <-doneCh; !errors.Is(gotErr, context.Canceled) {
		t.Fatalf("expected context.Canceled from cancelled RunJobSync, got %v", gotErr)
	}
}

func TestTriggerRejectionLogging(t *testing.T) {
	var buf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(origOut)

	s, err := New(Config{
		ServiceName:  "test-worker",
		Timezone:     "Asia/Shanghai",
		TriggerToken: "super-secret-token",
	}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	type strictParams struct {
		Count int `json:"count"`
	}
	if err := Register(s, JobConfig[strictParams]{
		Name:     "sample-job",
		Defaults: func() strictParams { return strictParams{Count: 1} },
		Fn:       func(context.Context, strictParams) (any, error) { return nil, nil },
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	h := s.Handler()

	// 1. 401 unauthorized must log rejection without leaking the attempted token.
	buf.Reset()
	req401 := httptest.NewRequest(http.MethodPost, "/trigger/sample-job", nil)
	req401.Header.Set("Authorization", "Bearer wrong-token-value")
	rec401 := httptest.NewRecorder()
	h.ServeHTTP(rec401, req401)
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec401.Code)
	}
	got401 := buf.String()
	if !strings.Contains(got401, "[WORKER] Trigger rejected (status=401") {
		t.Fatalf("expected 401 rejection log, got: %q", got401)
	}
	if strings.Contains(got401, "wrong-token-value") || strings.Contains(got401, "super-secret-token") {
		t.Fatalf("trigger rejection log leaked token: %q", got401)
	}

	// 2. 404 unknown job logs rejection.
	buf.Reset()
	req404 := httptest.NewRequest(http.MethodPost, "/trigger/no-such-job", nil)
	req404.Header.Set("Authorization", "Bearer super-secret-token")
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec404.Code)
	}
	if got := buf.String(); !strings.Contains(got, `[WORKER] Trigger rejected (status=404, job="no-such-job"): unknown job`) {
		t.Fatalf("expected 404 rejection log, got: %q", got)
	}

	// 3. 400 invalid JSON params logs rejection.
	buf.Reset()
	req400 := httptest.NewRequest(http.MethodPost, "/trigger/sample-job", strings.NewReader(`{"unknown":1}`))
	req400.Header.Set("Authorization", "Bearer super-secret-token")
	req400.Header.Set("Content-Type", "application/json")
	rec400 := httptest.NewRecorder()
	h.ServeHTTP(rec400, req400)
	if rec400.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec400.Code)
	}
	if got := buf.String(); !strings.Contains(got, `[WORKER] Trigger rejected (status=400, job="sample-job"):`) {
		t.Fatalf("expected 400 rejection log, got: %q", got)
	}
}

func TestRegisterDefaultsDeepCloneIsolation(t *testing.T) {
	s, err := New(Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	type nestedParams struct {
		Generations  []int               `json:"generations,omitempty"`
		AutoBackfill *bool               `json:"autoBackfill,omitempty"`
		Tags         map[string][]string `json:"tags,omitempty"`
		CreatedAt    time.Time           `json:"-"`
	}

	trueVal := true
	fixedTime := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	defaults := nestedParams{
		Generations:  []int{99},
		AutoBackfill: &trueVal,
		Tags:         map[string][]string{"k": {"a"}},
		CreatedAt:    fixedTime,
	}

	var mu sync.Mutex
	var got nestedParams
	if err := Register(s, JobConfig[nestedParams]{
		Name:     "iso-job",
		Defaults: func() nestedParams { return defaults }, // intentionally shallow-copy closure
		Validate: func(p nestedParams) error {
			for _, g := range p.Generations {
				if g <= 0 {
					return errors.New("generations must contain positive integers")
				}
			}
			return nil
		},
		Fn: func(_ context.Context, p nestedParams) (any, error) {
			mu.Lock()
			got = nestedParams{
				Generations: append([]int(nil), p.Generations...),
				Tags:        map[string][]string{"k": append([]string(nil), p.Tags["k"]...)},
				CreatedAt:   p.CreatedAt,
			}
			if p.AutoBackfill != nil {
				v := *p.AutoBackfill
				got.AutoBackfill = &v
			}
			mu.Unlock()

			// Intentionally mutate received params inside Fn to ensure defaults remain isolated.
			if len(p.Generations) > 0 {
				p.Generations[0] = 777
			}
			if p.AutoBackfill != nil {
				*p.AutoBackfill = false
			}
			if len(p.Tags["k"]) > 0 {
				p.Tags["k"][0] = "mutated"
			}
			return nil, nil
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	h := s.Handler()

	// 1. Invalid HTTP trigger must be rejected with 400 and must NOT corrupt captured defaults.
	reqBad := httptest.NewRequest(http.MethodPost, "/trigger/iso-job", strings.NewReader(`{"generations":[0],"autoBackfill":false}`))
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid generations, got %d (%s)", recBad.Code, recBad.Body.String())
	}

	// 2. Valid override with same-length slice and pointer flip must NOT mutate defaults.
	started, err := s.RunJobWithParams("iso-job", "manual", `{"generations":[10],"autoBackfill":false,"tags":{"k":["b"]}}`)
	if err != nil || !started {
		t.Fatalf("RunJobWithParams override = (%v, %v)", started, err)
	}
	if len(got.Generations) != 1 || got.Generations[0] != 10 {
		t.Fatalf("expected override generations [10], got %v", got.Generations)
	}
	if got.AutoBackfill == nil || *got.AutoBackfill {
		t.Fatalf("expected override autoBackfill=false, got %v", got.AutoBackfill)
	}
	if len(got.Tags["k"]) != 1 || got.Tags["k"][0] != "b" {
		t.Fatalf("expected override tags [b], got %v", got.Tags)
	}

	// 3. Subsequent default trigger ({}) must still see pristine defaults and unexported time.Time fields.
	started, err = s.RunJobWithParams("iso-job", "manual", `{}`)
	if err != nil || !started {
		t.Fatalf("RunJobWithParams default = (%v, %v)", started, err)
	}
	if len(got.Generations) != 1 || got.Generations[0] != 99 {
		t.Fatalf("default generations corrupted: got %v, want [99]", got.Generations)
	}
	if got.AutoBackfill == nil || !*got.AutoBackfill {
		t.Fatalf("default autoBackfill corrupted: got %v, want true", got.AutoBackfill)
	}
	if len(got.Tags["k"]) != 1 || got.Tags["k"][0] != "a" {
		t.Fatalf("default tags corrupted: got %v, want [a]", got.Tags)
	}
	if !got.CreatedAt.Equal(fixedTime) {
		t.Fatalf("unexported time.Time field lost: got %v, want %v", got.CreatedAt, fixedTime)
	}

	// 4. Captured defaults itself must remain untouched.
	if defaults.Generations[0] != 99 || !*defaults.AutoBackfill || defaults.Tags["k"][0] != "a" {
		t.Fatalf("captured defaults mutated in-place: %+v (autoBackfill=%v)", defaults, *defaults.AutoBackfill)
	}
}

func TestRegisterDefaultsConcurrentTriggerRace(t *testing.T) {
	s, err := New(Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	type raceParams struct {
		Generations  []int `json:"generations,omitempty"`
		AutoBackfill *bool `json:"autoBackfill,omitempty"`
	}

	trueVal := true
	defaults := raceParams{
		Generations:  []int{99},
		AutoBackfill: &trueVal,
	}

	startedCh := make(chan struct{})
	releaseCh := make(chan struct{})
	var firstRun atomic.Bool
	var fnErrCh = make(chan error, 1)

	if err := Register(s, JobConfig[raceParams]{
		Name:     "race-job",
		Defaults: func() raceParams { return defaults },
		Validate: func(p raceParams) error {
			for _, g := range p.Generations {
				if g <= 0 {
					return errors.New("invalid generation")
				}
			}
			return nil
		},
		Fn: func(_ context.Context, p raceParams) (any, error) {
			if firstRun.CompareAndSwap(false, true) {
				close(startedCh)
				// Continuously read slice and pointer fields while concurrent HTTP triggers
				// hit prepareJobParams outside the single-flight lock.
				for {
					select {
					case <-releaseCh:
						return nil, nil
					default:
						if len(p.Generations) != 1 || p.Generations[0] != 99 {
							fnErrCh <- errors.New("concurrently mutated Generations observed in running job")
							return nil, nil
						}
						if p.AutoBackfill == nil || !*p.AutoBackfill {
							fnErrCh <- errors.New("concurrently mutated AutoBackfill observed in running job")
							return nil, nil
						}
						time.Sleep(time.Millisecond)
					}
				}
			}
			if len(p.Generations) != 1 || p.Generations[0] != 99 || p.AutoBackfill == nil || !*p.AutoBackfill {
				return nil, errors.New("post-race defaults corrupted")
			}
			return nil, nil
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	runDone := make(chan error, 1)
	go func() {
		_, runErr := s.RunJob("race-job", "cron")
		runDone <- runErr
	}()
	<-startedCh

	h := s.Handler()
	payloads := []struct {
		body       string
		wantStatus int
	}{
		{`{"generations":[0],"autoBackfill":false}`, http.StatusBadRequest},
		{`{"generations":[10],"autoBackfill":false}`, http.StatusConflict},
		{`{}`, http.StatusConflict},
	}

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		tc := payloads[i%len(payloads)]
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 15; j++ {
				req := httptest.NewRequest(http.MethodPost, "/trigger/race-job", strings.NewReader(tc.body))
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != tc.wantStatus {
					t.Errorf("body=%s: expected %d, got %d (%s)", tc.body, tc.wantStatus, rec.Code, rec.Body.String())
					return
				}
			}
		}()
	}
	wg.Wait()
	close(releaseCh)

	if err := <-runDone; err != nil {
		t.Fatalf("initial RunJob error: %v", err)
	}
	select {
	case err := <-fnErrCh:
		t.Fatal(err)
	default:
	}

	// Final default run must still succeed with uncorrupted defaults.
	rec, ran, err := s.RunJobSync(context.Background(), "race-job", "manual", `{}`)
	if err != nil || !ran || rec == nil || !rec.Success {
		t.Fatalf("post-race RunJobSync failed: rec=%+v ran=%v err=%v", rec, ran, err)
	}
}

func TestWhitespaceOnlyRawParamsDoesNotBreakStatusJSON(t *testing.T) {
	s, err := New(Config{Timezone: "Asia/Shanghai"}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	type sampleParams struct {
		DryRun bool `json:"dryRun"`
	}
	if err := Register(s, JobConfig[sampleParams]{
		Name:     "ws-job",
		Defaults: func() sampleParams { return sampleParams{DryRun: true} },
		Fn: func(_ context.Context, p sampleParams) (any, error) {
			return map[string]any{"dryRun": p.DryRun}, nil
		},
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if ran, err := s.RunJobWithParams("ws-job", "manual", "   \t\n  "); err != nil || !ran {
		t.Fatalf("RunJobWithParams(whitespace) = (%v, %v), want (true, nil)", ran, err)
	}
	rec, ran, err := s.RunJobSync(context.Background(), "ws-job", "manual", "   ")
	if err != nil || !ran || rec == nil || !rec.Success {
		t.Fatalf("RunJobSync(whitespace) = (%+v, %v, %v), want success", rec, ran, err)
	}
	if len(rec.Params) != 0 {
		t.Fatalf("expected whitespace-only rawParams to be normalized to empty, got %q", string(rec.Params))
	}

	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("/status code = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("/status returned invalid JSON: %v; body=%s", err, rr.Body.String())
	}
}
