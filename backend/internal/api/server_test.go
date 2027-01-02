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

	// POST /api/battle/damage (ID-only contract)
	dmgBody := []byte(`{
		"generation": 9,
		"attacker": {"pokemonId": 25, "level": 50, "natureId": 11},
		"defender": {"pokemonId": 6, "level": 50, "natureId": 13},
		"move": {"id": 85}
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

func TestBattleDamageValidationRejectsInvalidIDsAndFields(t *testing.T) {
	srv := NewServer(nil, Config{BattleDamageRateLimit: -1})
	h := srv.Handler()

	cases := []struct {
		name string
		body string
	}{
		{
			name: "missing move id",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{}}`,
		},
		{
			name: "name-only without pokemonId rejected",
			body: `{"generation":9,"attacker":{"name":"皮卡丘"},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "non-numeric abilityId rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"abilityId":"静电"},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "out-of-range natureId rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"natureId":99},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "invalid generation rejected",
			body: `{"generation":12,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "invalid gameType int rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85},"field":{"gameType":3}}`,
		},
		{
			name: "string gameType rejected in strict int mode",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85},"field":{"gameType":"doubles"}}`,
		},
		{
			name: "invalid weather int rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85},"field":{"weather":9}}`,
		},
		{
			name: "invalid terrain int rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85},"field":{"terrain":5}}`,
		},
		{
			name: "invalid status int rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"status":7},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "string status rejected in strict int mode",
			body: `{"generation":9,"attacker":{"pokemonId":25,"status":"burn"},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "invalid teraType int rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"teraType":19},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "invalid boostedStat int rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"boostedStat":1},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "invalid override type stellar rejected on pokemon",
			body: `{"generation":9,"attacker":{"pokemonId":25,"overrides":{"types":[99]}},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "evs exceeding 252 rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"evs":{"spa":300}},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "evs total exceeding 510 rejected in gen 9",
			body: `{"generation":9,"attacker":{"pokemonId":25,"evs":{"hp":252,"atk":252,"spe":10}},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "champions gen 0 sp exceeding 32 rejected",
			body: `{"generation":0,"attacker":{"pokemonId":25,"evs":{"spa":40}},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "ivs exceeding 31 rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"ivs":{"atk":32}},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "boosts out of range rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25,"boosts":{"atk":7}},"defender":{"pokemonId":6},"move":{"id":85}}`,
		},
		{
			name: "spikes out of range rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85},"field":{"defenderSide":{"spikes":4}}}`,
		},
		{
			name: "invalid isSwitching int rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85},"field":{"attackerSide":{"isSwitching":3}}}`,
		},
		{
			name: "move hits out of range rejected",
			body: `{"generation":9,"attacker":{"pokemonId":25},"defender":{"pokemonId":6},"move":{"id":85,"hits":12}}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/battle/damage", bytes.NewReader([]byte(tc.body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assertEnvelopeCode(t, rec, CodeInvalidParam)
		})
	}
}

func TestBattleDamageQuickValidationAndLimits(t *testing.T) {
	srv := NewServer(nil, Config{BattleQuickRateLimit: -1})
	h := srv.Handler()

	// Unknown route & retired /battle/damage/batch -> HTTP 200 + CodeNotFound
	req404 := httptest.NewRequest(http.MethodGet, "/api/unknown-route", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, req404)
	assertEnvelopeCode(t, rec404, CodeNotFound)

	reqOldBatch := httptest.NewRequest(http.MethodPost, "/api/battle/damage/batch", bytes.NewReader([]byte(`{"items":[]}`)))
	reqOldBatch.Header.Set("Content-Type", "application/json")
	recOldBatch := httptest.NewRecorder()
	h.ServeHTTP(recOldBatch, reqOldBatch)
	assertEnvelopeCode(t, recOldBatch, CodeNotFound)

	quickCases := []struct {
		name string
		body string
	}{
		{
			name: "invalid mode",
			body: `{"mode":"both","seasonId":1,"format":"double","pokemonId":25}`,
		},
		{
			name: "missing seasonId",
			body: `{"mode":"atk","seasonId":0,"format":"double","pokemonId":25}`,
		},
		{
			name: "invalid format",
			body: `{"mode":"atk","seasonId":1,"format":"triple","pokemonId":25}`,
		},
		{
			name: "missing pokemonId",
			body: `{"mode":"atk","seasonId":1,"format":"double"}`,
		},
		{
			name: "limit exceeds max",
			body: `{"mode":"atk","seasonId":1,"format":"double","pokemonId":25,"limit":99}`,
		},
		{
			name: "invalid self natureId",
			body: `{"mode":"atk","seasonId":1,"format":"double","pokemonId":25,"self":{"natureId":26}}`,
		},
		{
			name: "invalid self sps out of range",
			body: `{"mode":"atk","seasonId":1,"format":"double","pokemonId":25,"self":{"sps":{"atk":40}}}`,
		},
		{
			name: "invalid self sps total exceeds 66",
			body: `{"mode":"atk","seasonId":1,"format":"double","pokemonId":25,"self":{"sps":{"hp":32,"atk":32,"spe":10}}}`,
		},
		{
			name: "too many self moveIds",
			body: `{"mode":"atk","seasonId":1,"format":"double","pokemonId":25,"self":{"moveIds":[1,2,3,4,5]}}`,
		},
	}
	for _, tc := range quickCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/battle/damage/quick", bytes.NewReader([]byte(tc.body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assertEnvelopeCode(t, rec, CodeInvalidParam)
		})
	}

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
	huge := append(append([]byte(`{"mode":"atk","pokemonId":"`), bytes.Repeat([]byte("1"), maxJSONRequestBodyBytes+1024)...), []byte(`"}`)...)
	reqHuge := httptest.NewRequest(http.MethodPost, "/api/battle/damage/quick", bytes.NewReader(huge))
	reqHuge.Header.Set("Content-Type", "application/json")
	recHuge := httptest.NewRecorder()
	h.ServeHTTP(recHuge, reqHuge)
	assertEnvelopeCode(t, recHuge, CodePayloadTooLarge)

	reqHugeChunked := httptest.NewRequest(http.MethodPost, "/api/battle/damage/quick", bytes.NewReader(huge))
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
			f, errMsg := tc.query.toFilters()
			if errMsg != "" {
				t.Fatalf("toFilters() unexpected errMsg=%q", errMsg)
			}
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
