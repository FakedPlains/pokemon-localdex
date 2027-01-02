/**
 * Speed Tier Core Math, Types, Detection & Investment Solver
 * 正作速度修正（4096 定点链式倍率 + 麻痹后置折半 + 飞毛腿免疫）、特性/道具识别与最小 EV/SP 反推（纯函数、零 React 依赖）。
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

export type SpeedItemMod = "none" | "scarf" | "iron_ball";

export type SpeedAbilityMod = "none" | "double" | "boost_1_5" | "quick_feet" | "half";

export type RawSpeedBenchmark = Omit<SpeedBenchmarkItem, "relation" | "margin">;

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
  飞毛腿: { mod: "quick_feet", multiplierLabel: "×1.5", condition: "异常状态（免麻痹减速）" },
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

const BOOSTER_TRIGGERED_ABILITIES = new Set(["古代活性", "夸克充能"]);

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
  if (IRON_BALL_LIKE_ITEMS.has(name)) return "iron_ball";
  return "none";
}

/**
 * Booster Energy (驱劲能量) is not a standalone item speed multiplier in mainline / Champions;
 * it only activates Protosynthesis (古代活性) or Quark Drive (夸克充能) for a single ×1.5 boost.
 * Returns "boost_1_5" only when the loadout holds Booster Energy and the active/species ability matches.
 */
export function detectSpeedAbilityModFromLoadout(
  loadoutItemName?: string,
  formAbilities: string[] = [],
  loadoutAbilityName?: string,
): SpeedAbilityMod {
  if ((loadoutItemName || "").trim() !== "驱劲能量") return "none";
  const selectedAbility = (loadoutAbilityName || "").trim();
  if (selectedAbility) {
    return BOOSTER_TRIGGERED_ABILITIES.has(selectedAbility) ? "boost_1_5" : "none";
  }
  return formAbilities.some((name) => BOOSTER_TRIGGERED_ABILITIES.has((name || "").trim()))
    ? "boost_1_5"
    : "none";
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
    case "quick_feet":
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

  let effective = mod === 4096 ? staged : pokeRound4096(staged, mod);

  // Mainline Gen 7+ / Champions applies paralysis halving as an independent floor(speed / 2)
  // step AFTER the 4096 fixed-point chain, and Quick Feet (飞毛腿) ignores the paralysis penalty.
  if (mods.paralyzed && mods.ability !== "quick_feet") {
    effective = Math.floor(effective / 2);
  }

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

export function calcStatFromDirectionAndSp(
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

export function formatBuildLabel(dir: "up" | "neutral" | "down", speSp: number, statMode: SpeedStatMode): string {
  if (speSp >= 30 && dir === "up") return "极速";
  if (speSp >= 30 && dir === "neutral") return "满速";
  if (speSp === 0 && dir === "down") return "0速";
  if (speSp === 0 && dir === "neutral") return "无投";
  const unit = statMode === "champions" ? `SP${speSp}` : `EV${spToEv(speSp)}`;
  if (dir === "up") return `+速 ${unit}`;
  if (dir === "down") return `-速 ${unit}`;
  return `主流 ${unit}`;
}

/* ── Minimum EV / SP Solver ── */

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

  // Trick Room: want strictly slower than targetEffectiveSpeed.
  // Anchor the scan at currentValue so keeping the current nature only trims Speed investment.
  const trStart = Math.floor(Math.min(maxVal, Math.max(0, currentValue)) / step) * step;
  for (let v = trStart; v >= 0; v -= step) {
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

  // Switching to a -Speed nature (0.9x) for Trick Room always evaluates v = 0:
  // speed is monotonic in v, so if 0 investment fails no v > 0 can succeed, and
  // investing EV/SP into a 0.9x Speed stat would steal points from other stats.
  if (natMult > 0.9) {
    const raw = calcRaw(0, "勇敢");
    const eff = applySpeedModifiers(raw, selfMods);
    if (eff < targetEffectiveSpeed) {
      return {
        achievable: true,
        alreadyBeating: false,
        requiredValue: 0,
        requiresNatureChange: true,
        targetNatureDirection: "down",
        resultingEffectiveSpeed: eff,
        resultingRawSpeed: raw,
        label: currentValue > 0 ? `减性格+${unitLabel}0` : "改减性格",
      };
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
  else if (mods.item === "iron_ball") tags.push("铁球 ×0.5");
  if (mods.ability === "double") tags.push("特性 ×2");
  else if (mods.ability === "boost_1_5") tags.push("特性 ×1.5");
  else if (mods.ability === "quick_feet") tags.push("飞毛腿 ×1.5");
  else if (mods.ability === "half") tags.push("慢启动 ×0.5");
  if (mods.paralyzed) {
    tags.push(mods.ability === "quick_feet" ? "麻痹（飞毛腿免减速）" : "麻痹 ×0.5");
  }
  if (trickRoom) tags.push("戏法空间");
  return tags;
}
