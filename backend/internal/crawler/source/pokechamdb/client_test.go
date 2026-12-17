package pokechamdb

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler"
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

	snap, err := client.FetchUsageList(context.Background(), "M-9", "single", "")
	if err != nil {
		t.Fatalf("FetchUsageList: %v", err)
	}
	if snap.FetchedAt != "2026-12-10T04:00:00Z" || snap.UpdatedAt != "2026-12-09T18:30:00Z" || len(snap.Entries) != 1 || snap.Entries[0].Slug != "pikachu" {
		t.Fatalf("unexpected list snapshot: %+v", snap)
	}

	jaToSlug := map[string]string{"ピカチュウ": "pikachu"}
	detail, err := client.FetchPokemonDetail(context.Background(), "pikachu", "M-9", "single", "", jaToSlug)
	if err != nil {
		t.Fatalf("FetchPokemonDetail: %v", err)
	}
	if len(detail.Moves) != 1 || detail.Moves[0].NameZh != "１０まんボルト" || len(detail.Partners) != 1 || detail.Partners[0].Slug != "pikachu" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
}

func writeCacheFile(t *testing.T, dir, filename, body, fetchedAt string) {
	t.Helper()
	raw, err := json.Marshal(crawler.RawPage{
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
