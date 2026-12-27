import test from "node:test";
import assert from "node:assert/strict";
import {
  getUsageRankChartDomain,
  sliceUsageRankHistory,
  findNearestRankPointIndex,
  computeRankDayDelta,
  computeRankIntervalCompare,
  getUsageRankSummary,
  computeRankTooltipPosition,
  buildUsageRankSeasonBands,
  splitUsageRankSegments,
} from "./usageRankChart.ts";

const SAMPLE_HISTORY = [
  { date: "2026-12-01", rank: 15 },
  { date: "2026-12-02", rank: 14 },
  { date: "2026-12-03", rank: 14 },
  { date: "2026-12-04", rank: 12 },
  { date: "2026-12-05", rank: 16 },
  { date: "2026-12-06", rank: 12 },
  { date: "2026-12-07", rank: 10 },
  { date: "2026-12-08", rank: 9 },
];

test("getUsageRankChartDomain keeps a calm minimum span around small fluctuations", () => {
  assert.deepEqual(getUsageRankChartDomain([]), { topRank: 1, bottomRank: 11 });
  const domain = getUsageRankChartDomain([10, 11, 10, 12]);
  assert.ok(domain.topRank >= 1);
  assert.ok(domain.bottomRank - domain.topRank >= 10);
  assert.ok(domain.topRank <= 10 && domain.bottomRank >= 12);
});

test("sliceUsageRankHistory returns tail window or full season", () => {
  assert.equal(sliceUsageRankHistory(SAMPLE_HISTORY, "7d").length, 7);
  assert.equal(sliceUsageRankHistory(SAMPLE_HISTORY, "7d")[0].date, "2026-12-02");
  assert.equal(sliceUsageRankHistory(SAMPLE_HISTORY, "14d").length, 8);
  assert.equal(sliceUsageRankHistory(SAMPLE_HISTORY, "season").length, 8);
});

test("findNearestRankPointIndex snaps and clamps across plot bounds", () => {
  assert.equal(findNearestRankPointIndex(10, 20, 100, 0), -1);
  assert.equal(findNearestRankPointIndex(10, 20, 100, 1), 0);
  assert.equal(findNearestRankPointIndex(0, 20, 100, 5), 0);
  assert.equal(findNearestRankPointIndex(70, 20, 100, 5), 2);
  assert.equal(findNearestRankPointIndex(150, 20, 100, 5), 4);
});

test("computeRankDayDelta uses prevRank - currentRank (>0 means rose)", () => {
  assert.equal(computeRankDayDelta(SAMPLE_HISTORY, 0), null);
  assert.equal(computeRankDayDelta(SAMPLE_HISTORY, 1), 1);
  assert.equal(computeRankDayDelta(SAMPLE_HISTORY, 2), 0);
  assert.equal(computeRankDayDelta(SAMPLE_HISTORY, 4), -4);
});

test("computeRankIntervalCompare normalizes chronological order", () => {
  const cmp = computeRankIntervalCompare(SAMPLE_HISTORY, 7, 0);
  assert.ok(cmp);
  assert.equal(cmp.startIndex, 0);
  assert.equal(cmp.endIndex, 7);
  assert.equal(cmp.delta, 6);
  assert.equal(cmp.stepSpan, 7);
  assert.equal(computeRankIntervalCompare(SAMPLE_HISTORY, 2, 2), null);
});

test("getUsageRankSummary reports latest ties for extremes, average, and netChange", () => {
  const summary = getUsageRankSummary(SAMPLE_HISTORY);
  assert.ok(summary);
  assert.equal(summary.bestRank, 9);
  assert.equal(summary.bestIndex, 7);
  assert.equal(summary.worstRank, 16);
  assert.equal(summary.worstIndex, 4);
  assert.equal(summary.netChange, 6);
  assert.equal(summary.avgRank, 12.8);
  assert.equal(getUsageRankSummary([]), null);
});

test("computeRankTooltipPosition flips left near right edge and clamps vertically", () => {
  const rightPos = computeRankTooltipPosition(40, 50, 320, 120, 120, 56);
  assert.equal(rightPos.placement, "right");
  assert.equal(rightPos.left, 52);

  const leftPos = computeRankTooltipPosition(280, 10, 320, 120, 120, 56);
  assert.equal(leftPos.placement, "left");
  assert.equal(leftPos.left, 148);
  assert.equal(leftPos.top, 6);
});

test("buildUsageRankSeasonBands groups contiguous seasons and flags regulation boundaries", () => {
  assert.deepEqual(buildUsageRankSeasonBands(SAMPLE_HISTORY), []);

  const multi = [
    { date: "2026-10-30", rank: 12, seasonId: 1, seasonCode: "S1", regulationCode: "M-A" },
    { date: "2026-10-31", rank: 11, seasonId: 1, seasonCode: "S1", regulationCode: "M-A" },
    { date: "2026-11-01", rank: 9, seasonId: 2, seasonCode: "S2", regulationCode: "M-A" },
    { date: "2026-12-01", rank: 5, seasonId: 3, seasonCode: "S3", regulationCode: "M-B" },
  ];
  const bands = buildUsageRankSeasonBands(multi);
  assert.equal(bands.length, 3);
  assert.equal(bands[0].seasonCode, "S1");
  assert.equal(bands[0].startIndex, 0);
  assert.equal(bands[0].endIndex, 1);
  assert.equal(bands[0].regulationChanged, false);
  assert.equal(bands[1].seasonCode, "S2");
  assert.equal(bands[1].regulationChanged, false);
  assert.equal(bands[2].seasonCode, "S3");
  assert.equal(bands[2].regulationChanged, true);
});

test("splitUsageRankSegments bridges cross-season absence gaps with dashed segments", () => {
  const continuous = [
    { date: "2026-10-31", rank: 11, seasonId: 1, seasonCode: "S1", regulationCode: "M-A" },
    { date: "2026-11-01", rank: 9, seasonId: 2, seasonCode: "S2", regulationCode: "M-A" },
  ];
  assert.deepEqual(splitUsageRankSegments(continuous), {
    solidRanges: [{ startIndex: 0, endIndex: 1 }],
    gapBridges: [],
  });

  const withAbsence = [
    { date: "2026-10-30", rank: 12, seasonId: 1, seasonCode: "S1", regulationCode: "M-A" },
    { date: "2026-10-31", rank: 11, seasonId: 1, seasonCode: "S1", regulationCode: "M-A" },
    { date: "2026-12-01", rank: 5, seasonId: 3, seasonCode: "S3", regulationCode: "M-B" },
    { date: "2026-12-02", rank: 4, seasonId: 3, seasonCode: "S3", regulationCode: "M-B" },
  ];
  assert.deepEqual(splitUsageRankSegments(withAbsence), {
    solidRanges: [
      { startIndex: 0, endIndex: 1 },
      { startIndex: 2, endIndex: 3 },
    ],
    gapBridges: [{ fromIndex: 1, toIndex: 2 }],
  });
});
