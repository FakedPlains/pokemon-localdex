/**
 * @pokemon-localdex/store-types
 *
 * Web 与小程序共享的后端 API DTO 类型、常量与纯工具定义。
 */

import { TYPE_OPTIONS, typeIdToName, typeNameToId } from "./constants.ts";

// ══════════════════════════════════════════════════════════════════════════════
// 基础类型
// ══════════════════════════════════════════════════════════════════════════════

export type StatBlock = {
  hp: number;
  atk: number;
  def: number;
  spa: number;
  spd: number;
  spe: number;
};

export type SourceMeta = {
  url: string;
  title: string;
  fetchedAt: string;
};

export type ImageAsset = {
  url: string;
  alt?: string;
};

// ══════════════════════════════════════════════════════════════════════════════
// 宝可梦形态相关
// ══════════════════════════════════════════════════════════════════════════════

export type FormStatVariant = {
  generation: number;
  gameVersionCode?: string;
  baseStats: StatBlock;
};

export type FormTypeVariant = {
  generation: number;
  gameVersionCode?: string;
  primaryType?: string;
  secondaryType?: string;
};

export type FormAbilityVariant = {
  generation: number;
  gameVersionCode?: string;
  abilities: Array<{ nameZh: string; isHidden: boolean; abilityId?: number; description?: string }>;
};

export type PokemonFormEntry = {
  id: number;
  /** Legacy API alias for formType; kept so older UI/localStorage can still render. */
  formKey: string;
  formType: string;
  formCategory: string;
  /** Canonical full Chinese form name, aligned with Champions availability names. */
  canonicalNameZh?: string;
  /** Human-facing form label used by Pokemon detail UI. */
  displayNameZh?: string;
  nameZh: string;
  nameEn?: string;
  isDefault: boolean;
  sortOrder: number;
  category?: string;
  heightM?: number;
  weightKg?: number;
  introducedGeneration?: number;
  primaryType?: string;
  secondaryType?: string;
  abilities: Array<{ nameZh: string; isHidden: boolean; abilityId?: number; description?: string }>;
  baseStats?: StatBlock;
  images: Record<string, ImageAsset>;
  /** 该形态必须携带的道具（如 Mega 石、原始宝珠等），为 null/undefined 表示无绑定 */
  requiredItem?: { id: string; nameZh: string; imageUrl?: string };
  /** Generation-specific stat variants (when stats changed across generations) */
  statVariants?: FormStatVariant[];
  /** Generation-specific type variants (when types changed across generations) */
  typeVariants?: FormTypeVariant[];
  /** Generation-specific ability variants (when abilities changed across generations) */
  abilityVariants?: FormAbilityVariant[];
};

// ══════════════════════════════════════════════════════════════════════════════
// 进化链
// ══════════════════════════════════════════════════════════════════════════════

export type EvolutionStep = {
  fromPokemonId?: number;
  fromNameZh?: string;
  fromFormId?: number;
  /** 进化前非默认形态展示名 */
  fromFormName?: string;
  fromTypes?: string[];
  fromImage?: ImageAsset;
  toPokemonId: number;
  toNameZh: string;
  toFormId?: number;
  /** 形态的中文展示名（如"阿罗拉拉达"），仅非默认形态时有值 */
  toFormName?: string;
  stage: number;
  method?: string;
  condition?: string;
  item?: string;
  level?: number;
  toTypes?: string[];
  toImage?: ImageAsset;
};

// ══════════════════════════════════════════════════════════════════════════════
// 宝可梦列表/详情
// ══════════════════════════════════════════════════════════════════════════════

export type PokemonSummary = {
  id: number;
  dexNumber: number;
  nameZh: string;
  nameJa?: string;
  nameEn?: string;
  primaryType?: string;
  secondaryType?: string;
  abilities: string[];
  hiddenAbility?: string;
  baseStats?: StatBlock;
  image?: ImageAsset;
  shinyImage?: ImageAsset;
};

