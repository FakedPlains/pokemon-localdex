/**
 * Speed Tier Meta Benchmarks, Tab Evaluations & Multi-Scenario Matrix
 * 基于 Champions 赛季真实热门配置的四视角基准构建、聚焦分水岭评估与多场景控速矩阵（纯函数、零 React 依赖）。
 */
import { SP_MAX } from "./statCalcModel.ts";
import {
  SPEED_VIEW_TABS,
  applySpeedModifiers,
  calcStatFromDirectionAndSp,
  compareSpeeds,
  formatBuildLabel,
  type RawSpeedBenchmark,
  type SpeedBenchmarkItem,
  type SpeedFocusEvaluation,
  type SpeedPoolEntry,
  type SpeedScenarioSummary,
  type SpeedSideModifiers,
  type SpeedStatMode,
  type SpeedTabCount,
  type SpeedViewTab,
} from "./speedTierMath.ts";

/* ── Meta Relevance Predicates ── */

/** Whether this Pokémon realistically runs a +Speed max-investment build in the meta */
export function isMetaMaxSpeedCandidate(entry: SpeedPoolEntry): boolean {
  if (!entry.hasMeta) return true;
  const plusPct = entry.plusNaturePct ?? 0;
  const hasHighSp = (entry.topSpreads || []).some((s) => s.spe >= 28);
  const hasAnySpeedSp = (entry.topSpreads || []).some((s) => s.spe >= 20);
  if (plusPct >= 15 && hasAnySpeedSp) return true;
  if (entry.topNatureSpeDir === "up") return true;
  if (plusPct >= 8 && hasHighSp) return true;
  return false;
}

/** Whether this Pokémon realistically invests meaningful neutral Speed in the meta */
export function isMetaFullSpeedCandidate(entry: SpeedPoolEntry): boolean {
  if (!entry.hasMeta) return true;
  const hasHighSp = (entry.topSpreads || []).some((s) => s.spe >= 24);
  const neutralPct = entry.neutralNaturePct ?? 0;
  if (neutralPct >= 15 && hasHighSp) return true;
  if (entry.topNatureSpeDir === "neutral" && (entry.topSpreads?.[0]?.spe ?? 0) >= 20) return true;
  // Also include fast neutral/plus hybrids that sometimes run neutral max
  if (hasHighSp && (entry.minusNaturePct ?? 0) < 50) return true;
  return false;
}

/** Whether this Pokémon realistically runs 0-Speed or low/uninvested speed in the meta */
export function isMetaMinSpeedCandidate(entry: SpeedPoolEntry): boolean {
  if (!entry.hasMeta) return entry.baseSpe <= 75;
  const minusPct = entry.minusNaturePct ?? 0;
  const topSp = entry.topSpreads?.[0]?.spe ?? 0;
  if (minusPct >= 10) return true;
  if (entry.topNatureSpeDir === "down") return true;
  if (topSp <= 4 && entry.baseSpe <= 85) return true;
  return false;
}

/* ── Benchmark List Builders ── */

