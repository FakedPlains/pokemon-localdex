import {
  TYPE_ID_BY_NAME,
  STAT_KEYS,
  LEARN_METHOD_LABELS,
  LATEST_MAINLINE_GENERATION,
  typeNameToId,
  typeIdToName,
} from "@pokemon-localdex/store-types/constants";
import type {
  PokemonDetail,
  FormOption,
  StatVariant,
  TypeVariant,
  AbilityVariant,
  AbilityDetail,
  DisplayVariant,
} from "../components/pokedex/types";
import type { ImageAsset } from "@pokemon-localdex/store-types";
import { parseExpandParam as parseExpandParamFromRouter } from "./router.ts";

/* ─── 局部输入类型 ─── */

/** statVariants / typeVariants / abilityVariants 的公共形状（生效世代 + 版本覆盖模型） */
interface GenerationVariant {
  generation?: number;
  gameVersionCode?: string;
}

interface DraftPokemon {
  id?: number | string;
  nameZh?: string;
}

interface DraftMember {
  pokemonId: string;
  nameZh: string;
  configName: string;
  level: number;
  itemId: string;
  abilityId: string;
  nature: string;
  moves: string[];
  ivs: Record<string, number>;
  evs: Record<string, number>;
}

/** 任意带 images / image 字段的对象（预览图取值） */
interface ImageBearer {
  image?: ImageAsset;
  images?: {
    official?: ImageAsset;
    sprite?: ImageAsset;
    shinyOfficial?: ImageAsset;
    shinySprite?: ImageAsset;
    [key: string]: ImageAsset | undefined;
  };
}

interface LearnsetEntryLike {
  learnMethod: string;
  level?: number;
  notes?: string;
}

interface MoveGenerationRecord {
  generation: number;
  [key: string]: unknown;
}

interface MoveLike {
  generations?: MoveGenerationRecord[];
}

export const CHAMPIONS_GENERATION = 99;

/**
 * 格式化世代名称：第 99 世代对应 Pokémon Champions，其余显示「第 N 世代」。
 */
export function formatGenerationLabel(gen: number | string | null | undefined): string {
  const n = Number(gen);
  if (!Number.isFinite(n) || n <= 0) return "";
  return n === CHAMPIONS_GENERATION ? "Champions" : `第 ${n} 世代`;
}

/**
 * 格式化引入世代标签：第 99 世代显示「Champions 引入」，其余显示「第 N 世代引入」。
 */
export function formatIntroducedGeneration(gen: number | string | null | undefined): string {
  const n = Number(gen);
  if (!Number.isFinite(n) || n <= 0) return "";
  return n === CHAMPIONS_GENERATION ? "Champions 引入" : `第 ${n} 世代引入`;
}

/**
 * 从当前路由 query string 中解析 expand 参数（兼容历史 #/moves?expand=123 格式）
 * 用于 /moves?expand=123、/abilities?expand=456 等场景
 */
export function parseExpandParam(): string | null {
  return parseExpandParamFromRouter();
}

export function normalizeTypeName(type: string | null | undefined): string {
  const id = typeNameToId(type);
  return id ? typeIdToName(id) : String(type || "").trim();
}

export function splitTypeNames(type: string | null | undefined): string[] {
  const normalized = normalizeTypeName(type);
  if (!normalized) return [];
  if (typeNameToId(normalized)) return [normalized];

  const result: string[] = [];
  let remaining = normalized;
  // 候选名取自 TYPE_ID_BY_NAME 的所有键中的中文属性名，
  // 按长度降序优先匹配长名，避免「飞」误吞「飞行」。
  const candidates = Object.keys(TYPE_ID_BY_NAME)
    .filter((name) => /[\u4e00-\u9fff]/.test(name))
    .sort((a, b) => b.length - a.length);

  while (remaining) {
    const matched = candidates.find((c) => remaining.startsWith(c));
    if (!matched) return [normalized];
    result.push(normalizeTypeName(matched));
    remaining = remaining.slice(matched.length);
  }
  return result;
}

