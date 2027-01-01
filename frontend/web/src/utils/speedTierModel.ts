/**
 * Speed Tier & Meta Outspeed Calculation Model
 * 详情页速度线联动对比与多维修正计算引擎（纯函数、零 React 依赖）。
 * 基于 Champions 赛季真实热门配置（性格分布、热门速度 SP、围巾/驱劲/特性占比），
 * 按「热门配置 / 极速线 / 满速线 / 0速线」四个聚焦视角给出清晰结论与最小调速解。
 */
import {
  EV_MAX,
  SP_MAX,
  calcClassicStat,
  calcChampionsStat,
  getNatureMultiplier,
  spToEv,
} from "./statCalcModel.ts";

/* ── Types ── */

export type SpeedStatMode = "classic" | "champions";

/** Four focused user views answering "who do I outspeed?" */
export type SpeedViewTab = "meta" | "max" | "full" | "min";

export type SpeedItemMod = "none" | "scarf" | "booster" | "iron_ball";

export type SpeedAbilityMod = "none" | "double" | "boost_1_5" | "half";

export type SpeedRelation = "faster" | "tie" | "slower";

export interface SpeedSideModifiers {
  stage: number; // -6 .. +6
  tailwind: boolean;
  item: SpeedItemMod;
  ability: SpeedAbilityMod;
  paralyzed: boolean;
}

export interface SpeedMetaSpreadBucket {
  spe: number;
  usage: number;
}

export interface SpeedMetaAbilityShare {
  nameZh: string;
  usage: number;
}

/**
 * Unified opponent entry for speed comparison.
 * When loaded from `/champions/seasons/:id/speed-meta`, `hasMeta` is true and
 * real nature/spread/item/ability distributions are populated.
 * When loaded from fallback `/pokemon?view=table`, `hasMeta` is false and theoretical lines apply.
 */
export interface SpeedPoolEntry {
  key: string;
  pokemonId: number;
  formId?: number;
  dexNumber?: number;
  nameZh: string;
  formName?: string;
  baseSpe: number;
  usageRank?: number;
  imageUrl?: string;
  abilities: string[];
  hiddenAbility?: string;
  hasMeta?: boolean;
  topNature?: string;
  topNatureSpeDir?: "up" | "neutral" | "down";
  plusNaturePct?: number;
  neutralNaturePct?: number;
  minusNaturePct?: number;
  topSpreads?: SpeedMetaSpreadBucket[];
  scarfPct?: number;
  boosterPct?: number;
  ironBallPct?: number;
  speedAbilities?: SpeedMetaAbilityShare[];
  resolvedItemName?: string;
  itemUsagePct?: number;
  isSecondaryForm?: boolean;
}

export interface SpeedAbilityHint {
  nameZh: string;
  mod: SpeedAbilityMod | "stage_plus";
  multiplierLabel: string;
  condition: string;
}

export interface SpeedBenchmarkItem {
  id: string;
  pokemonId: number;
  formId?: number;
  nameZh: string;
  formName?: string;
  imageUrl?: string;
  usageRank?: number;
  baseSpe: number;
  /** Effective speed of this specific opponent build */
  speed: number;
  /** Concise build label: e.g. "极速", "满速", "围巾·极速", "主流 SP12", "无投", "0速" */
  buildLabel: string;
  /** Optional usage share hint, e.g. "68%" or "围巾 31%" */
  usageHint?: string;
  /** Whether this benchmark represents a Choice Scarf / speed-item variant */
  isScarfVariant?: boolean;
  /** Notable active speed ability on this opponent (if high usage) */
  abilityNote?: string;
  /** Mega Stone / Primal Orb name when resolved via held item */
  resolvedItemName?: string;
  isSecondaryForm?: boolean;
  relation: SpeedRelation;
  /** Signed advantage: > 0 means self acts first, < 0 means opponent acts first */
  margin: number;
}

export interface SpeedInvestmentSolution {
  achievable: boolean;
  alreadyBeating: boolean;
  requiredValue: number;
  requiresNatureChange: boolean;
  targetNatureDirection?: "up" | "down";
  requiresZeroIv?: boolean;
  resultingEffectiveSpeed: number;
  resultingRawSpeed: number;
  label: string;
}