export type PokemonCardSummary = {
  id: number;
  dexNumber: number;
  nameZh: string;
  nameEn?: string;
  primaryType?: string;
  secondaryType?: string;
  image?: ImageAsset;
  /** 赛季使用率排名（仅在按赛季筛选时返回） */
  usageRank?: number;
  /** 较上一快照日排名变化（正数表示上升，负数表示下降） */
  usageRankChange?: number;
  /** 形态 ID（仅在按使用率排序时返回，用于区分同物种不同形态） */
  formId?: number;
  /** 形态类型标识（如 "wash"、"paldea-aqua"），仅非默认形态时有值 */
  formType?: string;
  /** 形态中文名（如 "洛托姆(清洗洛托姆)"），仅非默认形态时有值 */
  formName?: string;
};

export type PokemonTableSummary = PokemonCardSummary & {
  abilities?: string[];
  hiddenAbility?: string;
  baseStats?: StatBlock;
};

/** GET /pokemon?view=card|table 统一返回项 */
export type PokemonListItem = PokemonTableSummary;

export type PokemonEntry = PokemonSummary & {
  category?: string;
  heightM?: number;
  weightKg?: number;
  forms: PokemonFormEntry[];
  evolutionChain: EvolutionStep[];
  source?: SourceMeta;
};

export type PokemonIdentity = {
  id: number;
  dexNumber: number;
  nameZh: string;
};

// ══════════════════════════════════════════════════════════════════════════════
// Champions 赛季 / 赛制
// ══════════════════════════════════════════════════════════════════════════════

export type ChampionsSeasonSummary = {
  id: number;
  seasonCode: string;
  regulationCode: string;
  regulationName?: string;
  startAt?: string;
  endAt?: string;
  periodText?: string;
};

// ══════════════════════════════════════════════════════════════════════════════
// 招式
// ══════════════════════════════════════════════════════════════════════════════

export type GenerationKVPair = {
  label: string;
  value: string;
  full?: boolean;
};

export type GenerationTableCell = {
  text: string;
  isHeader?: boolean;
  colSpan?: number;
  rowSpan?: number;
};

export type GenerationContentBlock = {
  type: "text" | "list" | "kv" | "table" | "collapsible";
  title?: string;
  text?: string;
  items?: string[];
  pairs?: GenerationKVPair[];
  rows?: GenerationTableCell[][];
  children?: GenerationContentBlock[];
};

export type GenerationStructuredData = {
  blocks: GenerationContentBlock[];
};

export type MoveGenerationRecord = {
  generation: number;
  gameVersionCode?: string;
  gameVersionName?: string;
  versionExclusive?: boolean;
  type?: string;
  category?: string;
  power?: number;
  accuracy?: number;
  pp?: number;
  description: string;
  notes?: string;
  structured?: GenerationStructuredData;
};

export type MoveEntry = {
  id: string;
  number?: number;
  nameZh: string;
  nameJa?: string;
  nameEn?: string;
  type?: string;
  category?: string;
  power?: number;
  accuracy?: number;
  pp?: number;
  description?: string;
  effectDetail?: string;
  introducedGeneration?: number;
  generations: MoveGenerationRecord[];
  source?: SourceMeta;
};

// ══════════════════════════════════════════════════════════════════════════════
// 特性
// ══════════════════════════════════════════════════════════════════════════════

export type AbilityGenerationRecord = {
  generation: number;
  gameVersionCode?: string;
  gameVersionName?: string;
  versionExclusive?: boolean;
  description: string;
  notes?: string;
  structured?: GenerationStructuredData;
};

export type AbilityEntry = {
  id: string;
  number?: number;
  nameZh: string;
  nameJa?: string;
  nameEn?: string;
  description?: string;
  effectDetail?: string;
  introducedGeneration?: number;
  generations: AbilityGenerationRecord[];
  source?: SourceMeta;
};

// ══════════════════════════════════════════════════════════════════════════════
// 道具
// ══════════════════════════════════════════════════════════════════════════════