export function getTypeChips(type: string | string[] | null | undefined): string[] {
  if (!type) return [];
  const single = Array.isArray(type) ? type.join("") : type;
  return [...new Set(splitTypeNames(single))];
}

export function createDefaultStats(kind: "iv" | "ev"): Record<string, number> {
  return Object.fromEntries(
    STAT_KEYS.map((key) => [key, kind === "iv" ? 31 : 0])
  );
}

export function createDraftMember(pokemon?: DraftPokemon | null): DraftMember {
  return {
    pokemonId: pokemon?.id ? String(pokemon.id) : "",
    nameZh: pokemon?.nameZh || "",
    configName: "",
    level: 50,
    itemId: "",
    abilityId: "",
    nature: "认真",
    moves: ["", "", "", ""],
    ivs: createDefaultStats("iv"),
    evs: createDefaultStats("ev"),
  };
}

export function getPokemonPreviewImage(pokemon?: ImageBearer | null): ImageAsset | undefined {
  return (
    pokemon?.image ||
    pokemon?.images?.official ||
    pokemon?.images?.sprite ||
    pokemon?.images?.shinyOfficial ||
    pokemon?.images?.shinySprite
  );
}

export function describeLearnsetEntry(entry: LearnsetEntryLike): string {
  const parts: string[] = [];
  const method = LEARN_METHOD_LABELS[entry.learnMethod] || entry.learnMethod;
  if (method) parts.push(method);
  if (entry.level !== undefined) parts.push(`Lv.${entry.level}`);
  if (entry.notes) parts.push(entry.notes);
  return parts.join(" · ");
}

export function resolveMoveGenerationRecord(
  move: MoveLike | null | undefined,
  generation: number | string | null | undefined,
): MoveGenerationRecord | undefined {
  const target = Number(generation || 9);
  const records = [...(move?.generations || [])].sort((a, b) => a.generation - b.generation);
  if (records.length === 0) return undefined;
  const exact = records.find((r) => r.generation === target);
  if (exact) return exact;
  const previous = [...records].reverse().find((r) => r.generation <= target);
  return previous || records[records.length - 1];
}

/**
 * 从形态的 statVariants / typeVariants / abilityVariants 推导可用世代列表。
 *
 * 推导逻辑：
 * - 主系列通用变体（gameVersionCode 为空且 generation < 99）按最小有效世代到最新主系列世代连续展开；
 * - Champions 专属变体（generation === 99）作为独立特殊项追加在末尾，不参与 1..99 连续展开；
 * - 若无任何多变体记录则返回空数组（无需世代切换）。
 */
export function buildPokemonGenerationOptions(detail: PokemonDetail): number[] {
  const forms = detail.forms || [];
  let hasAnyVariant = false;
  let hasBaseline = false;
  let hasChampions = false;
  const mainlineGens: number[] = [];

  const collectVariants = (form: FormOption): GenerationVariant[] => [
    ...(form.statVariants || []),
    ...(form.typeVariants || []),
    ...(form.abilityVariants || []),
  ];

  for (const form of forms) {
    for (const v of collectVariants(form)) {
      hasAnyVariant = true;
      const g = Number(v.generation ?? 0);
      if (g === CHAMPIONS_GENERATION) {
        hasChampions = true;
      } else if (g > 0 && g < CHAMPIONS_GENERATION) {
        mainlineGens.push(g);
      } else if (g === 0) {
        hasBaseline = true;
      }
    }
  }

  if (!hasAnyVariant) return [];

  const result: number[] = [];
  if (mainlineGens.length > 0 || hasBaseline) {
    const min = hasBaseline ? 1 : Math.min(...mainlineGens);
    const max = mainlineGens.length > 0
      ? Math.max(LATEST_MAINLINE_GENERATION, ...mainlineGens)
      : LATEST_MAINLINE_GENERATION;
    for (let g = min; g <= max; g++) result.push(g);
  }
  if (hasChampions) {
    result.push(CHAMPIONS_GENERATION);
  }
  return result;
}

