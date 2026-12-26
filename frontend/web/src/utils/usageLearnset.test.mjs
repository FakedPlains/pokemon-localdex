import test from "node:test";
import assert from "node:assert/strict";
import {
  dedupeLearnsetByMove,
  mergeLearnsetWithUsage,
  sortLearnsetByUsage,
  pickDamagingUsageMoves,
} from "./usageLearnset.ts";

test("dedupeLearnsetByMove keeps the first learn method of each move", () => {
  const rows = dedupeLearnsetByMove([
    { moveId: 1, moveNameZh: "喷射火焰", learnMethod: "level-up" },
    { moveId: 1, moveNameZh: "喷射火焰", learnMethod: "tm" },
    { moveId: 2, moveNameZh: "守住", learnMethod: "tm" },
  ]);
  assert.equal(rows.length, 2);
  assert.equal(rows[0].learnMethod, "level-up");
});

test("sortLearnsetByUsage ranks used moves first and keeps unused after", () => {
  const merged = mergeLearnsetWithUsage(
    [
      { moveId: 1, moveNameZh: "喷射火焰", learnMethod: "tm" },
      { moveId: 2, moveNameZh: "守住", learnMethod: "tm" },
      { moveId: 3, moveNameZh: "影子球", learnMethod: "tm" },
    ],
    [
      { id: 3, nameZh: "影子球", rank: 1, usage: 40 },
      { id: 1, nameZh: "喷射火焰", rank: 2, usage: 22.5 },
    ],
  );
  const sorted = sortLearnsetByUsage(merged);
  assert.deepEqual(sorted.map((row) => row.moveNameZh), ["影子球", "喷射火焰", "守住"]);
  assert.equal(sorted[2].usage, undefined);
});

test("pickDamagingUsageMoves skips status moves when possible", () => {
  const picked = pickDamagingUsageMoves([
    { id: 1, nameZh: "守住", rank: 1, usage: 80, category: "变化" },
    { id: 2, nameZh: "闪焰冲锋", rank: 2, usage: 70, category: "物理" },
    { id: 3, nameZh: "急速折返", rank: 3, usage: 60, category: "物理" },
  ], 2);
  assert.deepEqual(picked.map((row) => row.nameZh), ["闪焰冲锋", "急速折返"]);
});
