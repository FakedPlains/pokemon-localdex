import test from "node:test";
import assert from "node:assert/strict";

import {
  applySpeedModifiers,
  buildBenchmarksForTab,
  compareSpeeds,
  computeAllTabCounts,
  computeScenarioMatrix,
  computeScenarioMatrixFromBenchmarks,
  computeTabCountsFromBenchmarks,
  detectSpeedAbilities,
  detectSpeedAbilityModFromLoadout,
  detectSpeedItemMod,
  evaluateBenchmarksForTab,
  evaluateFocusedTab,
  formatModifierTags,
  formatSpeedPokemonName,
  isMetaMaxSpeedCandidate,
  pickRecommendedSpeedNature,
  solveMinSpeedInvestment,
} from "./speedTierModel.ts";

const SAMPLE_META_POOL = [
  {
    key: "1",
    pokemonId: 445,
    nameZh: "烈咬陆鲨",
    baseSpe: 102,
    usageRank: 1,
    abilities: ["粗糙皮肤"],
    hasMeta: true,
    topNature: "爽朗",
    topNatureSpeDir: "up",
    plusNaturePct: 72,
    neutralNaturePct: 26,
    minusNaturePct: 2,
    topSpreads: [{ spe: 32, usage: 68 }],
    scarfPct: 20, // secondary popular scarf set -> emits extra scarf benchmark
  },
  {
    key: "2",
    pokemonId: 6,
    nameZh: "喷火龙",
    baseSpe: 100,
    usageRank: 2,
    abilities: ["猛火"],
    hasMeta: true,
    topNature: "胆小",
    topNatureSpeDir: "up",
    plusNaturePct: 65,
    neutralNaturePct: 35,
    minusNaturePct: 0,
    topSpreads: [{ spe: 32, usage: 74 }],
    scarfPct: 4,
  },
  {
    key: "3",
    pokemonId: 727,
    nameZh: "炽焰咆哮虎",
    baseSpe: 60,
    usageRank: 3,
    abilities: ["威吓"],
    hasMeta: true,
    topNature: "慎重",
    topNatureSpeDir: "neutral",
    plusNaturePct: 0,
    neutralNaturePct: 92,
    minusNaturePct: 8,
    topSpreads: [{ spe: 4, usage: 45 }],
    scarfPct: 0,
  },
  {
    key: "4",
    pokemonId: 591,
    nameZh: "败露球菇",
    baseSpe: 30,
    usageRank: 4,
    abilities: ["再生力"],
    hasMeta: true,
    topNature: "悠闲",
    topNatureSpeDir: "down",
    plusNaturePct: 0,
    neutralNaturePct: 30,
    minusNaturePct: 70,
    topSpreads: [{ spe: 0, usage: 88 }],
    scarfPct: 0,
  },
];

test("applySpeedModifiers follows Gen 7+ / Champions stage and 4096-chain rounding", () => {
  assert.equal(applySpeedModifiers(167), 167);
  assert.equal(applySpeedModifiers(167, { item: "scarf" }), 250);
  assert.equal(applySpeedModifiers(167, { tailwind: true }), 334);
  assert.equal(applySpeedModifiers(167, { tailwind: true, item: "scarf" }), 501);
  assert.equal(applySpeedModifiers(167, { stage: 1 }), 250);
  assert.equal(applySpeedModifiers(167, { stage: -1 }), 111);
  assert.equal(applySpeedModifiers(167, { paralyzed: true }), 83);
  assert.equal(applySpeedModifiers(167, { ability: "double", paralyzed: true }), 167);
  assert.equal(applySpeedModifiers(167, { ability: "boost_1_5" }), 250);
  // Choice Scarf + Sun/Electric Terrain Protosynthesis/Quark Drive legitimately chains to 2.25x
  assert.equal(applySpeedModifiers(167, { item: "scarf", ability: "boost_1_5" }), 376);
  // Paralysis halves AFTER 4096 chain rounding (169 * 1.5 -> 253, then floor(253/2) = 126, NOT 127)
  assert.equal(applySpeedModifiers(169, { item: "scarf", paralyzed: true }), 126);
  // Quick Feet (飞毛腿) gives x1.5 and ignores paralysis halving
  assert.equal(applySpeedModifiers(169, { ability: "quick_feet", paralyzed: true }), 253);
  assert.equal(applySpeedModifiers(169, { ability: "boost_1_5", paralyzed: true }), 126);
  assert.equal(applySpeedModifiers(5, { stage: -6, paralyzed: true, item: "iron_ball", ability: "half" }), 1);
});