export interface SpeedTabCount {
  tab: SpeedViewTab;
  label: string;
  fasterCount: number;
  tieCount: number;
  total: number;
  fasterPct: number;
}

export interface SpeedFocusEvaluation {
  tab: SpeedViewTab;
  total: number;
  fasterCount: number;
  tieCount: number;
  slowerCount: number;
  fasterPct: number;
  /** Opponents currently faster or tied, sorted closest-to-self first */
  nextTargets: SpeedBenchmarkItem[];
  /** Opponents currently beaten by self, sorted closest-to-self (highest watershed) first */
  beaten: SpeedBenchmarkItem[];
  /** Full list sorted in speed order (fastest-first normally, slowest-first in Trick Room) */
  allSorted: SpeedBenchmarkItem[];
}

export interface SpeedScenarioSummary {
  id: string;
  label: string;
  multiplierText: string;
  effectiveSpeed: number;
  metaBeatCount: number;
  metaBeatPct: number;
  metaTotal: number;
  maxBeatCount: number;
  maxBeatPct: number;
  maxTotal: number;
}

/* ── Constants & Metadata ── */

export const SPEED_VIEW_TABS: Array<{ key: SpeedViewTab; label: string; desc: string }> = [
  { key: "meta", label: "热门配置", desc: "按赛季真实 #1 性格与速度分布对比" },
  { key: "max", label: "极速线", desc: "对比环境中真正拉极速（+速满投）的对手" },
  { key: "full", label: "满速线", desc: "对比环境中拉满速（中性满投）的对手" },
  { key: "min", label: "0速线", desc: "对比低速 / 减性格 0速对手（适配戏法空间）" },
];

export const DEFAULT_SPEED_MODIFIERS: SpeedSideModifiers = {
  stage: 0,
  tailwind: false,
  item: "none",
  ability: "none",
  paralyzed: false,
};

const SPEED_ABILITY_LOOKUP: Record<string, Omit<SpeedAbilityHint, "nameZh">> = {
  叶绿素: { mod: "double", multiplierLabel: "×2", condition: "晴天" },
  悠游自如: { mod: "double", multiplierLabel: "×2", condition: "雨天" },
  拨沙: { mod: "double", multiplierLabel: "×2", condition: "沙暴" },
  拨雪: { mod: "double", multiplierLabel: "×2", condition: "雪天" },
  冲浪之尾: { mod: "double", multiplierLabel: "×2", condition: "电气场地" },
  轻装: { mod: "double", multiplierLabel: "×2", condition: "失去道具" },
  飞毛腿: { mod: "boost_1_5", multiplierLabel: "×1.5", condition: "异常状态" },
  古代活性: { mod: "boost_1_5", multiplierLabel: "×1.5", condition: "晴天/驱劲" },
  夸克充能: { mod: "boost_1_5", multiplierLabel: "×1.5", condition: "电场/驱劲" },
  慢启动: { mod: "half", multiplierLabel: "×0.5", condition: "前5回合" },
  加速: { mod: "stage_plus", multiplierLabel: "+1/回合", condition: "回合末" },
};

const IRON_BALL_LIKE_ITEMS = new Set([
  "黑色铁球",
  "矫正背心",
  "力量负重",
  "力量护腕",
  "力量腰带",
  "力量镜",
  "力量束带",
  "力量护踝",
]);

/* ── Ability & Item Detection ── */

export function detectSpeedAbilities(abilities: string[] = [], hiddenAbility?: string): SpeedAbilityHint[] {
  const seen = new Set<string>();
  const hints: SpeedAbilityHint[] = [];
  const all = hiddenAbility ? [...abilities, hiddenAbility] : abilities;
  for (const name of all) {
    const trimmed = (name || "").trim();
    if (!trimmed || seen.has(trimmed)) continue;
    const hit = SPEED_ABILITY_LOOKUP[trimmed];
    if (hit) {
      seen.add(trimmed);
      hints.push({ nameZh: trimmed, ...hit });
    }
  }
  return hints;
}

export function detectSpeedItemMod(itemName?: string): SpeedItemMod {
  const name = (itemName || "").trim();
  if (!name) return "none";
  if (name === "讲究围巾") return "scarf";
  if (name === "驱劲能量") return "booster";
  if (IRON_BALL_LIKE_ITEMS.has(name)) return "iron_ball";
  return "none";
}

/* ── Core Mainline Speed Math ── */