export function buildBenchmarksForTab({
  pool,
  tab,
  statMode,
  level = 50,
  onlyMetaRelevant = true,
  includeScarfVariants = true,
  oppTailwind = false,
}: {
  pool: SpeedPoolEntry[];
  tab: SpeedViewTab;
  statMode: SpeedStatMode;
  level?: number;
  onlyMetaRelevant?: boolean;
  includeScarfVariants?: boolean;
  oppTailwind?: boolean;
}): RawSpeedBenchmark[] {
  const oppBaseMods: Partial<SpeedSideModifiers> = oppTailwind ? { tailwind: true } : {};
  const items: RawSpeedBenchmark[] = [];

  for (const entry of pool) {
    const topAbility = entry.speedAbilities?.[0];
    const abilityNote = topAbility && topAbility.usage >= 15
      ? `${topAbility.nameZh} ${Math.round(topAbility.usage)}%`
      : undefined;

    if (tab === "meta") {
      // Real #1 mainstream speed build from usage data (or fallback to full/max when no meta)
      const dir: "up" | "neutral" | "down" = entry.hasMeta
        ? (entry.topNatureSpeDir || "neutral")
        : (entry.baseSpe >= 95 ? "up" : entry.baseSpe <= 55 ? "down" : "neutral");
      const topSpread = entry.topSpreads?.[0];
      const speSp = entry.hasMeta && topSpread !== undefined
        ? topSpread.spe
        : (entry.baseSpe >= 75 ? SP_MAX : 0);

      const raw = calcStatFromDirectionAndSp(entry.baseSpe, speSp, dir, statMode, level);
      const baseLabel = formatBuildLabel(dir, speSp, statMode);
      const scarfPct = entry.scarfPct ?? 0;
      const isPrimaryScarf = scarfPct >= 45;

      const mainSpeed = applySpeedModifiers(raw, {
        ...oppBaseMods,
        item: isPrimaryScarf ? "scarf" : "none",
      });

      const shareHint = isPrimaryScarf
        ? `围巾 ${Math.round(scarfPct)}%`
        : entry.isSecondaryForm && entry.itemUsagePct
          ? `Mega ${Math.round(entry.itemUsagePct)}%`
          : topSpread && topSpread.usage > 0
            ? `${Math.round(topSpread.usage)}%`
            : undefined;

      items.push({
        id: `${entry.key}:meta`,
        pokemonId: entry.pokemonId,
        formId: entry.formId,
        nameZh: entry.nameZh,
        formName: entry.formName,
        imageUrl: entry.imageUrl,
        usageRank: entry.usageRank,
        baseSpe: entry.baseSpe,
        speed: mainSpeed,
        buildLabel: isPrimaryScarf ? `围巾·${baseLabel}` : baseLabel,
        usageHint: shareHint,
        isScarfVariant: isPrimaryScarf,
        abilityNote,
        resolvedItemName: entry.resolvedItemName,
        isSecondaryForm: entry.isSecondaryForm,
      });

      // When Choice Scarf is a secondary popular set (15%..44%), surface it as a distinct benchmark
      if (includeScarfVariants && !isPrimaryScarf && scarfPct >= 15) {
        const scarfDir: "up" | "neutral" = (entry.plusNaturePct ?? 0) >= 25 ? "up" : "neutral";
        const scarfRaw = calcStatFromDirectionAndSp(entry.baseSpe, SP_MAX, scarfDir, statMode, level);
        items.push({
          id: `${entry.key}:scarf`,
          pokemonId: entry.pokemonId,
          formId: entry.formId,
          nameZh: entry.nameZh,
          formName: entry.formName,
          imageUrl: entry.imageUrl,
          usageRank: entry.usageRank,
          baseSpe: entry.baseSpe,
          speed: applySpeedModifiers(scarfRaw, { ...oppBaseMods, item: "scarf" }),
          buildLabel: scarfDir === "up" ? "围巾·极速" : "围巾·满速",
          usageHint: `围巾 ${Math.round(scarfPct)}%`,
          isScarfVariant: true,
          abilityNote,
        });
      }
      continue;
    }

    if (tab === "max") {
      if (onlyMetaRelevant && !isMetaMaxSpeedCandidate(entry)) continue;
      const raw = calcStatFromDirectionAndSp(entry.baseSpe, SP_MAX, "up", statMode, level);
      const plusPct = entry.plusNaturePct ?? 0;
      items.push({
        id: `${entry.key}:max`,
        pokemonId: entry.pokemonId,
        formId: entry.formId,
        nameZh: entry.nameZh,
        formName: entry.formName,
        imageUrl: entry.imageUrl,
        usageRank: entry.usageRank,
        baseSpe: entry.baseSpe,
        speed: applySpeedModifiers(raw, oppBaseMods),
        buildLabel: "极速",
        usageHint: entry.hasMeta && plusPct > 0 ? `+速 ${Math.round(plusPct)}%` : undefined,
        abilityNote,
        resolvedItemName: entry.resolvedItemName,
        isSecondaryForm: entry.isSecondaryForm,
      });
      continue;
    }

    if (tab === "full") {
      if (onlyMetaRelevant && !isMetaFullSpeedCandidate(entry)) continue;
      const raw = calcStatFromDirectionAndSp(entry.baseSpe, SP_MAX, "neutral", statMode, level);
      const neutralPct = entry.neutralNaturePct ?? 0;
      items.push({
        id: `${entry.key}:full`,
        pokemonId: entry.pokemonId,
        formId: entry.formId,
        nameZh: entry.nameZh,
        formName: entry.formName,
        imageUrl: entry.imageUrl,
        usageRank: entry.usageRank,
        baseSpe: entry.baseSpe,
        speed: applySpeedModifiers(raw, oppBaseMods),
        buildLabel: "满速",
        usageHint: entry.hasMeta && neutralPct > 0 ? `中性 ${Math.round(neutralPct)}%` : undefined,
        abilityNote,
        resolvedItemName: entry.resolvedItemName,
        isSecondaryForm: entry.isSecondaryForm,
      });
      continue;
    }

    // tab === "min"
    if (onlyMetaRelevant && !isMetaMinSpeedCandidate(entry)) continue;
    const minusPct = entry.minusNaturePct ?? 0;
    const useMinus = !entry.hasMeta || minusPct >= 10 || entry.topNatureSpeDir === "down";
    const dir: "down" | "neutral" = useMinus ? "down" : "neutral";
    const raw = calcStatFromDirectionAndSp(entry.baseSpe, 0, dir, statMode, level);
    items.push({
      id: `${entry.key}:min`,
      pokemonId: entry.pokemonId,
      formId: entry.formId,
      nameZh: entry.nameZh,
      formName: entry.formName,
      imageUrl: entry.imageUrl,
      usageRank: entry.usageRank,
      baseSpe: entry.baseSpe,
      speed: applySpeedModifiers(raw, oppBaseMods),
      buildLabel: useMinus ? "0速" : "无投",
      usageHint: entry.hasMeta && minusPct >= 10 ? `-速 ${Math.round(minusPct)}%` : undefined,
      abilityNote,
      resolvedItemName: entry.resolvedItemName,
      isSecondaryForm: entry.isSecondaryForm,
    });
  }

  return items;
}