export type ItemGenerationRecord = {
  generation: number;
  gameVersionCode?: string;
  gameVersionName?: string;
  versionExclusive?: boolean;
  description: string;
  notes?: string;
  structured?: GenerationStructuredData;
};

export type ItemEntry = {
  id: string;
  nameZh: string;
  nameJa?: string;
  nameEn?: string;
  category?: string;
  effectSummary?: string;
  effectDetail?: string;
  introducedGeneration?: number;
  imageUrl?: string;
  generations: ItemGenerationRecord[];
  source?: SourceMeta;
};

// ══════════════════════════════════════════════════════════════════════════════
// 技能学习记录
// ══════════════════════════════════════════════════════════════════════════════

export type LearnsetRecord = {
  moveId?: number;
  moveNameZh: string;
  learnMethod: string;
  level?: number;
  tmNumber?: string;
  moveType?: string;
  moveCategory?: string;
  movePower?: number;
  moveAccuracy?: number;
  movePP?: number;
  moveDescription?: string;
};

export type LearnsetFormMeta = {
  formId: number;
  formType: string;
  formCategory: string;
  canonicalNameZh?: string;
  displayNameZh?: string;
  nameZh: string;
  nameEn?: string;
  isDefault: boolean;
  hasOwnMovesByGeneration?: Record<number, boolean>;
};

export type LearnsetQueryOptions = {
  formId?: number;
  gameVersionCode?: string;
};

export type LearnsetResult = {
  moves: LearnsetRecord[];
  formId: number;
  effectiveFormId: number;
  usesDefaultLearnset: boolean;
  gameVersionCode?: string;
  hasMore?: boolean;
  methodCounts?: Record<string, number>;
};

// ══════════════════════════════════════════════════════════════════════════════
// 招式表 Meta / 宝可梦反查摘要
// ══════════════════════════════════════════════════════════════════════════════

export type LearnsetMeta = {
  generations: number[];
  forms: LearnsetFormMeta[];
  versionsByGen: Record<number, Array<{ code: string; name: string }>>;
};

/** getPokemonByMove 返回的宝可梦摘要 */
export type PokemonByMoveSummary = {
  id: number;
  dexNumber: number;
  nameZh: string;
  nameJa?: string;
  nameEn?: string;
  primaryType?: string;
  secondaryType?: string;
  image?: string;
  learnMethods: string[];
};

/** getPokemonByAbility 返回的宝可梦摘要（形态级） */
export type PokemonByAbilitySummary = {
  id: number;
  dexNumber: number;
  nameZh: string;
  nameJa?: string;
  nameEn?: string;
  primaryType?: string;
  secondaryType?: string;
  image?: string;
  isHidden: boolean;
  formId?: number;
  formType?: string;
  formName?: string;
};

// ══════════════════════════════════════════════════════════════════════════════
// 全局聚合搜索
// ══════════════════════════════════════════════════════════════════════════════

export type GlobalSearchResultItem = {
  id: string | number;
  nameZh: string;
  nameEn?: string;
  /** 补充信息：宝可梦图鉴号、招式属性+分类、特性描述、道具效果等 */
  subtitle?: string;
  /** 宝可梦/道具的图片 URL */
  image?: string;
  /** 宝可梦属性（用于渲染 type chip） */
  types?: string[];
};

export type GlobalSearchResults = {
pokemon: GlobalSearchResultItem[];
moves: GlobalSearchResultItem[];
abilities: GlobalSearchResultItem[];
items: GlobalSearchResultItem[];
fieldEffects: GlobalSearchResultItem[];
};

// ══════════════════════════════════════════════════════════════════════════════
// 排序参数
// ══════════════════════════════════════════════════════════════════════════════

export type SortOrder = "asc" | "desc";
export type PokemonListSortKey = "speed" | "usage";

// ══════════════════════════════════════════════════════════════════════════════
// 战斗效果记录类型（对应数据库行）
// ══════════════════════════════════════════════════════════════════════════════