// Mainline Gen 7+ / Champions chains 4096-fixed-point multipliers with half-up
// rounding on the intermediate chain and pokeRound (half-down at exact 0.5) at the end.
function chainMod4096(current: number, next: number): number {
  return (current * next + 2048) >> 12;
}

function pokeRound4096(value: number, mod: number): number {
  return Math.floor((value * mod + 2047) / 4096);
}

/**
 * Apply battle speed modifiers (stat stage, ability, item, tailwind, paralysis) to a raw Speed stat.
 */
export function applySpeedModifiers(rawSpeed: number, mods: Partial<SpeedSideModifiers> = {}): number {
  if (!Number.isFinite(rawSpeed) || rawSpeed <= 0) return 0;

  const stage = Math.max(-6, Math.min(6, Math.trunc(mods.stage ?? 0)));
  let staged = rawSpeed;
  if (stage > 0) {
    staged = Math.floor((rawSpeed * (2 + stage)) / 2);
  } else if (stage < 0) {
    staged = Math.floor((rawSpeed * 2) / (2 - stage));
  }

  let mod = 4096;
  switch (mods.ability) {
    case "double":
      mod = chainMod4096(mod, 8192);
      break;
    case "boost_1_5":
      mod = chainMod4096(mod, 6144);
      break;
    case "half":
      mod = chainMod4096(mod, 2048);
      break;
    default:
      break;
  }

  switch (mods.item) {
    case "scarf":
    case "booster":
      mod = chainMod4096(mod, 6144);
      break;
    case "iron_ball":
      mod = chainMod4096(mod, 2048);
      break;
    default:
      break;
  }

  if (mods.tailwind) {
    mod = chainMod4096(mod, 8192);
  }

  if (mods.paralyzed) {
    mod = chainMod4096(mod, 2048);
  }

  const effective = mod === 4096 ? staged : pokeRound4096(staged, mod);
  return Math.max(1, effective);
}

export function compareSpeeds(
  selfSpeed: number,
  targetSpeed: number,
  trickRoom = false,
): SpeedRelation {
  if (selfSpeed === targetSpeed) return "tie";
  if (trickRoom) {
    return selfSpeed < targetSpeed ? "faster" : "slower";
  }
  return selfSpeed > targetSpeed ? "faster" : "slower";
}

function calcStatFromDirectionAndSp(
  baseSpe: number,
  speSp: number,
  dir: "up" | "neutral" | "down",
  statMode: SpeedStatMode,
  level: number,
): number {
  const nature = dir === "up" ? "爽朗" : dir === "down" ? "勇敢" : "认真";
  if (statMode === "champions") {
    return calcChampionsStat(baseSpe, speSp, nature, "spe");
  }
  const iv = dir === "down" && speSp === 0 ? 0 : 31;
  const ev = spToEv(speSp);
  return calcClassicStat(baseSpe, iv, ev, level, nature, "spe");
}

