package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleGetPokemonUsageHistory_ParamValidation(t *testing.T) {
	h := NewServer(nil, Config{}).Handler()

	cases := []struct {
		name string
		url  string
	}{
		{name: "missing seasonId in default season scope", url: "/api/pokemon/25/usage/history"},
		{name: "invalid scope", url: "/api/pokemon/25/usage/history?scope=weekly&seasonId=1"},
		{name: "invalid format", url: "/api/pokemon/25/usage/history?scope=all&format=vgc"},
		{name: "non-positive seasonId", url: "/api/pokemon/25/usage/history?seasonId=0"},
		{name: "non-numeric seasonId", url: "/api/pokemon/25/usage/history?seasonId=abc"},
		{name: "regulation scope missing both regCode and seasonId", url: "/api/pokemon/25/usage/history?scope=regulation"},
		{name: "regulationCode too long", url: "/api/pokemon/25/usage/history?scope=regulation&regulationCode=" + strings.Repeat("A", 33)},
		{name: "invalid formId", url: "/api/pokemon/25/usage/history?scope=all&formId=-1"},
		{name: "invalid days", url: "/api/pokemon/25/usage/history?scope=all&days=0"},
		{name: "non-numeric days", url: "/api/pokemon/25/usage/history?scope=all&days=foo"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s => HTTP %d, want 200", tc.url, rec.Code)
			}
			var env Envelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("GET %s invalid JSON: %v", tc.url, err)
			}
			if env.Code != CodeInvalidParam {
				t.Fatalf("GET %s code = %d, want %d (msg=%q)", tc.url, env.Code, CodeInvalidParam, env.Msg)
			}
			if env.Msg == "" {
				t.Fatalf("GET %s expected non-empty error msg", tc.url)
			}
		})
	}
}