import type {
  EffectType,
  Trigger,
  Target,
  ModifierType,
  BattleStat,
  MoveFlag,
  MoveCategory,
  FieldEffectKind,
  FieldEffectSourceType,
  FieldEffectTriggerMethod,
} from "./battle-effects.ts";

export type BattleEffectRow = {
  id: number;
  entityId: number;
  effectType: EffectType;
  trigger: Trigger;
  target: Target;
  modifierType: ModifierType;
  modifierValue: number | null;
  affectedStat: BattleStat | null;
  affectedType: number | null;       // 属性 ID（复用 TYPE_DEFS 的 id）
  affectedMoveFlag: MoveFlag | null;
  affectedMoveCategory: MoveCategory | null;
  params: string | null;             // JSON 扩展参数
  generationStart: number;
  generationEnd: number | null;
  priority: number;
  note: string | null;
};

export type AbilityBattleEffect = BattleEffectRow & { abilityId: number };
export type ItemBattleEffect = BattleEffectRow & {
  itemId: number;
  consumable: boolean;
  speciesRestriction: string | null;  // JSON 数组
};
export type MoveBattleEffect = BattleEffectRow & { moveId: number };

// ══════════════════════════════════════════════════════════════════════════════
// 场地效果类型（对应 field_effects / field_effect_modifiers / field_effect_generation_records）
// ══════════════════════════════════════════════════════════════════════════════

/** 场地效果主实体（天气/场地/异常状态/场侧/全场） */
export type FieldEffectEntry = {
  id: number;
  kind: FieldEffectKind;
  key: string;
  nameZh: string;
  nameEn?: string;
  nameJa?: string;
  description?: string;
  introducedGeneration?: number;
  maxTurns?: number;
  maxLayers?: number;
  source?: { url: string; title: string; fetchedAt: string };
};

/** 场地效果对战修正记录 */
export type FieldEffectModifier = {
  id: number;
  fieldEffectId: number;
  effectType: EffectType;
  trigger: Trigger;
  target: Target;
  modifierType: ModifierType;
  modifierValue: number | null;
  affectedStat: BattleStat | null;
  affectedType: number | null;
  affectedMoveFlag: MoveFlag | null;
  affectedMoveCategory: MoveCategory | null;
  conditionKey: string | null;
  params: string | null;
  generationStart: number;
  generationEnd: number | null;
  priority: number;
  note: string | null;
};

/** 场地效果世代差异记录 */
export type FieldEffectGenerationRecord = {
  generation: number;
  gameVersionCode?: string;
  gameVersionName?: string;
  versionExclusive?: boolean;
  description?: string;
  notes?: string;
  structured?: GenerationStructuredData;
};

/** 场地效果来源记录（含关联实体名称） */
export type FieldEffectSourceRow = {
  id: number;
  fieldEffectId: number;
  sourceType: FieldEffectSourceType;
  sourceId: number;
  sourceName: string | null;
  triggerMethod: FieldEffectTriggerMethod;
  layers: number | null;
  turnsOverride: number | null;
  conditionKey: string | null;
  probability: number | null;
  generationStart: number;
  generationEnd: number | null;
  note: string | null;
};

/** 场地效果详情（列表/详情 API 返回） */
export type FieldEffectDetail = FieldEffectEntry & {
  modifiers: FieldEffectModifier[];
  generations: FieldEffectGenerationRecord[];
};

/** 场地效果完整详情（含来源关联） */
export type FieldEffectFullDetail = FieldEffectDetail & {
  sources: FieldEffectSourceRow[];
};

// ══════════════════════════════════════════════════════════════════════════════
// Pokemon Usage (对战数据)
// ══════════════════════════════════════════════════════════════════════════════