export interface ParsedGenerationSelection {
  generation: number;
  gameVersionCode: string;
}

/**
 * 解析世代/版本复合选择值（兼容纯数字如 `9`/`"99"` 与复合键如 `"8|LA"`/`"9|ZA"`）。
 */
export function parseGenerationSelection(
  raw: number | string | null | undefined,
): ParsedGenerationSelection {
  if (raw == null || raw === "") {
    return { generation: 0, gameVersionCode: "" };
  }
  if (typeof raw === "number") {
    return {
      generation: Number.isFinite(raw) && raw > 0 ? raw : 0,
      gameVersionCode: "",
    };
  }
  const str = String(raw).trim();
  if (!str) return { generation: 0, gameVersionCode: "" };
  const pipeIdx = str.indexOf("|");
  if (pipeIdx >= 0) {
    const genNum = Number(str.slice(0, pipeIdx).trim());
    const ver = str.slice(pipeIdx + 1).trim();
    return {
      generation: Number.isFinite(genNum) && genNum >= 0 ? genNum : 0,
      gameVersionCode: ver,
    };
  }
  const genNum = Number(str);
  return {
    generation: Number.isFinite(genNum) && genNum > 0 ? genNum : 0,
    gameVersionCode: "",
  };
}

/**
 * 根据生效世代与版本覆盖模型（generation + gameVersionCode）从 variants 中选择匹配变体：
 * - 指定非空 `gameVersionCode` 时，优先精确匹配 `(generation, gameVersionCode)` 或同 `gameVersionCode` 覆写，
 *   该维度无对应版本覆写时回退到同世代主系列（或 Champions）；
 * - 未指定 gen 且无版本码时，取主系列（gameVersionCode 为空且 generation < 99）中 generation 最大者；
 * - gen === 99 (Champions) 时，优先匹配 generation === 99，未命中则回退到最新主系列；
 * - 主系列 gen (1..N) 时，取主系列中满足 v.generation <= gen 的最大 generation（生效起点语义）。
 */
function _resolveVariantForGeneration<T extends GenerationVariant>(
  variants: T[] | undefined,
  gen: number,
  gameVersionCode = "",
): T | undefined {
  if (!variants || variants.length === 0) return undefined;

  const isMainline = (v: T) => !v.gameVersionCode && Number(v.generation ?? 0) < CHAMPIONS_GENERATION;
  const mainline = variants
    .filter(isMainline)
    .sort((a, b) => Number(a.generation ?? 0) - Number(b.generation ?? 0));
  const latestMainline = mainline.length > 0 ? mainline[mainline.length - 1] : variants[variants.length - 1];

  const ver = gameVersionCode.trim();
  if (ver) {
    const exactBoth = gen > 0
      ? variants.find((v) => (v.gameVersionCode || "").trim() === ver && Number(v.generation ?? 0) === gen)
      : undefined;
    if (exactBoth) return exactBoth;
    const byVer = variants.find((v) => (v.gameVersionCode || "").trim() === ver);
    if (byVer) return byVer;
    if (ver === "CHAMP" || gen === CHAMPIONS_GENERATION) {
      const champFallback = variants.find((v) => Number(v.generation ?? 0) === CHAMPIONS_GENERATION);
      if (champFallback) return champFallback;
    }
  }

  if (!gen) return latestMainline;

  if (gen === CHAMPIONS_GENERATION) {
    const champExact =
      variants.find((v) => Number(v.generation ?? 0) === CHAMPIONS_GENERATION && v.gameVersionCode === "CHAMP") ||
      variants.find((v) => Number(v.generation ?? 0) === CHAMPIONS_GENERATION);
    return champExact || latestMainline;
  }

  let matched: T | undefined;
  for (const v of mainline) {
    if (Number(v.generation ?? 0) <= gen) {
      matched = v;
    }
  }
  return matched || mainline[0] || latestMainline;
}