/* ── Focused Tab Evaluation & Multi-Scenario Control Matrix ── */

/**
 * Evaluate a single focused tab against the user's current effective speed.
 * Splits into `nextTargets` (closest faster/tied opponents) and `beaten` (watershed-first beaten opponents).
 */
export function evaluateBenchmarksForTab({
  tab,
  rawItems,
  selfEffectiveSpeed,
  trickRoom = false,
}: {
  tab: SpeedViewTab;
  rawItems: readonly RawSpeedBenchmark[];
  selfEffectiveSpeed: number;
  trickRoom?: boolean;
}): SpeedFocusEvaluation {
  let fasterCount = 0;
  let tieCount = 0;
  let slowerCount = 0;

  const evaluated: SpeedBenchmarkItem[] = rawItems.map((item) => {
    const relation = compareSpeeds(selfEffectiveSpeed, item.speed, trickRoom);
    if (relation === "faster") fasterCount += 1;
    else if (relation === "tie") tieCount += 1;
    else slowerCount += 1;
    const margin = trickRoom ? item.speed - selfEffectiveSpeed : selfEffectiveSpeed - item.speed;
    return { ...item, relation, margin };
  });

  // Speed order: fastest-first in normal room, slowest-first in Trick Room
  evaluated.sort((a, b) => {
    if (a.speed !== b.speed) return trickRoom ? a.speed - b.speed : b.speed - a.speed;
    return (a.usageRank ?? 9999) - (b.usageRank ?? 9999);
  });

  // Closest threats above/tied with self: smallest deficit (abs(margin)) first, then higher usage rank
  const nextTargets = evaluated
    .filter((item) => item.relation !== "faster")
    .sort((a, b) => {
      const da = Math.abs(a.margin);
      const db = Math.abs(b.margin);
      if (da !== db) return da - db;
      return (a.usageRank ?? 9999) - (b.usageRank ?? 9999);
    });

  // Beaten opponents: smallest positive margin first (most meaningful watershed opponents first!)
  const beaten = evaluated
    .filter((item) => item.relation === "faster")
    .sort((a, b) => {
      if (a.margin !== b.margin) return a.margin - b.margin;
      return (a.usageRank ?? 9999) - (b.usageRank ?? 9999);
    });

  const total = evaluated.length;
  return {
    tab,
    total,
    fasterCount,
    tieCount,
    slowerCount,
    fasterPct: total > 0 ? Math.round((fasterCount / total) * 100) : 0,
    nextTargets,
    beaten,
    allSorted: evaluated,
  };
}

