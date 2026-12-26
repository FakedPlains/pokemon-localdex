package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/service"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	target := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if target == "" {
		target = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if target == "" {
		t.Skip("set TEST_DATABASE_URL or DATABASE_URL to run PostgreSQL API integration tests")
	}
	st, err := store.Open(target)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return NewServer(service.New(st), Config{}).Handler()
}

func TestAPIRoutesParity(t *testing.T) {
	h := newTestServer(t)

	getChecks := []string{
		"/health",
		"/api/health",
		"/pokemon?limit=5&offset=0",
		"/api/pokemon?view=table&sort=speed&order=desc&limit=5",
		"/api/pokemon/cards?limit=10&offset=0",
		"/api/pokemon/cards/25/position",
		"/api/pokemon/table?sort=speed&order=desc&limit=5",
		"/api/pokemon/25",
		"/api/pokemon/25/summary",
		"/api/pokemon/25/evolution",
		"/api/pokemon/25/learnset/meta",
		"/api/pokemon/25/learnset?generation=9&limit=10",
		"/api/champions/seasons",
		"/api/moves?limit=5&type=%E7%94%B5",
		"/api/moves/%E5%8D%81%E4%B8%87%E4%BC%8F%E7%89%B9",
		"/api/moves/1/position",
		"/api/moves/1/pokemon?limit=5",
		"/api/abilities?limit=5",
		"/api/abilities/%E9%9D%99%E7%94%B5",
		"/api/abilities/1/position",
		"/api/abilities/1/pokemon?limit=5",
		"/api/items?limit=5",
		"/api/items/%E6%B0%94%E5%8A%BF%E6%8A%AB%E5%B8%A6",
		"/api/items/1/position",
		"/api/field-effects",
		"/api/search?q=%E7%9A%AE%E5%8D%A1&limit=5",
	}

	for _, url := range getChecks {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s => %d: %s", url, rec.Code, rec.Body.String())
		}
		var obj map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &obj); err != nil {
			t.Fatalf("GET %s invalid JSON: %v", url, err)
		}
	}

	// Verify pokemon usage route (200 if ranked, 404 JSON if unranked)
	reqUsage := httptest.NewRequest(http.MethodGet, "/api/pokemon/25/usage?seasonId=1", nil)
	recUsage := httptest.NewRecorder()
	h.ServeHTTP(recUsage, reqUsage)
	if recUsage.Code != http.StatusOK && recUsage.Code != http.StatusNotFound {
		t.Fatalf("GET /api/pokemon/25/usage?seasonId=1 => %d: %s", recUsage.Code, recUsage.Body.String())
	}

	// Verify 404 JSON response for unknown /api/* route
	req404 := httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /api/does-not-exist => %d, want 404", rec404.Code)
	}

	// Verify CORS preflight
	reqCORS := httptest.NewRequest(http.MethodOptions, "/api/pokemon", nil)
	reqCORS.Header.Set("Origin", "http://localhost:5173")
	reqCORS.Header.Set("Access-Control-Request-Method", "GET")
	recCORS := httptest.NewRecorder()
	h.ServeHTTP(recCORS, reqCORS)
	if recCORS.Code != http.StatusNoContent && recCORS.Code != http.StatusOK {
		t.Fatalf("OPTIONS /api/pokemon => %d", recCORS.Code)
	}
	if recCORS.Header().Get("Access-Control-Allow-Origin") == "" {
		t.Fatalf("missing Access-Control-Allow-Origin header")
	}

	// POST /api/battle/damage
	dmgBody := []byte(`{
		"generation": 9,
		"attacker": {"pokemonId": 25, "name": "皮卡丘", "level": 50},
		"defender": {"pokemonId": 6, "name": "喷火龙", "level": 50},
		"move": {"name": "十万伏特"}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/battle/damage", bytes.NewReader(dmgBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/battle/damage => %d: %s", rec.Code, rec.Body.String())
	}
	var dmgResp struct {
		Data struct {
			Min int `json:"min"`
			Max int `json:"max"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dmgResp); err != nil || dmgResp.Data.Min <= 0 {
		t.Fatalf("unexpected damage response: %s", rec.Body.String())
	}

	// POST /api/resolve-names
	resolveBody := []byte(`{
		"pokemon": [{"query": "Pikachu"}],
		"moves": [{"query": "Thunderbolt"}],
		"abilities": [{"query": "Static"}],
		"items": [{"query": "Focus Sash"}]
	}`)
	reqRes := httptest.NewRequest(http.MethodPost, "/api/resolve-names", bytes.NewReader(resolveBody))
	reqRes.Header.Set("Content-Type", "application/json")
	recRes := httptest.NewRecorder()
	h.ServeHTTP(recRes, reqRes)
	if recRes.Code != http.StatusOK {
		t.Fatalf("POST /api/resolve-names => %d: %s", recRes.Code, recRes.Body.String())
	}

	// GET /api/champions/seasons/1/rules
	reqRules := httptest.NewRequest(http.MethodGet, "/api/champions/seasons/1/rules", nil)
	recRules := httptest.NewRecorder()
	h.ServeHTTP(recRules, reqRules)
	if recRules.Code != http.StatusOK && recRules.Code != http.StatusNotFound {
		t.Fatalf("GET /api/champions/seasons/1/rules => %d: %s", recRules.Code, recRules.Body.String())
	}

	// Verify pure API mode: root / unknown non-API route returns JSON 404 (no SPA fallback)
	reqRoot := httptest.NewRequest(http.MethodGet, "/", nil)
	recRoot := httptest.NewRecorder()
	h.ServeHTTP(recRoot, reqRoot)
	if recRoot.Code != http.StatusNotFound {
		t.Fatalf("GET / => %d, want 404", recRoot.Code)
	}
	var errObj map[string]string
	if err := json.Unmarshal(recRoot.Body.Bytes(), &errObj); err != nil || errObj["error"] == "" {
		t.Fatalf("GET / expected JSON error payload, got: %s", recRoot.Body.String())
	}
}