export function buildPokemonFormOptions(
  detail: PokemonDetail,
  generation: number | string | null | undefined,
): FormOption[] {
  const forms = detail.forms || [];
  if (forms.length === 0) {
    // Fallback: synthesize a single "default" form from top-level fields
    const fallback: FormOption = {
      id: 0,
      formKey: "default",
      nameZh: detail.nameZh || "普通形态",
      formType: "default",
      isDefault: true,
      category: detail.category,
      heightM: detail.heightM,
      weightKg: detail.weightKg,
      primaryType: detail.primaryType,
      secondaryType: detail.secondaryType,
      abilities: (detail.abilities || []).map((a) => ({ nameZh: a, isHidden: false })),
      baseStats: detail.baseStats,
      images: detail.images || (detail.image ? { official: detail.image } : undefined),
    };
    return [fallback];
  }

  const { generation: gen, gameVersionCode } = parseGenerationSelection(generation);

  // 每个形态只有一条记录，直接映射
  return forms.map((form) => {
    const resolved: FormOption = { ...form, id: form.id };

    // 如果有世代种族值变体，根据当前世代/版本选择
    if (form.statVariants && form.statVariants.length > 0) {
      const sv = _resolveVariantForGeneration<StatVariant>(form.statVariants, gen, gameVersionCode);
      if (sv) resolved.baseStats = sv.baseStats;
    }

    // 如果有世代属性变体，根据当前世代/版本选择
    if (form.typeVariants && form.typeVariants.length > 0) {
      const tv = _resolveVariantForGeneration<TypeVariant>(form.typeVariants, gen, gameVersionCode);
      if (tv) {
        resolved.primaryType = tv.primaryType;
        resolved.secondaryType = tv.secondaryType;
      }
    }

    // 如果有世代特性变体，根据当前世代/版本选择
    if (form.abilityVariants && form.abilityVariants.length > 0) {
      const av = _resolveVariantForGeneration<AbilityVariant>(form.abilityVariants, gen, gameVersionCode);
      if (av) resolved.abilities = av.abilities;
    }

    return resolved;
  });
}

function hasVersionOverrideInDetail(detail: PokemonDetail, versionCode: string): boolean {
  if (!versionCode) return false;
  for (const form of detail.forms || []) {
    const all: GenerationVariant[] = [
      ...(form.statVariants || []),
      ...(form.typeVariants || []),
      ...(form.abilityVariants || []),
    ];
    if (all.some((v) => (v.gameVersionCode || "").trim() === versionCode)) {
      return true;
    }
  }
  return false;
}