test("buildBenchmarksForTab uses real meta builds, scarf variants, and filters irrelevant max-speed noise", () => {
  // Max speed tab with onlyMetaRelevant=true should filter out Incineroar & Amoonguss
  assert.equal(isMetaMaxSpeedCandidate(SAMPLE_META_POOL[0]), true);
  assert.equal(isMetaMaxSpeedCandidate(SAMPLE_META_POOL[2]), false);
  assert.equal(isMetaMaxSpeedCandidate(SAMPLE_META_POOL[3]), false);

  const maxBench = buildBenchmarksForTab({
    pool: SAMPLE_META_POOL,
    tab: "max",
    statMode: "champions",
    onlyMetaRelevant: true,
  });
  assert.deepEqual(maxBench.map((b) => b.nameZh), ["烈咬陆鲨", "喷火龙"]);
  assert.equal(maxBench[0].speed, 169);
  assert.equal(maxBench[1].speed, 167);

  // Meta tab emits real #1 builds plus Garchomp's 20% Choice Scarf variant
  const metaBench = buildBenchmarksForTab({
    pool: SAMPLE_META_POOL,
    tab: "meta",
    statMode: "champions",
    includeScarfVariants: true,
  });
  assert.equal(metaBench.length, 5);
  const garchompScarf = metaBench.find((b) => b.id === "1:scarf");
  assert.ok(garchompScarf);
  assert.equal(garchompScarf.speed, 253);
  assert.equal(garchompScarf.buildLabel, "围巾·极速");

  const incineroar = metaBench.find((b) => b.id === "3:meta");
  assert.equal(incineroar?.speed, 84); // base 60 + 4 SP + 20 = 84
  assert.equal(incineroar?.buildLabel, "主流 SP4");
});

test("evaluateFocusedTab ranks nextTargets closest-first and beaten watershed-first", () => {
  // Self effective speed 168: beats Charizard max (167, margin +1), Incineroar (84), Amoonguss (45);
  // just behind Garchomp max (169, margin -1) and Garchomp scarf (253, margin -85).
  const res = evaluateFocusedTab({
    pool: SAMPLE_META_POOL,
    tab: "meta",
    selfEffectiveSpeed: 168,
    statMode: "champions",
    includeScarfVariants: true,
  });

  assert.equal(res.fasterCount, 3);
  assert.equal(res.slowerCount, 2);
  assert.equal(res.nextTargets[0].nameZh, "烈咬陆鲨");
  assert.equal(res.nextTargets[0].speed, 169); // closest threat first
  assert.equal(res.beaten[0].nameZh, "喷火龙"); // watershed (+1) first, not Amoonguss!
  assert.equal(res.beaten[0].margin, 1);

  // Trick Room inverts: speed 60 acts before Incineroar (84), Charizard (167), Garchomp (169/253), slower than Amoonguss (45)
  const tr = evaluateFocusedTab({
    pool: SAMPLE_META_POOL,
    tab: "meta",
    selfEffectiveSpeed: 60,
    statMode: "champions",
    trickRoom: true,
    includeScarfVariants: false,
  });
  assert.equal(tr.fasterCount, 3);
  assert.equal(tr.nextTargets[0].nameZh, "败露球菇");
  assert.equal(tr.beaten[0].nameZh, "炽焰咆哮虎");
});

