package service

import (
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

func shDate(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, utils.ShanghaiLocation)
}

func TestAssembleMultiSeasonUsageRankHistory_RolloverAndWindow(t *testing.T) {
	seasons := []store.ChampionsSeasonModel{
		{
			ID:             2,
			SeasonCode:     "S2",
			RegulationCode: "M-A",
			StartAt:        shDate(2026, 11, 1),
			EndAt:          shDate(2026, 11, 30),
		},
		{
			ID:             1,
			SeasonCode:     "S1",
			RegulationCode: "M-A",
			StartAt:        shDate(2026, 10, 1),
			EndAt:          shDate(2026, 10, 31),
		},
		{
			ID:             3,
			SeasonCode:     "S3",
			RegulationCode: "M-B",
			StartAt:        shDate(2026, 12, 1),
			EndAt:          shDate(2026, 12, 31),
		},
	}

	usages := []store.ChampionsUsagePokemonModel{
		{ID: 101, SeasonID: 1, Format: "double", PokemonID: 25, FormID: 25, Rank: 12, FetchedAt: shDate(2026, 10, 31)},
		{ID: 102, SeasonID: 2, Format: "double", PokemonID: 25, FormID: 25, Rank: 8, FetchedAt: shDate(2026, 11, 30)},
		{ID: 103, SeasonID: 3, Format: "double", PokemonID: 25, FormID: 25, Rank: 5, FetchedAt: shDate(2026, 12, 20)},
	}

	// Simulate SQL DESC rows including a same-day rollover overlap on 2026-11-01 (S1 vs S2).
	dailyRows := []store.ChampionsUsageRankDailyModel{
		{UsagePokemonID: 103, SnapshotDate: shDate(2026, 12, 20), Rank: 5},
		{UsagePokemonID: 103, SnapshotDate: shDate(2026, 12, 19), Rank: 6},
		{UsagePokemonID: 102, SnapshotDate: shDate(2026, 11, 15), Rank: 8},
		{UsagePokemonID: 102, SnapshotDate: shDate(2026, 11, 1), Rank: 9},
		{UsagePokemonID: 101, SnapshotDate: shDate(2026, 11, 1), Rank: 14}, // rollover duplicate: S2 must win
		{UsagePokemonID: 101, SnapshotDate: shDate(2026, 10, 31), Rank: 12},
	}

	// True full-season DB GROUP BY summaries (independent of days truncation).
	summaries := []store.ChampionsUsageRankDailySummary{
		{UsagePokemonID: 101, StartDate: shDate(2026, 10, 1), EndDate: shDate(2026, 10, 31), PointCount: 31, BestRank: 7, WorstRank: 20},
		{UsagePokemonID: 102, StartDate: shDate(2026, 11, 1), EndDate: shDate(2026, 11, 30), PointCount: 30, BestRank: 4, WorstRank: 15},
		{UsagePokemonID: 103, StartDate: shDate(2026, 12, 1), EndDate: shDate(2026, 12, 20), PointCount: 20, BestRank: 3, WorstRank: 9},
	}

	got := assembleMultiSeasonUsageRankHistory(UsageHistoryScopeAll, "double", 4, seasons, usages, dailyRows, summaries)
	if got == nil {
		t.Fatalf("expected non-nil history data")
	}
	if got.Scope != UsageHistoryScopeAll {
		t.Fatalf("scope = %q, want %q", got.Scope, UsageHistoryScopeAll)
	}
	if got.CurrentRank != 5 || got.SeasonID != 3 || got.SeasonCode != "S3" || got.RegulationCode != "M-B" {
		t.Fatalf("unexpected latest metadata: %+v", got)
	}
	if got.PreviousRank == nil || *got.PreviousRank != 6 || got.RankChange == nil || *got.RankChange != 1 {
		t.Fatalf("unexpected rankChange: prev=%v delta=%v", got.PreviousRank, got.RankChange)
	}

	// After deduplicating 2026-11-01 (5 unique dates) and applying days=4, tail 4 dates remain.
	if len(got.History) != 4 {
		t.Fatalf("len(history) = %d, want 4: %+v", len(got.History), got.History)
	}
	if got.History[0].Date != "2026-11-01" || got.History[0].SeasonCode != "S2" || got.History[0].Rank != 9 {
		t.Fatalf("rollover dedup failed, got first point %+v", got.History[0])
	}
	if got.History[3].Date != "2026-12-20" || got.History[3].SeasonCode != "S3" || got.History[3].RegulationCode != "M-B" {
		t.Fatalf("unexpected last point %+v", got.History[3])
	}

	// Seasons summary reflects true full-season DB aggregates in chronological order (S1 -> S2 -> S3),
	// unaffected by the days=4 truncation on history.
	if len(got.Seasons) != 3 {
		t.Fatalf("len(seasons) = %d, want 3", len(got.Seasons))
	}
	if got.Seasons[0].SeasonCode != "S1" || got.Seasons[0].BestRank != 7 || got.Seasons[0].PointCount != 31 {
		t.Fatalf("unexpected S1 summary: %+v", got.Seasons[0])
	}
	if got.Seasons[1].SeasonCode != "S2" || got.Seasons[1].BestRank != 4 || got.Seasons[1].LatestRank != 8 {
		t.Fatalf("unexpected S2 summary: %+v", got.Seasons[1])
	}
	if got.Seasons[2].SeasonCode != "S3" || got.Seasons[2].WorstRank != 9 || got.Seasons[2].EndDate != "2026-12-20" {
		t.Fatalf("unexpected S3 summary: %+v", got.Seasons[2])
	}
}

func TestSelectUsageRowsBySeason_DeterministicWithoutFormID(t *testing.T) {
	usages := []store.ChampionsUsagePokemonModel{
		{ID: 1, SeasonID: 1, FormID: 102, Rank: 10},
		{ID: 2, SeasonID: 1, FormID: 101, Rank: 10}, // tie on rank -> lower formID wins
		{ID: 3, SeasonID: 2, FormID: 102, Rank: 20},
		{ID: 4, SeasonID: 2, FormID: 105, Rank: 6}, // better rank wins
	}
	chosen := selectUsageRowsBySeason(usages)
	if chosen[1].ID != 2 {
		t.Fatalf("season 1 chose ID=%d, want 2", chosen[1].ID)
	}
	if chosen[2].ID != 4 {
		t.Fatalf("season 2 chose ID=%d, want 4", chosen[2].ID)
	}
}

func TestNormalizeUsageHistoryDays(t *testing.T) {
	if d := normalizeUsageHistoryDays(UsageHistoryScopeSeason, 0); d != DefaultSingleSeasonHistoryDays {
		t.Fatalf("single default = %d, want %d", d, DefaultSingleSeasonHistoryDays)
	}
	if d := normalizeUsageHistoryDays(UsageHistoryScopeSeason, 999); d != MaxSingleSeasonHistoryDays {
		t.Fatalf("single clamp = %d, want %d", d, MaxSingleSeasonHistoryDays)
	}
	if d := normalizeUsageHistoryDays(UsageHistoryScopeAll, 0); d != DefaultMultiSeasonHistoryDays {
		t.Fatalf("multi default = %d, want %d", d, DefaultMultiSeasonHistoryDays)
	}
	if d := normalizeUsageHistoryDays(UsageHistoryScopeRegulation, 5000); d != MaxMultiSeasonHistoryDays {
		t.Fatalf("multi clamp = %d, want %d", d, MaxMultiSeasonHistoryDays)
	}
}