export function evaluateFocusedTab({
  pool,
  tab,
  selfEffectiveSpeed,
  statMode,
  level = 50,
  trickRoom = false,
  onlyMetaRelevant = true,
  includeScarfVariants = true,
  oppTailwind = false,
}: {
  pool: SpeedPoolEntry[];
  tab: SpeedViewTab;
  selfEffectiveSpeed: number;
  statMode: SpeedStatMode;
  level?: number;
  trickRoom?: boolean;
  onlyMetaRelevant?: boolean;
  includeScarfVariants?: boolean;
  oppTailwind?: boolean;
}): SpeedFocusEvaluation {
  const rawItems = buildBenchmarksForTab({
    pool,
    tab,
    statMode,
    level,
    onlyMetaRelevant,
    includeScarfVariants,
    oppTailwind,
  });
  return evaluateBenchmarksForTab({ tab, rawItems, selfEffectiveSpeed, trickRoom });
}

/**
 * Compute live summary counts directly from prebuilt per-tab benchmark arrays (O(N), zero sorts/rebuilds).
 */
export function computeTabCountsFromBenchmarks({
  benchmarksByTab,
  selfEffectiveSpeed,
  trickRoom = false,
}: {
  benchmarksByTab: Record<SpeedViewTab, readonly RawSpeedBenchmark[]>;
  selfEffectiveSpeed: number;
  trickRoom?: boolean;
}): SpeedTabCount[] {
  return SPEED_VIEW_TABS.map(({ key, label }) => {
    const rawItems = benchmarksByTab[key] || [];
    let fasterCount = 0;
    let tieCount = 0;
    for (const item of rawItems) {
      const relation = compareSpeeds(selfEffectiveSpeed, item.speed, trickRoom);
      if (relation === "faster") fasterCount += 1;
      else if (relation === "tie") tieCount += 1;
    }
    const total = rawItems.length;
    return {
      tab: key,
      label,
      fasterCount,
      tieCount,
      total,
      fasterPct: total > 0 ? Math.round((fasterCount / total) * 100) : 0,
    };
  });
}

/**
 * Compute live summary counts for all 4 focused tabs so tab badges update smoothly as the slider moves.
 */
export function computeAllTabCounts({
  pool,
  selfEffectiveSpeed,
  statMode,
  level = 50,
  trickRoom = false,
  onlyMetaRelevant = true,
  includeScarfVariants = true,
  oppTailwind = false,
}: {
  pool: SpeedPoolEntry[];
  selfEffectiveSpeed: number;
  statMode: SpeedStatMode;
  level?: number;
  trickRoom?: boolean;
  onlyMetaRelevant?: boolean;
  includeScarfVariants?: boolean;
  oppTailwind?: boolean;
}): SpeedTabCount[] {
  const common = {
    pool,
    statMode,
    level,
    onlyMetaRelevant,
    includeScarfVariants,
    oppTailwind,
  };
  const benchmarksByTab: Record<SpeedViewTab, RawSpeedBenchmark[]> = {
    meta: buildBenchmarksForTab({ ...common, tab: "meta" }),
    max: buildBenchmarksForTab({ ...common, tab: "max" }),
    full: buildBenchmarksForTab({ ...common, tab: "full" }),
    min: buildBenchmarksForTab({ ...common, tab: "min" }),
  };
  return computeTabCountsFromBenchmarks({ benchmarksByTab, selfEffectiveSpeed, trickRoom });
}

