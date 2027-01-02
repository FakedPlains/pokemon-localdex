package pokechamdb

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

func TestClientReadsCachedListAndDetailSnapshots(t *testing.T) {
	dir := t.TempDir()

	listRaw := `{"updatedAt":"2026-12-09T18:30:00Z","entries":[{"rank":1,"pokemonJa":"ピカチュウ","pokemonSlug":"pikachu"}]}`
	writeCacheFile(t, dir, "pokechamdb-ranking-m-9-single.json", listRaw, "2026-12-10T04:00:00Z")

	detailRaw := `{
		"slug":"pikachu",
		"variants":{
			"M-9:single":{
				"moves":[{"name":"１０まんボルト","rank":1,"rate":82.5}],
				"items":[{"name":"でんきだま","rank":1,"rate":95.0}],
				"abilities":[{"name":"せいでんき","rank":1,"rate":60.0}],
				"natures":[{"name":"ようき","rank":1,"rate":55.0}],
				"partners":[{"name":"ピカチュウ","rank":1}],
				"evs":[{"rank":1,"rate":40.0,"hp":4,"atk":252,"def":0,"spa":0,"spd":0,"spe":252}]
			}
		}
	}`
	writeCacheFile(t, dir, "pokechamdb-pokemon-pikachu.json", detailRaw, "2026-12-10T04:00:05Z")

	client := NewClient(dir, false, time.Millisecond)

	snap, err := client.FetchUsageList(context.Background(), "M-9", "single")
	if err != nil {
		t.Fatalf("FetchUsageList: %v", err)
	}
	if snap.FetchedAt != "2026-12-10T04:00:00Z" || snap.UpdatedAt != "2026-12-09T18:30:00Z" || len(snap.Entries) != 1 || snap.Entries[0].Slug != "pikachu" {
		t.Fatalf("unexpected list snapshot: %+v", snap)
	}

	jaToSlug := map[string]string{"ピカチュウ": "pikachu"}
	detail, err := client.FetchPokemonDetail(context.Background(), "pikachu", "M-9", "single", jaToSlug)
	if err != nil {
		t.Fatalf("FetchPokemonDetail: %v", err)
	}
	if len(detail.Moves) != 1 || detail.Moves[0].Name != "１０まんボルト" || len(detail.Partners) != 1 || detail.Partners[0].Slug != "pikachu" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
}

func TestPokechamdbSnapshotParser(t *testing.T) {
	rankingJSON, _ := json.Marshal(map[string]any{
		"seasonId": "M-6",
		"format":   "double",
		"entries": []map[string]any{
			{"rank": 1, "pokemonJa": "ゴリランダー", "pokemonSlug": "rillaboom"},
			{"rank": 2, "pokemonJa": "オオニューラ", "pokemonSlug": "sneasler"},
		},
	})
	entries := ParseUsageList(string(rankingJSON))
	if len(entries) != 2 || entries[0].Slug != "rillaboom" || entries[0].Rank != 1 || entries[0].NameJa != "ゴリランダー" {
		t.Fatalf("unexpected ranking parse: %+v", entries)
	}

	detailJSON, _ := json.Marshal(map[string]any{
		"slug": "rillaboom",
		"variants": map[string]any{
			"M-6:double": map[string]any{
				"seasonId":  "M-6",
				"format":    "double",
				"rank":      1,
				"moves":     []map[string]any{{"rank": 1, "percentage": 97.9, "name": "グラススライダー"}},
				"items":     []map[string]any{{"rank": 1, "percentage": 54.1, "name": "きせきのタネ"}},
				"abilities": []map[string]any{{"rank": 1, "percentage": 99.9, "name": "グラスメイカー"}},
				"natures":   []map[string]any{{"rank": 1, "percentage": 86.6, "name": "いじっぱり"}},
				"evs": []map[string]any{{
					"hp": 32, "atk": 32, "def": 0, "rank": 1, "spAtk": 0, "spDef": 2, "speed": 0, "percentage": 10.3,
				}},
				"partners": []map[string]any{{"rank": 1, "percentage": 0, "name": "ボーマンダ"}},
			},
		},
	})

	detail := ParseUsageDetail(string(detailJSON), "rillaboom", "M-6", "double", map[string]string{"ボーマンダ": "salamence"})
	if len(detail.Moves) != 1 || detail.Moves[0].Name != "グラススライダー" {
		t.Errorf("unexpected moves: %+v", detail.Moves)
	}
	if len(detail.EvSpreads) != 1 || detail.EvSpreads[0].HP != 32 || detail.EvSpreads[0].SpDef != 2 {
		t.Errorf("unexpected evs: %+v", detail.EvSpreads)
	}
	if len(detail.Partners) != 1 || detail.Partners[0].Slug != "salamence" {
		t.Errorf("unexpected partners: %+v", detail.Partners)
	}

	missing := ParseUsageDetail(string(detailJSON), "rillaboom", "M-3", "double", nil)
	if len(missing.Moves) != 0 || len(missing.Partners) != 0 {
		t.Errorf("expected empty detail for missing variant, got %+v", missing)
	}
}

func writeCacheFile(t *testing.T, dir, filename, body, fetchedAt string) {
	t.Helper()
	raw, err := json.Marshal(snapshot.RawPage{
		URL:       "https://example.invalid/" + filename,
		Title:     filename,
		FetchedAt: fetchedAt,
		HTML:      body,
	})
	if err != nil {
		t.Fatalf("marshal cache page: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), raw, 0o644); err != nil {
		t.Fatalf("write cache file: %v", err)
	}
}