function formatBuildLabel(dir: "up" | "neutral" | "down", speSp: number, statMode: SpeedStatMode): string {
  if (speSp >= 30 && dir === "up") return "极速";
  if (speSp >= 30 && dir === "neutral") return "满速";
  if (speSp === 0 && dir === "down") return "0速";
  if (speSp === 0 && dir === "neutral") return "无投";
  const unit = statMode === "champions" ? `SP${speSp}` : `EV${spToEv(speSp)}`;
  if (dir === "up") return `+速 ${unit}`;
  if (dir === "down") return `-速 ${unit}`;
  return `主流 ${unit}`;
}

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
}): Omit<SpeedBenchmarkItem, "relation" | "margin">[] {
  const oppBaseMods: Partial<SpeedSideModifiers> = oppTailwind ? { tailwind: true } : {};
  const items: Omit<SpeedBenchmarkItem, "relation" | "margin">[] = [];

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

/**
 * Evaluate a single focused tab against the user's current effective speed.
 * Splits into `nextTargets` (closest faster/tied opponents) and `beaten` (watershed-first beaten opponents).
 */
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
  return SPEED_VIEW_TABS.map(({ key, label }) => {
    const res = evaluateFocusedTab({
      pool,
      tab: key,
      selfEffectiveSpeed,
      statMode,
      level,
      trickRoom,
      onlyMetaRelevant,
      includeScarfVariants,
      oppTailwind,
    });
    return {
      tab: key,
      label,
      fasterCount: res.fasterCount,
      tieCount: res.tieCount,
      total: res.total,
      fasterPct: res.fasterPct,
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
  const scenarios: Array<{ id: string; label: string; multiplierText: string; mods: Partial<SpeedSideModifiers> }> = [
    { id: "base", label: "常态", multiplierText: "×1", mods: {} },
    { id: "minus1", label: "冻风 -1", multiplierText: "×0.67", mods: { stage: -1 } },
    { id: "plus1", label: "围巾 / +1", multiplierText: "×1.5", mods: { item: "scarf" } },
    { id: "tailwind", label: "顺风 / 2×特性", multiplierText: "×2", mods: { tailwind: true } },
    { id: "tw_scarf", label: "顺风 + 围巾", multiplierText: "×3", mods: { tailwind: true, item: "scarf" } },
  ];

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
 * Solve the minimum EV (classic, step 4) or SP (champions, step 1) required to beat
 * `targetEffectiveSpeed` under the current battle modifiers.
 */
export function solveMinSpeedInvestment({
  baseSpe,
  statMode,
  level = 50,
  currentNature,
  currentIv = 31,
  currentValue,
  selfMods = DEFAULT_SPEED_MODIFIERS,
  targetEffectiveSpeed,
  trickRoom = false,
}: {
  baseSpe: number;
  statMode: SpeedStatMode;
  level?: number;
  currentNature: string;
  currentIv?: number;
  currentValue: number;
  selfMods?: Partial<SpeedSideModifiers>;
  targetEffectiveSpeed: number;
  trickRoom?: boolean;
}): SpeedInvestmentSolution {
  const calcRaw = (val: number, nature: string, iv = currentIv) =>
    statMode === "champions"
      ? calcChampionsStat(baseSpe, val, nature, "spe")
      : calcClassicStat(baseSpe, iv, val, level, nature, "spe");

  const currentRaw = calcRaw(currentValue, currentNature);
  const currentEff = applySpeedModifiers(currentRaw, selfMods);
  const unitLabel = statMode === "champions" ? "SP" : "EV";
  const maxVal = statMode === "champions" ? SP_MAX : EV_MAX;
  const step = statMode === "champions" ? 1 : 4;

  if (compareSpeeds(currentEff, targetEffectiveSpeed, trickRoom) === "faster") {
    return {
      achievable: true,
      alreadyBeating: true,
      requiredValue: currentValue,
      requiresNatureChange: false,
      resultingEffectiveSpeed: currentEff,
      resultingRawSpeed: currentRaw,
      label: "已超车",
    };
  }

  const natMult = getNatureMultiplier(currentNature, "spe");

  if (!trickRoom) {
    for (let v = 0; v <= maxVal; v += step) {
      const raw = calcRaw(v, currentNature);
      const eff = applySpeedModifiers(raw, selfMods);
      if (eff > targetEffectiveSpeed) {
        const delta = v - currentValue;
        const label = delta > 0 ? `+${delta} ${unitLabel} (→${v})` : `需 ${unitLabel} ${v}`;
        return {
          achievable: true,
          alreadyBeating: false,
          requiredValue: v,
          requiresNatureChange: false,
          resultingEffectiveSpeed: eff,
          resultingRawSpeed: raw,
          label,
        };
      }
    }

    if (natMult < 1.1) {
      for (let v = 0; v <= maxVal; v += step) {
        const raw = calcRaw(v, "爽朗");
        const eff = applySpeedModifiers(raw, selfMods);
        if (eff > targetEffectiveSpeed) {
          return {
            achievable: true,
            alreadyBeating: false,
            requiredValue: v,
            requiresNatureChange: true,
            targetNatureDirection: "up",
            resultingEffectiveSpeed: eff,
            resultingRawSpeed: raw,
            label: `加速+${unitLabel}${v}`,
          };
        }
      }
    }

    const maxPossibleRaw = calcRaw(maxVal, "爽朗");
    const maxPossibleEff = applySpeedModifiers(maxPossibleRaw, selfMods);
    return {
      achievable: false,
      alreadyBeating: false,
      requiredValue: maxVal,
      requiresNatureChange: natMult < 1.1,
      resultingEffectiveSpeed: maxPossibleEff,
      resultingRawSpeed: maxPossibleRaw,
      label: "需顺风/围巾",
    };
  }

  // Trick Room: want strictly slower than targetEffectiveSpeed
  for (let v = maxVal; v >= 0; v -= step) {
    const raw = calcRaw(v, currentNature);
    const eff = applySpeedModifiers(raw, selfMods);
    if (eff < targetEffectiveSpeed) {
      return {
        achievable: true,
        alreadyBeating: false,
        requiredValue: v,
        requiresNatureChange: false,
        resultingEffectiveSpeed: eff,
        resultingRawSpeed: raw,
        label: `降至 ${unitLabel}${v}`,
      };
    }
  }

  if (natMult > 0.9) {
    for (let v = maxVal; v >= 0; v -= step) {
      const raw = calcRaw(v, "勇敢");
      const eff = applySpeedModifiers(raw, selfMods);
      if (eff < targetEffectiveSpeed) {
        return {
          achievable: true,
          alreadyBeating: false,
          requiredValue: v,
          requiresNatureChange: true,
          targetNatureDirection: "down",
          resultingEffectiveSpeed: eff,
          resultingRawSpeed: raw,
          label: `减性格+${unitLabel}${v}`,
        };
      }
    }
  }

  if (statMode === "classic" && currentIv > 0) {
    const raw = calcRaw(0, "勇敢", 0);
    const eff = applySpeedModifiers(raw, selfMods);
    if (eff < targetEffectiveSpeed) {
      return {
        achievable: true,
        alreadyBeating: false,
        requiredValue: 0,
        requiresNatureChange: natMult > 0.9,
        targetNatureDirection: natMult > 0.9 ? "down" : undefined,
        requiresZeroIv: true,
        resultingEffectiveSpeed: eff,
        resultingRawSpeed: raw,
        label: "0速(0IV减性格)",
      };
    }
  }

  const minRaw = calcRaw(0, "勇敢", statMode === "classic" ? 0 : 31);
  const minEff = applySpeedModifiers(minRaw, selfMods);
  return {
    achievable: false,
    alreadyBeating: false,
    requiredValue: 0,
    requiresNatureChange: natMult > 0.9,
    resultingEffectiveSpeed: minEff,
    resultingRawSpeed: minRaw,
    label: "空间下仍偏快",
  };
}

export function pickRecommendedSpeedNature(
  direction: "up" | "down",
  baseStats?: { atk?: number; spa?: number },
): string {
  const isSpecial = (baseStats?.spa ?? 0) > (baseStats?.atk ?? 0);
  if (direction === "up") {
    return isSpecial ? "胆小" : "爽朗";
  }
  return isSpecial ? "冷静" : "勇敢";
}

/**
 * Format species + form name cleanly without duplication
 * (e.g. "巨金怪" + "超级巨金怪" -> { primary: "超级巨金怪", suffix: "" };
 *       "土地云" + "灵兽形态"   -> { primary: "土地云", suffix: "灵兽形态" }).
 */
export function formatSpeedPokemonName(nameZh: string, formName?: string): { primary: string; suffix: string } {
  const form = (formName || "").trim();
  if (!form || form === nameZh) return { primary: nameZh, suffix: "" };
  if (form.includes(nameZh)) return { primary: form, suffix: "" };
  return { primary: nameZh, suffix: form };
}

export function formatModifierTags(mods: Partial<SpeedSideModifiers>, trickRoom = false): string[] {
  const tags: string[] = [];
  const stage = Math.trunc(mods.stage ?? 0);
  if (stage !== 0) tags.push(stage > 0 ? `+${stage}速` : `${stage}速`);
  if (mods.tailwind) tags.push("顺风 ×2");
  if (mods.item === "scarf") tags.push("围巾 ×1.5");
  else if (mods.item === "booster") tags.push("驱劲 ×1.5");
  else if (mods.item === "iron_ball") tags.push("铁球 ×0.5");
  if (mods.ability === "double") tags.push("特性 ×2");
  else if (mods.ability === "boost_1_5") tags.push("特性 ×1.5");
  else if (mods.ability === "half") tags.push("慢启动 ×0.5");
  if (mods.paralyzed) tags.push("麻痹 ×0.5");
  if (trickRoom) tags.push("戏法空间");
  return tags;
}