func TestCORSAllowedOrigins(t *testing.T) {
	srv := NewServer(nil, Config{
		AllowedOrigins: []string{"https://dex.example.com/", " http://localhost:5173 "},
	})
	h := srv.Handler()

	// Allowed origin gets CORS header
	reqAllowed := httptest.NewRequest(http.MethodOptions, "/api/health", nil)
	reqAllowed.Header.Set("Origin", "https://dex.example.com")
	reqAllowed.Header.Set("Access-Control-Request-Method", "GET")
	recAllowed := httptest.NewRecorder()
	h.ServeHTTP(recAllowed, reqAllowed)
	if got := recAllowed.Header().Get("Access-Control-Allow-Origin"); got != "https://dex.example.com" {
		t.Fatalf("allowed origin header = %q, want %q", got, "https://dex.example.com")
	}

	// Disallowed origin does not get CORS allow-origin header
	reqDenied := httptest.NewRequest(http.MethodOptions, "/api/health", nil)
	reqDenied.Header.Set("Origin", "https://evil.example.com")
	reqDenied.Header.Set("Access-Control-Request-Method", "GET")
	recDenied := httptest.NewRecorder()
	h.ServeHTTP(recDenied, reqDenied)
	if got := recDenied.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("disallowed origin header = %q, want empty", got)
	}
}

func TestBattleDamageValidationRejectsMissingMove(t *testing.T) {
	srv := NewServer(nil, Config{})
	h := srv.Handler()

	body := []byte(`{
		"generation": 9,
		"attacker": {"pokemonId": 25, "name": "皮卡丘"},
		"defender": {"pokemonId": 6, "name": "喷火龙"},
		"move": {}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/battle/damage", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/battle/damage empty move => %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
}