/**
 * Multi-scenario control matrix computed directly from prebuilt meta/max benchmarks.
 */
export function computeScenarioMatrixFromBenchmarks({
  rawSpeed,
  metaItems,
  maxItems,
  trickRoom = false,
}: {
  rawSpeed: number;
  metaItems: readonly RawSpeedBenchmark[];
  maxItems: readonly RawSpeedBenchmark[];
  trickRoom?: boolean;
}): SpeedScenarioSummary[] {
  const scenarios: Array<{ id: string; label: string; multiplierText: string; mods: Partial<SpeedSideModifiers> }> = [
    { id: "base", label: "常态", multiplierText: "×1", mods: {} },
    { id: "minus1", label: "冻风 -1", multiplierText: "×0.67", mods: { stage: -1 } },
    { id: "plus1", label: "围巾 / +1", multiplierText: "×1.5", mods: { item: "scarf" } },
    { id: "tailwind", label: "顺风 / 2×特性", multiplierText: "×2", mods: { tailwind: true } },
    { id: "tw_scarf", label: "顺风 + 围巾", multiplierText: "×3", mods: { tailwind: true, item: "scarf" } },
  ];

  const metaTotal = metaItems.length;
  const maxTotal = maxItems.length;

  return scenarios.map((sc) => {
    const eff = applySpeedModifiers(rawSpeed, sc.mods);
    let metaBeat = 0;
    for (const item of metaItems) {
      if (compareSpeeds(eff, item.speed, trickRoom) === "faster") metaBeat += 1;
    }
    let maxBeat = 0;
    for (const item of maxItems) {
      if (compareSpeeds(eff, item.speed, trickRoom) === "faster") maxBeat += 1;
    }
    return {
      id: sc.id,
      label: sc.label,
      multiplierText: sc.multiplierText,
      effectiveSpeed: eff,
      metaBeatCount: metaBeat,
      metaBeatPct: metaTotal > 0 ? Math.round((metaBeat / metaTotal) * 100) : 0,
      metaTotal,
      maxBeatCount: maxBeat,
      maxBeatPct: maxTotal > 0 ? Math.round((maxBeat / maxTotal) * 100) : 0,
      maxTotal,
    };
  });
}

/**
 * Multi-scenario control matrix: holds the current raw Speed constant and compares
 * real-meta and meta-max-speed coverage across 5 common battle conditions.
 */
export function computeScenarioMatrix({
  rawSpeed,
  pool,
  statMode,
  level = 50,
  trickRoom = false,
  onlyMetaRelevant = true,
  includeScarfVariants = true,
  oppTailwind = false,
}: {
  rawSpeed: number;
  pool: SpeedPoolEntry[];
  statMode: SpeedStatMode;
  level?: number;
  trickRoom?: boolean;
  onlyMetaRelevant?: boolean;
  includeScarfVariants?: boolean;
  oppTailwind?: boolean;
}): SpeedScenarioSummary[] {
  const metaItems = buildBenchmarksForTab({
    pool,
    tab: "meta",
    statMode,
    level,
    onlyMetaRelevant,
    includeScarfVariants,
    oppTailwind,
  });
  const maxItems = buildBenchmarksForTab({
    pool,
    tab: "max",
    statMode,
    level,
    onlyMetaRelevant,
    includeScarfVariants,
    oppTailwind,
  });

  return computeScenarioMatrixFromBenchmarks({ rawSpeed, metaItems, maxItems, trickRoom });
}
