package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPokemonListQuery_SeasonIDParsing(t *testing.T) {
	t.Run("empty seasonId", func(t *testing.T) {
		f, errMsg := (pokemonListQuery{Sort: "dex"}).toFilters()
		if errMsg != "" {
			t.Fatalf("unexpected errMsg: %q", errMsg)
		}
		if f.ChampionsSeasonID != nil || f.UseLatestSeason {
			t.Fatalf("expected nil season filter, got id=%v latest=%v", f.ChampionsSeasonID, f.UseLatestSeason)
		}
	})

	t.Run("latest token case-insensitive", func(t *testing.T) {
		for _, raw := range []string{"latest", "LATEST", " Latest "} {
			f, errMsg := (pokemonListQuery{SeasonID: raw, Sort: "usage", Format: "double"}).toFilters()
			if errMsg != "" {
				t.Fatalf("seasonId=%q unexpected errMsg: %q", raw, errMsg)
			}
			if !f.UseLatestSeason || f.ChampionsSeasonID != nil {
				t.Fatalf("seasonId=%q expected UseLatestSeason=true & ChampionsSeasonID=nil, got %+v", raw, f)
			}
		}
	})

	t.Run("positive numeric seasonId", func(t *testing.T) {
		f, errMsg := (pokemonListQuery{SeasonID: "12", Sort: "usage"}).toFilters()
		if errMsg != "" {
			t.Fatalf("unexpected errMsg: %q", errMsg)
		}
		if f.UseLatestSeason || f.ChampionsSeasonID == nil || *f.ChampionsSeasonID != 12 {
			t.Fatalf("expected ChampionsSeasonID=12, got %+v", f)
		}
	})

	t.Run("invalid seasonId values", func(t *testing.T) {
		for _, raw := range []string{"0", "-2", "abc"} {
			if _, errMsg := (pokemonListQuery{SeasonID: raw}).toFilters(); errMsg == "" {
				t.Fatalf("seasonId=%q expected validation error", raw)
			}
		}
	})
}

func TestHandleListPokemon_InvalidSeasonID(t *testing.T) {
	h := NewServer(nil, Config{}).Handler()

	urls := []string{
		"/api/pokemon?seasonId=0&sort=usage",
		"/api/pokemon?seasonId=-1&sort=usage",
		"/api/pokemon?seasonId=abc&sort=usage",
		"/api/pokemon/cards?seasonId=bad",
		"/api/pokemon/table?seasonId=0",
		"/api/pokemon/cards/25/position?seasonId=invalid",
	}

	for _, u := range urls {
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

func TestHandleListPokemon_StrictQueryValidation(t *testing.T) {
	h := NewServer(nil, Config{}).Handler()

	invalidURLs := []string{
		"/api/pokemon?generation=abc&seasonId=bad&limit=20",
		"/api/pokemon?generation=0&limit=20",
		"/api/pokemon?generation=50",
		"/api/pokemon?limit=abc",
		"/api/pokemon?offset=xyz",
		"/api/pokemon?sort=unknown",
		"/api/pokemon?order=sideways",
		"/api/pokemon?format=triple",
		"/api/pokemon?view=grid",
		"/api/pokemon/cards?generation=abc&limit=10",
		"/api/pokemon/table?sort=invalid",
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