test("solveMinSpeedInvestment solves exact SP/EV and nature requirement in normal and Trick Room", () => {
  const solPlus = solveMinSpeedInvestment({
    baseSpe: 100,
    statMode: "champions",
    currentNature: "内敛",
    currentValue: 0,
    targetEffectiveSpeed: 152,
  });
  assert.equal(solPlus.achievable, true);
  assert.equal(solPlus.requiresNatureChange, true);
  assert.equal(solPlus.targetNatureDirection, "up");
  assert.equal(solPlus.requiredValue, 20);
  assert.equal(solPlus.resultingEffectiveSpeed, 154);

  const solNeutral = solveMinSpeedInvestment({
    baseSpe: 100,
    statMode: "champions",
    currentNature: "内敛",
    currentValue: 5,
    targetEffectiveSpeed: 130,
  });
  assert.equal(solNeutral.achievable, true);
  assert.equal(solNeutral.requiresNatureChange, false);
  assert.equal(solNeutral.requiredValue, 11);
  assert.equal(solNeutral.label, "+6 SP (→11)");

  const solTr = solveMinSpeedInvestment({
    baseSpe: 60,
    statMode: "classic",
    level: 50,
    currentNature: "固执",
    currentIv: 31,
    currentValue: 0,
    targetEffectiveSpeed: 70,
    trickRoom: true,
  });
  assert.equal(solTr.achievable, true);
  assert.equal(solTr.requiresZeroIv, true);
  assert.equal(solTr.requiresNatureChange, true);
  assert.equal(solTr.resultingEffectiveSpeed, 58);

  // Trick Room nature switch must recommend 0 investment, never spending SP/EV into a 0.9x nature
  const solTrNatureChampions = solveMinSpeedInvestment({
    baseSpe: 100,
    statMode: "champions",
    currentNature: "胆小",
    currentValue: 0,
    targetEffectiveSpeed: 131,
    trickRoom: true,
  });
  assert.equal(solTrNatureChampions.achievable, true);
  assert.equal(solTrNatureChampions.requiresNatureChange, true);
  assert.equal(solTrNatureChampions.targetNatureDirection, "down");
  assert.equal(solTrNatureChampions.requiredValue, 0);
  assert.equal(solTrNatureChampions.resultingEffectiveSpeed, 108);
  assert.equal(solTrNatureChampions.label, "改减性格");

  const solTrNatureDropSp = solveMinSpeedInvestment({
    baseSpe: 100,
    statMode: "champions",
    currentNature: "内敛",
    currentValue: 16,
    targetEffectiveSpeed: 120,
    trickRoom: true,
  });
  assert.equal(solTrNatureDropSp.achievable, true);
  assert.equal(solTrNatureDropSp.requiresNatureChange, true);
  assert.equal(solTrNatureDropSp.requiredValue, 0);
  assert.equal(solTrNatureDropSp.resultingEffectiveSpeed, 108);
  assert.equal(solTrNatureDropSp.label, "减性格+SP0");

  // Trick Room same-nature trim strictly reduces current investment
  const solTrTrim = solveMinSpeedInvestment({
    baseSpe: 100,
    statMode: "champions",
    currentNature: "内敛",
    currentValue: 20,
    targetEffectiveSpeed: 131,
    trickRoom: true,
  });
  assert.equal(solTrTrim.achievable, true);
  assert.equal(solTrTrim.requiresNatureChange, false);
  assert.equal(solTrTrim.requiredValue, 10);
  assert.equal(solTrTrim.resultingEffectiveSpeed, 130);
  assert.equal(solTrTrim.label, "降至 SP10");

  // Classic Trick Room nature switch with 31 IV sufficient also recommends 0 EV (not EV12)
  const solTrNatureClassic = solveMinSpeedInvestment({
    baseSpe: 60,
    statMode: "classic",
    level: 50,
    currentNature: "固执",
    currentIv: 31,
    currentValue: 0,
    targetEffectiveSpeed: 75,
    trickRoom: true,
  });
  assert.equal(solTrNatureClassic.achievable, true);
  assert.equal(solTrNatureClassic.requiresNatureChange, true);
  assert.equal(solTrNatureClassic.requiresZeroIv, undefined);
  assert.equal(solTrNatureClassic.requiredValue, 0);
  assert.equal(solTrNatureClassic.resultingEffectiveSpeed, 72);
  assert.equal(solTrNatureClassic.label, "改减性格");
});