export type PokemonUsageAbility = { id: number | null; nameZh: string; rank: number; usage: number };
export type PokemonUsageItem = { id: number | null; nameZh: string; rank: number; usage: number; imageUrl?: string };
export type PokemonUsageNature = { natureId: number; nameZh: string; rank: number; usage: number; plus?: string; minus?: string };
export type PokemonUsageMove = { id: number | null; nameZh: string; type?: string; category?: string; rank: number; usage: number };
export type PokemonUsageSpread = { rank: number; usage: number; hp: number; atk: number; def: number; spa: number; spd: number; spe: number };
export type PokemonUsageTeammate = { pokemonId: number | null; formId: number | null; nameZh: string; rank: number; iconUrl?: string };
export type UsageRankHistoryScope = "season" | "regulation" | "all";

export type PokemonUsageRankHistoryPoint = {
  date: string;
  rank: number;
  seasonId?: number;
  seasonCode?: string;
  regulationCode?: string;
};

export type PokemonUsageRankSeasonSegment = {
  seasonId: number;
  seasonCode: string;
  regulationCode: string;
  startDate?: string;
  endDate?: string;
  pointCount: number;
  latestRank: number;
  bestRank: number;
  worstRank: number;
};

export type PokemonUsageRankHistoryData = {
  scope?: UsageRankHistoryScope;
  currentRank: number;
  previousRank?: number;
  rankChange?: number;
  seasonId?: number;
  seasonCode?: string;
  regulationCode?: string;
  format: string;
  updatedAt?: string;
  history: PokemonUsageRankHistoryPoint[];
  seasons?: PokemonUsageRankSeasonSegment[];
};

export type ChampionsSpeedMetaSpread = {
  spe: number;
  usage: number;
};

export type ChampionsSpeedMetaAbility = {
  nameZh: string;
  usage: number;
};

export type ChampionsSpeedMetaEntry = {
  pokemonId: number;
  formId: number;
  dexNumber: number;
  nameZh: string;
  formName?: string;
  usageRank: number;
  baseSpe: number;
  imageUrl?: string;
  topNature?: string;
  topNatureSpeDir: "up" | "neutral" | "down";
  plusNaturePct: number;
  neutralNaturePct: number;
  minusNaturePct: number;
  topSpreads: ChampionsSpeedMetaSpread[];
  scarfPct?: number;
  boosterPct?: number;
  ironBallPct?: number;
  speedAbilities?: ChampionsSpeedMetaAbility[];
  resolvedItemName?: string;
  itemUsagePct?: number;
  isSecondaryForm?: boolean;
};

export type PokemonUsageData = {
  formId?: number;
  rank: number;
  previousRank?: number;
  rankChange?: number;
  rankHistory?: PokemonUsageRankHistoryPoint[];
  updatedAt?: string;
  seasonId: number;
  seasonCode: string;
  regulationCode: string;
  format: string;
  abilities: PokemonUsageAbility[];
  items: PokemonUsageItem[];
  natures: PokemonUsageNature[];
  moves: PokemonUsageMove[];
  spreads: PokemonUsageSpread[];
  teammates: PokemonUsageTeammate[];
};

export * from "./battle.ts";
export * from "./constants.ts";
export * from "./battle-effects.ts";

// ══════════════════════════════════════════════════════════════════════════════
// 共享辅助函数
// ══════════════════════════════════════════════════════════════════════════════

export function normalizeTypeName(type: string | undefined): string {
  const id = typeNameToId(type);
  return id ? typeIdToName(id) : type ? type.trim() : "";
}

export function splitTypeNames(type: string | undefined): string[] {
  const normalized = normalizeTypeName(type);
  if (!normalized) return [];
  if (typeNameToId(normalized)) return [normalized];
  const compact = normalized.replace(/\s+/g, "");
  const result: string[] = [];
  let rest = compact;
  const candidates = TYPE_OPTIONS.map((typeOption) => typeOption.nameZh).sort((a, b) => b.length - a.length);
  while (rest) {
    const match = candidates.find((c) => rest.startsWith(c));
    if (!match) break;
    result.push(normalizeTypeName(match));
    rest = rest.slice(match.length);
  }
  return rest ? [normalized] : [...new Set(result)];
}
