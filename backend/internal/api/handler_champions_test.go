package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleGetChampionsSpeedMeta_ParamValidation(t *testing.T) {
	h := NewServer(nil, Config{}).Handler()

	cases := []struct {
		name string
		url  string
	}{
		{name: "non-numeric season id", url: "/api/champions/seasons/abc/speed-meta"},
		{name: "zero season id", url: "/api/champions/seasons/0/speed-meta"},
		{name: "invalid format", url: "/api/champions/seasons/1/speed-meta?format=triple"},
		{name: "non-numeric limit", url: "/api/champions/seasons/1/speed-meta?limit=abc"},
		{name: "non-positive limit", url: "/api/champions/seasons/1/speed-meta?limit=0"},
		{name: "negative limit", url: "/api/champions/seasons/1/speed-meta?limit=-5"},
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
		})
	}
}
