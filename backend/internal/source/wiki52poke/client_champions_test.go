package wiki52poke

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestChampionsClientFetchAndCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/seasons":
			_, _ = w.Write([]byte(`<html><head><title>赛季（Champions）</title></head><body>
				<table>
					<tr><th>赛季</th><th>日期</th><th>赛制</th></tr>
					<tr><td>M-9</td><td>2026年12月2日～2027年1月6日9:59</td><td><a href="#">M-D</a></td></tr>
				</table>
			</body></html>`))
		case "/regulations":
			_, _ = w.Write([]byte(`<html><head><title>赛制（Champions）</title></head><body>
				<div class="mw-parser-output">
					<h2>赛制M-D</h2>
					<table>
						<tr><th>赛制M-D</th></tr>
						<tr><th>期间</th><td>2026年12月2日 ~ 2027年3月3日9:59</td></tr>
					</table>
					<div class="roundy">
						<span class="sprite-icon sprite-icon-0026A"></span>
						<span><a>雷丘</a><small>阿罗拉的样子</small></span>
					</div>
				</div>
			</body></html>`))
		case "/items":
			_, _ = w.Write([]byte(`<html><head><title>道具列表（Champions）</title></head><body>
				<div class="mw-parser-output">
					<h2>超级石</h2>
					<table><tr><th>图</th><th>中文</th><th>日文</th><th>英文</th><th>说明</th></tr>
						<tr><td></td><td><a>喷火龙进化石X</a></td><td>リザードナイトX</td><td>Charizardite X</td><td>超级进化</td></tr>
					</table>
					<h2>票券</h2>
					<table><tr><th>图</th><th>中文</th><th>日文</th><th>英文</th><th>说明</th></tr>
						<tr><td></td><td><a>对战票券</a></td><td>チケット</td><td>Ticket</td><td>入场券</td></tr>
					</table>
				</div>
			</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rawDir := t.TempDir()
	client := NewChampionsClient(rawDir, true, time.Millisecond)
	client.AllowedHosts = nil // allow local httptest.NewServer loopback
	client.HTTPClient = srv.Client()
	client.SeasonsURL = srv.URL + "/seasons"
	client.RegulationsURL = srv.URL + "/regulations"
	client.ItemsURL = srv.URL + "/items"

	ctx := context.Background()
	seaSnap, err := client.FetchSeasons(ctx)
	if err != nil {
		t.Fatalf("FetchSeasons: %v", err)
	}
	if len(seaSnap.Seasons) != 1 || seaSnap.Seasons[0].SeasonCode != "M-9" || seaSnap.Seasons[0].RegulationCode != "M-D" {
		t.Fatalf("unexpected seasons: %+v", seaSnap.Seasons)
	}
	if seaSnap.Seasons[0].StartAt == nil || seaSnap.Seasons[0].StartAt.Format(time.RFC3339) != "2026-12-02T10:00:00+08:00" {
		t.Fatalf("unexpected start_at: %v", seaSnap.Seasons[0].StartAt)
	}
	if seaSnap.Seasons[0].EndAt == nil || seaSnap.Seasons[0].EndAt.Format(time.RFC3339) != "2027-01-06T09:59:59+08:00" {
		t.Fatalf("unexpected end_at: %v", seaSnap.Seasons[0].EndAt)
	}
	if seaSnap.Meta.FetchedAt == nil || seaSnap.Meta.FetchedAt.IsZero() {
		t.Fatalf("expected non-zero Meta.FetchedAt, got %v", seaSnap.Meta.FetchedAt)
	}

	regSnap, err := client.FetchRegulations(ctx)
	if err != nil {
		t.Fatalf("FetchRegulations: %v", err)
	}
	if len(regSnap.Regulations) != 1 || len(regSnap.Regulations[0].Pokemon) != 1 {
		t.Fatalf("unexpected regulations: %+v", regSnap.Regulations)
	}
	if regSnap.Regulations[0].Pokemon[0].InferredFormType != "alola" {
		t.Fatalf("expected inferred form type alola, got %q", regSnap.Regulations[0].Pokemon[0].InferredFormType)
	}

	itemSnap, err := client.FetchItems(ctx)
	if err != nil {
		t.Fatalf("FetchItems: %v", err)
	}
	if len(itemSnap.Items) != 2 || !itemSnap.Items[0].IsBattleItem || itemSnap.Items[1].IsBattleItem {
		t.Fatalf("unexpected items: %+v", itemSnap.Items)
	}

	// Second call within same client instance uses per-run deduplicated cache (no new HTTP hit)
	beforeHits := hits.Load()
	if _, err := client.FetchSeasons(ctx); err != nil {
		t.Fatalf("second FetchSeasons: %v", err)
	}
	if hits.Load() != beforeHits {
		t.Fatalf("expected cached hit on second call, hits grew from %d to %d", beforeHits, hits.Load())
	}

	// New client with RefreshRaw=false reads persisted snapshot from disk
	cachedClient := NewChampionsClient(rawDir, false, time.Millisecond)
	cachedClient.AllowedHosts = nil // allow local httptest.NewServer loopback
	cachedClient.HTTPClient = srv.Client()
	cachedClient.SeasonsURL = srv.URL + "/seasons"
	if _, err := cachedClient.FetchSeasons(ctx); err != nil {
		t.Fatalf("cachedClient.FetchSeasons: %v", err)
	}
	if hits.Load() != beforeHits {
		t.Fatalf("expected disk cache hit with RefreshRaw=false, hits grew from %d to %d", beforeHits, hits.Load())
	}
}