test("computeAllTabCounts, computeScenarioMatrix, and detection helpers", () => {
  const counts = computeAllTabCounts({
    pool: SAMPLE_META_POOL,
    selfEffectiveSpeed: 168,
    statMode: "champions",
  });
  assert.equal(counts.length, 4);
  const maxTab = counts.find((c) => c.tab === "max");
  assert.equal(maxTab?.total, 2);
  assert.equal(maxTab?.fasterCount, 1);

  const matrix = computeScenarioMatrix({
    rawSpeed: 152,
    pool: SAMPLE_META_POOL,
    statMode: "champions",
    includeScarfVariants: false,
  });
  assert.equal(matrix.length, 5);
  const tw = matrix.find((m) => m.id === "tailwind");
  assert.equal(tw?.effectiveSpeed, 304);
  assert.equal(tw?.maxBeatCount, 2);
  assert.equal(tw?.metaBeatCount, 4);

  assert.equal(detectSpeedItemMod("讲究围巾"), "scarf");
  // Booster Energy only activates Protosynthesis/Quark Drive ability, not an independent item multiplier
  assert.equal(detectSpeedItemMod("驱劲能量"), "none");
  assert.equal(detectSpeedItemMod("黑色铁球"), "iron_ball");
  assert.equal(detectSpeedAbilityModFromLoadout("驱劲能量", ["古代活性"]), "boost_1_5");
  assert.equal(detectSpeedAbilityModFromLoadout("驱劲能量", ["夸克充能"], "夸克充能"), "boost_1_5");
  assert.equal(detectSpeedAbilityModFromLoadout("驱劲能量", ["威吓"]), "none");
  assert.equal(detectSpeedAbilityModFromLoadout("驱劲能量", ["古代活性"], "叶绿素"), "none");
  assert.equal(detectSpeedAbilityModFromLoadout("讲究围巾", ["古代活性"], "古代活性"), "none");
  assert.equal(detectSpeedAbilities(["叶绿素", "太阳之力"], "加速").map((h) => h.nameZh).join(","), "叶绿素,加速");
  assert.equal(compareSpeeds(100, 100, false), "tie");
  assert.equal(pickRecommendedSpeedNature("up", { atk: 84, spa: 109 }), "胆小");
  assert.deepEqual(formatSpeedPokemonName("巨金怪", "超级巨金怪"), { primary: "超级巨金怪", suffix: "" });
  assert.deepEqual(formatSpeedPokemonName("土地云", "灵兽形态"), { primary: "土地云", suffix: "灵兽形态" });
  assert.deepEqual(formatModifierTags({ tailwind: true, item: "scarf", stage: 1 }, true), [
    "+1速",
    "顺风 ×2",
    "围巾 ×1.5",
    "戏法空间",
  ]);
  assert.deepEqual(formatModifierTags({ ability: "quick_feet", paralyzed: true }, false), [
    "飞毛腿 ×1.5",
    "麻痹（飞毛腿免减速）",
  ]);
  assert.equal(detectSpeedAbilities(["飞毛腿"])[0]?.mod, "quick_feet");

  // Prebuilt benchmark helpers produce identical results to pool-building wrappers
  const prebuilt = {
    meta: buildBenchmarksForTab({ pool: SAMPLE_META_POOL, tab: "meta", statMode: "champions" }),
    max: buildBenchmarksForTab({ pool: SAMPLE_META_POOL, tab: "max", statMode: "champions" }),
    full: buildBenchmarksForTab({ pool: SAMPLE_META_POOL, tab: "full", statMode: "champions" }),
    min: buildBenchmarksForTab({ pool: SAMPLE_META_POOL, tab: "min", statMode: "champions" }),
  };
  assert.deepEqual(
    computeTabCountsFromBenchmarks({ benchmarksByTab: prebuilt, selfEffectiveSpeed: 168 }),
    counts,
  );
  assert.deepEqual(
    evaluateBenchmarksForTab({ tab: "meta", rawItems: prebuilt.meta, selfEffectiveSpeed: 168 }),
    evaluateFocusedTab({ pool: SAMPLE_META_POOL, tab: "meta", selfEffectiveSpeed: 168, statMode: "champions" }),
  );
  const prebuiltNoScarfMeta = buildBenchmarksForTab({
    pool: SAMPLE_META_POOL,
    tab: "meta",
    statMode: "champions",
    includeScarfVariants: false,
  });
  const prebuiltNoScarfMax = buildBenchmarksForTab({
    pool: SAMPLE_META_POOL,
    tab: "max",
    statMode: "champions",
    includeScarfVariants: false,
  });
  assert.deepEqual(
    computeScenarioMatrixFromBenchmarks({
      rawSpeed: 152,
      metaItems: prebuiltNoScarfMeta,
      maxItems: prebuiltNoScarfMax,
    }),
    matrix,
  );
});
