package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClampDefaultListLimitAndLearnsetLimit(t *testing.T) {
	if got := clampDefaultListLimit(nil); got == nil || *got != defaultListLimit {
		t.Fatalf("clampDefaultListLimit(nil) = %v, want %d", got, defaultListLimit)
	}
	high := 999
	if got := clampDefaultListLimit(&high); got == nil || *got != maxListLimit {
		t.Fatalf("clampDefaultListLimit(999) = %v, want %d", got, maxListLimit)
	}
	zero := 0
	if got := clampDefaultListLimit(&zero); got == nil || *got != 1 {
		t.Fatalf("clampDefaultListLimit(0) = %v, want 1", got)
	}

	if got := clampLearnsetLimit(nil); got != nil {
		t.Fatalf("clampLearnsetLimit(nil) = %v, want nil", got)
	}
	tooLarge := 9999
	if got := clampLearnsetLimit(&tooLarge); got == nil || *got != maxLearnsetLimit {
		t.Fatalf("clampLearnsetLimit(9999) = %v, want %d", got, maxLearnsetLimit)
	}
}

func TestHandlers_StrictQueryValidationBeforeServiceCall(t *testing.T) {
	// Passing nil service guarantees every invalid request below is rejected at the
	// Handler boundary without touching service/store.
	h := NewServer(nil, Config{}).Handler()
	longQ := strings.Repeat("皮", maxQueryTextRunes+1)
	longCategory := strings.Repeat("道", maxCategoryTextRunes+1)

	invalidURLs := []string{
		// Pokemon detail / summary / position
		"/api/pokemon/25?seasonId=0",
		"/api/pokemon/25?seasonId=abc",
		"/api/pokemon/25/summary?seasonId=-3",
		"/api/pokemon/cards/25/position?formId=0",
		"/api/pokemon/cards/25/position?formId=bad",
		"/api/pokemon?type=未知属性",
		// Learnset
		"/api/pokemon/25/learnset?generation=0",
		"/api/pokemon/25/learnset?generation=abc",
		"/api/pokemon/25/learnset?formId=0",
		"/api/pokemon/25/learnset?method=hacked",
		"/api/pokemon/25/learnset?search=" + longQ,
		"/api/pokemon/25/learnset?limit=abc",
		"/api/pokemon/25/learnset?offset=xyz",
		// Usage (must reject before GetPokemonIdentity)
		"/api/pokemon/25/usage",
		"/api/pokemon/25/usage?seasonId=0",
		"/api/pokemon/25/usage?seasonId=abc",
		"/api/pokemon/25/usage?seasonId=1&format=vgc",
		"/api/pokemon/25/usage?seasonId=1&formId=-1",
		// Usage history days cap
		"/api/pokemon/25/usage/history?seasonId=1&days=366",
		"/api/pokemon/25/usage/history?scope=all&days=1096",
		// Moves
		"/api/moves?q=" + longQ,
		"/api/moves?type=invalid",
		"/api/moves?category=invalid",
		"/api/moves?generation=0",
		"/api/moves?limit=abc",
		"/api/moves?offset=xyz",
		"/api/moves/1/position?type=invalid",
		"/api/moves/1/pokemon?limit=abc",
		// Abilities
		"/api/abilities?q=" + longQ,
		"/api/abilities?generation=50",
		"/api/abilities?limit=abc",
		"/api/abilities/1/position?generation=bad",
		"/api/abilities/1/pokemon?offset=bad",
		// Items
		"/api/items?q=" + longQ,
		"/api/items?category=" + longCategory,
		"/api/items?limit=abc",
		"/api/items/1/position?q=" + longQ,
		// Field effects
		"/api/field-effects?kind=0",
		"/api/field-effects?kind=6",
		"/api/field-effects?kind=abc",
		"/api/field-effects?q=" + longQ,
	}

	for _, u := range invalidURLs {
		req := httptest.NewRequest(http.MethodGet, u, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s => HTTP %d, want 200", u, rec.Code)
		}
		var env Envelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("GET %s invalid JSON: %v", u, err)
		}
		if env.Code != CodeInvalidParam {
			t.Fatalf("GET %s code=%d, want %d (msg=%q)", u, env.Code, CodeInvalidParam, env.Msg)
		}
	}
}

func TestBattleEndpoints_PerIPRateLimit(t *testing.T) {
	// rate=1 => burst=2: first 2 requests pass rate limiter (hit param validation),
	// 3rd request from the same IP is rejected with CodeTooManyRequests (42900).
	h := NewServer(nil, Config{
		BattleDamageRateLimit: 1,
		BattleQuickRateLimit:  1,
	}).Handler()

	endpoints := []string{
		"/api/battle/damage",
		"/api/battle/damage/quick",
	}

	for _, ep := range endpoints {
		t.Run(ep, func(t *testing.T) {
			for i := 0; i < 2; i++ {
				req := httptest.NewRequest(http.MethodPost, ep, bytes.NewReader([]byte(`{}`)))
				req.RemoteAddr = "198.51.100.10:12345"
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)

				var env Envelope
				if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
					t.Fatalf("req #%d invalid JSON: %v", i+1, err)
				}
				if env.Code != CodeInvalidParam {
					t.Fatalf("req #%d code=%d, want %d (should pass rate limiter into validation)", i+1, env.Code, CodeInvalidParam)
				}
			}

			req := httptest.NewRequest(http.MethodPost, ep, bytes.NewReader([]byte(`{}`)))
			req.RemoteAddr = "198.51.100.10:12346"
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("rate-limited request => HTTP %d, want 200", rec.Code)
			}
			var env Envelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("rate-limited request invalid JSON: %v", err)
			}
			if env.Code != CodeTooManyRequests {
				t.Fatalf("rate-limited request code=%d, want %d (msg=%q)", env.Code, CodeTooManyRequests, env.Msg)
			}
		})
	}
}