export function resolvePokemonDisplayVariant(
  detail: PokemonDetail,
  detailGeneration: number | string | null | undefined,
  detailForm: number | string | null | undefined,
  globalGeneration: number | string | null | undefined,
): DisplayVariant {
  const genOptions = buildPokemonGenerationOptions(detail);
  const parsedRequested = parseGenerationSelection(detailGeneration || globalGeneration);
  let generation: number | undefined;
  let gameVersionCode: string | undefined;

  if (genOptions.length === 0) {
    generation = undefined;
  } else {
    // Default to the latest mainline generation (< 99) so non-Champions views never auto-select Champions (99);
    // fall back to the trailing option only when Champions is the sole available variant.
    const latestMainline = [...genOptions].reverse().find((g) => g < CHAMPIONS_GENERATION);
    const defaultGeneration = latestMainline ?? genOptions[genOptions.length - 1];
    if (parsedRequested.gameVersionCode && hasVersionOverrideInDetail(detail, parsedRequested.gameVersionCode)) {
      gameVersionCode = parsedRequested.gameVersionCode;
      if (parsedRequested.generation > 0 && genOptions.includes(parsedRequested.generation)) {
        generation = parsedRequested.generation;
      } else if (parsedRequested.gameVersionCode === "CHAMP" && genOptions.includes(CHAMPIONS_GENERATION)) {
        generation = CHAMPIONS_GENERATION;
      } else {
        generation = parsedRequested.generation > 0 ? parsedRequested.generation : defaultGeneration;
      }
    } else {
      const requested = parsedRequested.generation;
      generation = (requested && genOptions.includes(requested)) ? requested : defaultGeneration;
    }
  }

  const formSelectionKey = gameVersionCode
    ? `${generation ?? 0}|${gameVersionCode}`
    : generation;
  const formOptions = buildPokemonFormOptions(detail, formSelectionKey);
  // detailForm 为数字 formId 或 null；通过 formId 匹配
  const selectedForm = (detailForm != null
    ? formOptions.find((f) => String(f.id) === String(detailForm))
    : null) || formOptions.find((f) => f.isDefault) || formOptions[0];

  const stats = selectedForm.baseStats || detail.baseStats || {};
  const hasOwnTypes = Boolean(selectedForm.primaryType);
  const primaryType = hasOwnTypes ? selectedForm.primaryType : detail.primaryType;
  const secondaryType = hasOwnTypes ? (selectedForm.secondaryType || "") : detail.secondaryType;

  // Build ability info from form's abilities array [{nameZh, isHidden, abilityId?, description?}]
  const formAbilities = selectedForm.abilities || [];
  const hasOwnAbilities = formAbilities.length > 0;
  const normalAbilities = formAbilities.filter((a) => !a.isHidden);
  const hiddenAbilitiesList = formAbilities.filter((a) => a.isHidden);
  const abilityText = normalAbilities.length > 0
    ? normalAbilities.map((a) => a.nameZh).join(" / ")
    : (detail.abilities || []).join(" / ");
  // Only fallback to top-level hiddenAbility when the form has no own abilities data.
  // Mega / Gmax forms define their own abilities array; if it contains no hidden entry
  // that means the form genuinely has no hidden ability — don't inherit the base form's.
  const hiddenAbilityText = hasOwnAbilities
    ? (hiddenAbilitiesList.length > 0 ? hiddenAbilitiesList.map((a) => a.nameZh).join(" / ") : "无")
    : (detail.hiddenAbility || "无");
  // Full abilities array with id & description for tooltip / linking
  const abilitiesDetailed: AbilityDetail[] = hasOwnAbilities
    ? formAbilities
    : (detail.abilities || []).map((name) => ({ nameZh: name, isHidden: false }));

  // Resolve images: form images → top-level image fallback
  const images = selectedForm.images ||
    (detail.image ? { official: detail.image } : null);

  // Resolve form-level metadata (category / height / weight) with species fallback.
  // Gigantamax forms have canonical unknown weight ("???.?kg") and must not inherit base weight.
  const category = selectedForm.category || detail.category;
  const heightM = selectedForm.heightM ?? detail.heightM;
  const isGmax = selectedForm.formCategory === "gigantamax" || selectedForm.formType === "gmax";
  const weightKg = selectedForm.weightKg != null
    ? selectedForm.weightKg
    : (isGmax ? undefined : detail.weightKg);

  return {
    generation,
    gameVersionCode,
    form: selectedForm,
    formOptions,
    generationOptions: genOptions,
    stats,
    images,
    primaryType,
    secondaryType,
    abilityText,
    hiddenAbilityText,
    abilitiesDetailed,
    category,
    heightM,
    weightKg,
  };
}

export interface FormGenerationOption {
  key: string;
  /** Unique selection token passed to onDetailGenerationChange ("9", "99", or "8|LA"). */
  value: string;
  generation: number;
  gameVersionCode?: string;
  targetGen: number;
  label: string;
}

