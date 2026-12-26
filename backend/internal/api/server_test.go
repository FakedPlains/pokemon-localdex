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

	// Verify pokemon usage route (ARCH-08: HTTP 200, code=0, data=object|null)
	reqUsage := httptest.NewRequest(http.MethodGet, "/api/pokemon/25/usage?seasonId=1", nil)
	recUsage := httptest.NewRecorder()
	h.ServeHTTP(recUsage, reqUsage)
	if recUsage.Code != http.StatusOK {
		t.Fatalf("GET /api/pokemon/25/usage?seasonId=1 => %d: %s", recUsage.Code, recUsage.Body.String())
	}

	// Verify unknown /api/* route returns HTTP 200 with code=40400 (ARCH-08)
	req404 := httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusOK {
		t.Fatalf("GET /api/does-not-exist => %d, want 200", rec404.Code)
	}
	var env404 Envelope
	if err := json.Unmarshal(rec404.Body.Bytes(), &env404); err != nil || env404.Code != CodeNotFound {
		t.Fatalf("GET /api/does-not-exist want code=%d, got: %s", CodeNotFound, rec404.Body.String())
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

	// GET /api/champions/seasons/1/rules (ARCH-08: HTTP 200 with code=0)
	reqRules := httptest.NewRequest(http.MethodGet, "/api/champions/seasons/1/rules", nil)
	recRules := httptest.NewRecorder()
	h.ServeHTTP(recRules, reqRules)
	if recRules.Code != http.StatusOK {
		t.Fatalf("GET /api/champions/seasons/1/rules => %d: %s", recRules.Code, recRules.Body.String())
	}

	// Verify pure API mode: root / unknown non-API route returns HTTP 200 with code=40400 (ARCH-08)
	reqRoot := httptest.NewRequest(http.MethodGet, "/", nil)
	recRoot := httptest.NewRecorder()
	h.ServeHTTP(recRoot, reqRoot)
	if recRoot.Code != http.StatusOK {
		t.Fatalf("GET / => %d, want 200", recRoot.Code)
	}
	var rootEnv Envelope
	if err := json.Unmarshal(recRoot.Body.Bytes(), &rootEnv); err != nil || rootEnv.Code != CodeNotFound || rootEnv.Msg == "" {
		t.Fatalf("GET / expected ARCH-08 40400 envelope, got: %s", recRoot.Body.String())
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

func assertEnvelopeCode(t *testing.T, rec *httptest.ResponseRecorder, wantCode int) Envelope {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("invalid envelope JSON: %v (body=%s)", err, rec.Body.String())
	}
	if env.Code != wantCode {
		t.Fatalf("envelope code = %d, want %d (body=%s)", env.Code, wantCode, rec.Body.String())
	}
	return env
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
	assertEnvelopeCode(t, rec, CodeInvalidParam)
}

func TestBattleDamageBatchValidationAndLimits(t *testing.T) {
	srv := NewServer(nil, Config{})
	h := srv.Handler()

	// Unknown route -> HTTP 200 + CodeNotFound
	req404 := httptest.NewRequest(http.MethodGet, "/api/unknown-route", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	assertEnvelopeCode(t, rec404, CodeNotFound)

	// Empty items -> HTTP 200 + CodeInvalidParam
	reqEmpty := httptest.NewRequest(http.MethodPost, "/api/battle/damage/batch", bytes.NewReader([]byte(`{"items":[]}`)))
	reqEmpty.Header.Set("Content-Type", "application/json")
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, reqEmpty)
	assertEnvelopeCode(t, recEmpty, CodeInvalidParam)

	// Exceeding MaxBattleBatchSize -> HTTP 200 + CodeInvalidParam
	items := make([]map[string]any, service.MaxBattleBatchSize+1)
	for i := range items {
		items[i] = map[string]any{"generation": 9}
	}
	raw, _ := json.Marshal(map[string]any{"items": items})
	reqTooMany := httptest.NewRequest(http.MethodPost, "/api/battle/damage/batch", bytes.NewReader(raw))
	reqTooMany.Header.Set("Content-Type", "application/json")
	recTooMany := httptest.NewRecorder()
	h.ServeHTTP(recTooMany, reqTooMany)
	assertEnvelopeCode(t, recTooMany, CodeInvalidParam)

	// ResolveNames array exceeding maxResolveArrayItems -> HTTP 200 + CodeInvalidParam
	tooManyMoves := make([]map[string]any, maxResolveArrayItems+1)
	for i := range tooManyMoves {
		tooManyMoves[i] = map[string]any{"query": "Thunderbolt"}
	}
	resolveRaw, _ := json.Marshal(map[string]any{"moves": tooManyMoves})
	reqResolve := httptest.NewRequest(http.MethodPost, "/api/resolve-names", bytes.NewReader(resolveRaw))
	reqResolve.Header.Set("Content-Type", "application/json")
	recResolve := httptest.NewRecorder()
	h.ServeHTTP(recResolve, reqResolve)
	assertEnvelopeCode(t, recResolve, CodeInvalidParam)

	// Oversized body (>2 MiB) -> HTTP 200 + CodePayloadTooLarge
	huge := append(append([]byte(`{"items":[{"name":"`), bytes.Repeat([]byte("a"), maxJSONRequestBodyBytes+1024)...), []byte(`"}]}`)...)
	reqHuge := httptest.NewRequest(http.MethodPost, "/api/battle/damage/batch", bytes.NewReader(huge))
	reqHuge.Header.Set("Content-Type", "application/json")
	recHuge := httptest.NewRecorder()
	h.ServeHTTP(recHuge, reqHuge)
	assertEnvelopeCode(t, recHuge, CodePayloadTooLarge)

	reqHugeChunked := httptest.NewRequest(http.MethodPost, "/api/battle/damage/batch", bytes.NewReader(huge))
	reqHugeChunked.ContentLength = -1
	reqHugeChunked.Header.Set("Content-Type", "application/json")
	recHugeChunked := httptest.NewRecorder()
	h.ServeHTTP(recHugeChunked, reqHugeChunked)
	assertEnvelopeCode(t, recHugeChunked, CodePayloadTooLarge)

	// clampListLimit & clampOffset behavior
	if got := clampListLimit(nil); got != nil {
		t.Fatalf("clampListLimit(nil) = %v, want nil", got)
	}
	high := 9999
	if got := clampListLimit(&high); got == nil || *got != maxListLimit {
		t.Fatalf("clampListLimit(9999) = %v, want %d", got, maxListLimit)
	}
	neg := -5
	if got := clampListLimit(&neg); got == nil || *got != 1 {
		t.Fatalf("clampListLimit(-5) = %v, want 1", got)
	}
	if got := clampOffset(-10); got != 0 {
		t.Fatalf("clampOffset(-10) = %d, want 0", got)
	}
}

func TestPokemonListQuerySortAndOrder(t *testing.T) {
	cases := []struct {
		name      string
		query     pokemonListQuery
		wantSort  string
		wantOrder string
	}{
		{name: "default dex asc", query: pokemonListQuery{}, wantSort: "dex", wantOrder: "asc"},
		{name: "dex desc", query: pokemonListQuery{Sort: "dex", Order: "desc"}, wantSort: "dex", wantOrder: "desc"},
		{name: "usage default asc", query: pokemonListQuery{Sort: "usage"}, wantSort: "usage", wantOrder: "asc"},
		{name: "usage desc", query: pokemonListQuery{Sort: "usage", Order: "desc"}, wantSort: "usage", wantOrder: "desc"},
		{name: "speed default desc", query: pokemonListQuery{Sort: "speed"}, wantSort: "speed", wantOrder: "desc"},
		{name: "speed asc", query: pokemonListQuery{Sort: "speed", Order: "asc"}, wantSort: "speed", wantOrder: "asc"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.query.toFilters()
			if f.Sort != tc.wantSort || f.Order != tc.wantOrder {
				t.Fatalf("toFilters() = (sort=%q, order=%q), want (%q, %q)", f.Sort, f.Order, tc.wantSort, tc.wantOrder)
			}
		})
	}

	// Removed /api/search endpoint should return CodeNotFound (40400).
	srv := NewServer(nil, Config{})
	reqSearch := httptest.NewRequest(http.MethodGet, "/api/search?q=pikachu", nil)
	recSearch := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recSearch, reqSearch)
	assertEnvelopeCode(t, recSearch, CodeNotFound)
}
