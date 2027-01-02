import test from "node:test";
import assert from "node:assert/strict";
import { pickDefaultChampionsSeason } from "./usagePreset.ts";

test("pickDefaultChampionsSeason returns null for empty or missing lists", () => {
  assert.equal(pickDefaultChampionsSeason([]), null);
  assert.equal(pickDefaultChampionsSeason(null), null);
  assert.equal(pickDefaultChampionsSeason(undefined), null);
});

test("pickDefaultChampionsSeason skips pre-populated future seasons and picks the active season", () => {
  const seasons = [
    {
      id: 3,
      seasonCode: "S3",
      regulationCode: "M-B",
      startAt: "2027-02-01T10:00:00+08:00",
      endAt: "2027-02-28T23:59:00+08:00",
    },
    {
      id: 2,
      seasonCode: "S2",
      regulationCode: "M-A",
      startAt: "2027-01-01T10:00:00+08:00",
      endAt: "2027-01-31T23:59:00+08:00",
    },
    {
      id: 1,
      seasonCode: "S1",
      regulationCode: "M-A",
      startAt: "2026-12-01T10:00:00+08:00",
      endAt: "2026-12-31T23:59:00+08:00",
    },
  ];

  const nowMs = Date.parse("2027-01-15T12:00:00+08:00");
  assert.equal(pickDefaultChampionsSeason(seasons, nowMs)?.id, 2);
});

test("pickDefaultChampionsSeason falls back to the latest started season during an off-season gap", () => {
  const seasons = [
    {
      id: 3,
      seasonCode: "S3",
      regulationCode: "M-B",
      startAt: "2027-02-05T10:00:00+08:00",
      endAt: "2027-02-28T23:59:00+08:00",
    },
    {
      id: 2,
      seasonCode: "S2",
      regulationCode: "M-A",
      startAt: "2027-01-01T10:00:00+08:00",
      endAt: "2027-01-31T23:59:00+08:00",
    },
    {
      id: 1,
      seasonCode: "S1",
      regulationCode: "M-A",
      startAt: "2026-12-01T10:00:00+08:00",
      endAt: "2026-12-31T23:59:00+08:00",
    },
  ];

  const offSeasonNowMs = Date.parse("2027-02-02T12:00:00+08:00");
  assert.equal(pickDefaultChampionsSeason(seasons, offSeasonNowMs)?.id, 2);
});

test("pickDefaultChampionsSeason treats an open-ended started season as active", () => {
  const seasons = [
    {
      id: 2,
      seasonCode: "S2",
      regulationCode: "M-A",
      startAt: "2027-01-01T10:00:00+08:00",
    },
    {
      id: 1,
      seasonCode: "S1",
      regulationCode: "M-A",
      startAt: "2026-12-01T10:00:00+08:00",
      endAt: "2026-12-31T23:59:00+08:00",
    },
  ];

  const nowMs = Date.parse("2027-01-15T12:00:00+08:00");
  assert.equal(pickDefaultChampionsSeason(seasons, nowMs)?.id, 2);
});

test("pickDefaultChampionsSeason falls back to the first entry when timestamps are missing or all future", () => {
  const noDates = [
    { id: 10, seasonCode: "S10", regulationCode: "M-C" },
    { id: 9, seasonCode: "S9", regulationCode: "M-B" },
  ];
  assert.equal(pickDefaultChampionsSeason(noDates, Date.parse("2027-01-15T12:00:00+08:00"))?.id, 10);

  const allFuture = [
    {
      id: 5,
      seasonCode: "S5",
      regulationCode: "M-C",
      startAt: "2027-05-01T10:00:00+08:00",
      endAt: "2027-05-31T23:59:00+08:00",
    },
    {
      id: 4,
      seasonCode: "S4",
      regulationCode: "M-B",
      startAt: "2027-04-01T10:00:00+08:00",
      endAt: "2027-04-30T23:59:00+08:00",
    },
  ];
  assert.equal(pickDefaultChampionsSeason(allFuture, Date.parse("2027-01-15T12:00:00+08:00"))?.id, 5);
});