export interface FormGenerationSwitcher {
  changedDimensions: Array<"属性" | "特性" | "种族值">;
  options: FormGenerationOption[];
  activeIndex: number;
}

/**
 * 汇总当前形态在属性 / 特性 / 种族值三个维度上的全部跨世代断点，
 * 生成供 Hero 卡片统一展示的世代切换选项（一处切换同时联动属性、特性、种族值与克制速览）。
 * 支持纯数字世代（如 `9`/`99`）与版本覆写复合值（如 `"8|LA"`）。
 * 若当前形态在三类维度上均无多世代变体，返回 null。
 */
export function buildFormGenerationSwitcher(
  form: FormOption | null | undefined,
  activeGeneration?: number | string,
  activeGameVersionCode?: string,
): FormGenerationSwitcher | null {
  if (!form) return null;

  const changedDimensions: Array<"属性" | "特性" | "种族值"> = [];
  const rawPoints: Array<{ generation: number; gameVersionCode: string }> = [];

  const collect = (dim: "属性" | "特性" | "种族值", variants?: GenerationVariant[]) => {
    if (!variants || variants.length <= 1) return;
    changedDimensions.push(dim);
    for (const v of variants) {
      rawPoints.push({
        generation: Number(v.generation ?? 0),
        gameVersionCode: (v.gameVersionCode || "").trim(),
      });
    }
  };

  collect("属性", form.typeVariants);
  collect("特性", form.abilityVariants);
  collect("种族值", form.statVariants);

  if (changedDimensions.length === 0) return null;

  const dedup = new Map<string, { generation: number; gameVersionCode: string }>();
  for (const pt of rawPoints) {
    const key = `${pt.generation}|${pt.gameVersionCode}`;
    if (!dedup.has(key)) dedup.set(key, pt);
  }

  const mainline = Array.from(dedup.values())
    .filter((pt) => !pt.gameVersionCode && pt.generation < CHAMPIONS_GENERATION)
    .sort((a, b) => a.generation - b.generation);

  const special = Array.from(dedup.values())
    .filter((pt) => pt.generation === CHAMPIONS_GENERATION || Boolean(pt.gameVersionCode))
    .sort((a, b) => {
      if (a.generation === CHAMPIONS_GENERATION && b.generation !== CHAMPIONS_GENERATION) return -1;
      if (b.generation === CHAMPIONS_GENERATION && a.generation !== CHAMPIONS_GENERATION) return 1;
      return a.gameVersionCode.localeCompare(b.gameVersionCode);
    });

  if (mainline.length + special.length <= 1) return null;

  const options: FormGenerationOption[] = [];
  for (let i = 0; i < mainline.length; i++) {
    const v = mainline[i];
    const nextGen = mainline[i + 1]?.generation;
    let label: string;
    if (nextGen === undefined) {
      label = v.generation > 0 ? `第 ${v.generation} 世代起` : "主系列";
    } else if (v.generation <= 0) {
      label = nextGen === 2 ? "第 1 世代" : `第 ${nextGen - 1} 世代及之前`;
    } else if (v.generation === nextGen - 1) {
      label = `第 ${v.generation} 世代`;
    } else {
      label = `第 ${v.generation}–${nextGen - 1} 世代`;
    }
    const targetGen = v.generation > 0 ? v.generation : 1;
    options.push({
      key: `${v.generation}|`,
      value: String(targetGen),
      generation: v.generation,
      targetGen,
      label,
    });
  }

  for (const v of special) {
    const isChamp = v.generation === CHAMPIONS_GENERATION || v.gameVersionCode === "CHAMP";
    const targetGen = isChamp ? CHAMPIONS_GENERATION : (v.generation > 0 ? v.generation : CHAMPIONS_GENERATION);
    options.push({
      key: `${v.generation}|${v.gameVersionCode}`,
      value: isChamp ? String(CHAMPIONS_GENERATION) : `${v.generation}|${v.gameVersionCode}`,
      generation: v.generation,
      gameVersionCode: v.gameVersionCode || undefined,
      targetGen,
      label: isChamp ? "Champions" : v.gameVersionCode,
    });
  }

  const parsedActive = parseGenerationSelection(activeGeneration);
  const resolvedActiveVer = (activeGameVersionCode || parsedActive.gameVersionCode || "").trim();
  const resolvedActiveGen = parsedActive.generation;

  const latestMainlineIdx = mainline.length > 0 ? mainline.length - 1 : options.length - 1;
  let activeIndex = latestMainlineIdx;
  if (resolvedActiveVer) {
    const exactIdx = options.findIndex(
      (o) =>
        (o.gameVersionCode || "") === resolvedActiveVer &&
        (resolvedActiveGen <= 0 || o.generation === resolvedActiveGen),
    );
    const verIdx = exactIdx >= 0
      ? exactIdx
      : options.findIndex((o) => (o.gameVersionCode || "") === resolvedActiveVer);
    activeIndex = verIdx >= 0 ? verIdx : latestMainlineIdx;
  } else if (activeGeneration !== undefined && resolvedActiveGen > 0) {
    if (resolvedActiveGen === CHAMPIONS_GENERATION) {
      const champIdx = options.findIndex((o) => o.generation === CHAMPIONS_GENERATION);
      activeIndex = champIdx >= 0 ? champIdx : latestMainlineIdx;
    } else {
      let bestIdx = -1;
      for (let i = 0; i < mainline.length; i++) {
        if (options[i].generation <= resolvedActiveGen) {
          bestIdx = i;
        }
      }
      activeIndex = bestIdx >= 0 ? bestIdx : latestMainlineIdx;
    }
  }

  return { changedDimensions, options, activeIndex };
}

