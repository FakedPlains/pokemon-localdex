package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseUsageFormats(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{"single", "double"}},
		{"all", []string{"single", "double"}},
		{"single", []string{"single"}},
		{"double, single, double", []string{"double", "single"}},
		{"tournament", []string{"tournament"}},
		{"bogus", nil},
	}
	for _, tc := range cases {
		got := parseUsageFormats(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("parseUsageFormats(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("parseUsageFormats(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestCrawlerDaemonHTTPAndSingleFlight(t *testing.T) {
	app := &appContext{}
	d, err := newCrawlerDaemon(app, daemonConfig{
		Schedule:     "0 4 * * *",
		Timezone:     "Asia/Shanghai",
		Season:       "latest",
		Formats:      "single,double",
		IntervalSec:  1.0,
		RefreshRaw:   true,
		TriggerToken: "secret-token",
	})
	if err != nil {
		t.Fatalf("newCrawlerDaemon: %v", err)
	}

	startedCh := make(chan struct{}, 1)
	releaseCh := make(chan struct{})
	d.runFn = func(ctx context.Context) (*usageRunSummary, error) {
		startedCh <- struct{}{}
		<-releaseCh
		return &usageRunSummary{
			SeasonID:   9,
			SeasonCode: "M-9",
			Formats:    []string{"single", "double"},
			Results: []usageFormatStat{
				{Format: "single", PokemonCount: 50, DetailOK: 50},
				{Format: "double", PokemonCount: 50, DetailOK: 50},
			},
		}, nil
	}

	d.cron.Start()
	defer d.cron.Stop()

	h := d.Handler()

	// 1. /healthz returns 200 JSON with nextRun
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz => %d: %s", rec.Code, rec.Body.String())
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil || health["ok"] != true {
		t.Fatalf("unexpected health response: %s", rec.Body.String())
	}

	// 2. POST /trigger without token => 401
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/trigger", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("POST /trigger without token => %d, want 401", rec.Code)
	}

	// 3. POST /trigger with valid token => 202 Accepted
	req := httptest.NewRequest(http.MethodPost, "/trigger", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /trigger with token => %d: %s", rec.Code, rec.Body.String())
	}

	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for triggered crawl cycle to start")
	}

	// 4. Concurrent POST /trigger while running => 409 Conflict
	req2 := httptest.NewRequest(http.MethodPost, "/trigger", nil)
	req2.Header.Set("X-Trigger-Token", "secret-token")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("concurrent POST /trigger => %d, want 409", rec2.Code)
	}

	// Allow run to finish and verify /status records lastRun
	close(releaseCh)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		recSt := httptest.NewRecorder()
		h.ServeHTTP(recSt, httptest.NewRequest(http.MethodGet, "/status", nil))
		var st struct {
			Running   bool             `json:"running"`
			TotalRuns int              `json:"totalRuns"`
			LastRun   *daemonRunRecord `json:"lastRun"`
		}
		if err := json.Unmarshal(recSt.Body.Bytes(), &st); err == nil && !st.Running && st.TotalRuns == 1 {
			if st.LastRun == nil || !st.LastRun.Success || st.LastRun.Season != "M-9" || len(st.LastRun.Results) != 2 {
				t.Fatalf("unexpected lastRun: %+v", st.LastRun)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for /status to report completed run")
}