/**
 * Compute per-stat deltas for the currently active stat variant without mixing mainline
 * snapshots with Champions (gen=99) or version-scoped overrides:
 * - Mainline variant: diffs only against an adjacent mainline variant (previous mainline when
 *   available, otherwise next mainline; returns null if mainline has only 1 snapshot).
 * - Champions / version override: diffs against the latest mainline snapshot (`current - latestMainline`).
 */
export function computeStatVariantDiff(
  statVariants: StatVariant[] | null | undefined,
  activeIndex: number,
): Record<string, number> | null {
  if (!statVariants || statVariants.length <= 1 || activeIndex < 0 || activeIndex >= statVariants.length) {
    return null;
  }
  const active = statVariants[activeIndex];
  if (!active?.baseStats) return null;

  const isMainline = (v: StatVariant) =>
    !(v.gameVersionCode || "").trim() && Number(v.generation ?? 0) < CHAMPIONS_GENERATION;

  const mainlineIndices = statVariants
    .map((v, idx) => ({ v, idx }))
    .filter(({ v }) => isMainline(v))
    .sort((a, b) => Number(a.v.generation ?? 0) - Number(b.v.generation ?? 0))
    .map(({ idx }) => idx);

  let baselineIndex = -1;
  if (isMainline(active)) {
    const pos = mainlineIndices.indexOf(activeIndex);
    if (mainlineIndices.length <= 1 || pos < 0) return null;
    baselineIndex = pos > 0 ? mainlineIndices[pos - 1] : mainlineIndices[pos + 1];
  } else {
    if (mainlineIndices.length === 0) return null;
    baselineIndex = mainlineIndices[mainlineIndices.length - 1];
  }

  const baseline = statVariants[baselineIndex]?.baseStats;
  if (!baseline) return null;

  const diff: Record<string, number> = {};
  let hasDiff = false;
  for (const key of STAT_KEYS) {
    const d = (active.baseStats[key] || 0) - (baseline[key] || 0);
    diff[key] = d;
    if (d !== 0) hasDiff = true;
  }
  return hasDiff ? diff : null;
}
