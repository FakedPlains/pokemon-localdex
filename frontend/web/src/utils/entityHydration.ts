/**
 * 全局实体批量水合与内存缓存层
 *
 * 将仅存储数字 ID 的本地配置（盒子 / 队伍成员）合并去重后，
 * 通过单次 POST /api/resolve-names 批量还原名称、形态、属性、图片、种族值、道具与招式详情。
 */
import { useEffect, useMemo, useRef, useState } from "react";
import {
  natureIdToName,
  natureNameToId,
  typeIdToName,
  typeNameToId,
} from "@pokemon-localdex/store-types/constants";
import { unifiedApi } from "./api.ts";

export interface ResolvedPokemonMeta {
  pokemonId: number;
  formId: number;
  formType?: string;
  formName?: string;
  nameZh: string;
  nameEn?: string;
  formNameEn?: string;
  primaryType?: string;
  secondaryType?: string;
  imageUrl?: string;
  shinyImageUrl?: string;
  baseStats?: Record<string, number> | null;
}

export interface ResolvedItemMeta {
  id: number;
  nameZh: string;
  nameEn?: string;
  imageUrl?: string;
}

export interface ResolvedAbilityMeta {
  id: number;
  nameZh: string;
  nameEn?: string;
}

export interface ResolvedMoveMeta {
  id: number;
  nameZh: string;
  nameEn?: string;
  type?: string;
  category?: string;
  power?: number | null;
}

export interface HydratedMoveInfo {
  moveId: number;
  type: string;
  category: string;
  power?: number;
  nameEn?: string;
}

export interface StoredLikeConfig {
  configId?: string;
  memberId?: string;
  sourceConfigId?: string;
  slot?: number;
  configName?: string;
  pokemonId?: number | string | null;
  formId?: number | string | null;
  itemId?: number | string | null;
  abilityId?: number | string | null;
  moveIds?: Array<number | string>;
  natureId?: number | string | null;
  champNatureId?: number | string | null;
  teraTypeId?: number | string | null;
  level?: number;
  isShiny?: boolean;
  statMode?: "classic" | "champions";
  ivs?: Record<string, number>;
  evs?: Record<string, number>;
  sps?: Record<string, number>;
  createdAt?: number;
  updatedAt?: number;
  // 兼容旧字段 / 已水合字段
  nameZh?: string;
  nameEn?: string;
  formName?: string;
  formNameEn?: string;
  formType?: string;
  primaryType?: string;
  secondaryType?: string;
  imageUrl?: string;
  shinyImageUrl?: string;
  baseStats?: Record<string, number> | null;
  itemName?: string;
  itemNameEn?: string;
  itemImageUrl?: string;
  abilityName?: string;
  abilityNameEn?: string;
  nature?: string;
  champNature?: string;
  teraType?: string;
  moves?: string[];
  movesEn?: string[];
  _movesInfo?: Record<string, HydratedMoveInfo>;
  [key: string]: unknown;
}

export interface HydratedPokemonConfig extends StoredLikeConfig {
  pokemonId: number | string;
  formId: number | string;
  nameZh: string;
  nameEn: string;
  formName: string;
  formNameEn: string;
  formType: string;
  primaryType: string;
  secondaryType: string;
  imageUrl: string;
  shinyImageUrl: string;
  baseStats: Record<string, number> | null;
  itemName: string;
  itemNameEn: string;
  itemImageUrl: string;
  abilityName: string;
  abilityNameEn: string;
  natureId: number;
  champNatureId: number;
  nature: string;
  champNature: string;
  teraTypeId: number | null;
  teraType: string;
  moveIds: number[];
  moves: string[];
  movesEn: string[];
  _movesInfo: Record<string, HydratedMoveInfo>;
  _hydrated: boolean;
}

// ── 进程级实体元数据缓存 ──

const pokemonByFormId = new Map<number, ResolvedPokemonMeta>();
const pokemonByPokemonId = new Map<number, ResolvedPokemonMeta>();
const itemById = new Map<number, ResolvedItemMeta>();
const abilityById = new Map<number, ResolvedAbilityMeta>();
const moveById = new Map<number, ResolvedMoveMeta>();

// 记录已请求但未命中的 ID，避免对已删除/非法 ID 无限重试
const missingFormIds = new Set<number>();
const missingPokemonIds = new Set<number>();
const missingItemIds = new Set<number>();
const missingAbilityIds = new Set<number>();
const missingMoveIds = new Set<number>();

// 当前正在进行的全局批量请求队列（微任务合并）
let inflightPromise: Promise<void> | null = null;
const pendingFormIds = new Set<number>();
const pendingPokemonIds = new Set<number>();
const pendingItemIds = new Set<number>();
const pendingAbilityIds = new Set<number>();
const pendingMoveIds = new Set<number>();

function toPosInt(val: unknown): number | null {
  if (val === null || val === undefined || val === "") return null;
  const n = Number(val);
  return Number.isInteger(n) && n > 0 ? n : null;
}

export function clearEntityHydrationCache(): void {
  pokemonByFormId.clear();
  pokemonByPokemonId.clear();
  itemById.clear();
  abilityById.clear();
  moveById.clear();
  missingFormIds.clear();
  missingPokemonIds.clear();
  missingItemIds.clear();
  missingAbilityIds.clear();
  missingMoveIds.clear();
  pendingFormIds.clear();
  pendingPokemonIds.clear();
  pendingItemIds.clear();
  pendingAbilityIds.clear();
  pendingMoveIds.clear();
  inflightPromise = null;
}

/**
 * 预热缓存：当编辑器或图鉴页刚拿到完整实体信息时调用，可避免二次请求
 */
export function primeEntityCache(patch: {
  pokemon?: ResolvedPokemonMeta[];
  items?: ResolvedItemMeta[];
  abilities?: ResolvedAbilityMeta[];
  moves?: ResolvedMoveMeta[];
}): void {
  for (const p of patch.pokemon || []) {
    if (p.formId > 0) {
      pokemonByFormId.set(p.formId, p);
      missingFormIds.delete(p.formId);
    }
    if (p.pokemonId > 0 && (!pokemonByPokemonId.has(p.pokemonId) || p.formType === "default")) {
      pokemonByPokemonId.set(p.pokemonId, p);
      missingPokemonIds.delete(p.pokemonId);
    }
  }
  for (const it of patch.items || []) {
    if (it.id > 0) {
      itemById.set(it.id, it);
      missingItemIds.delete(it.id);
    }
  }
  for (const ab of patch.abilities || []) {
    if (ab.id > 0) {
      abilityById.set(ab.id, ab);
      missingAbilityIds.delete(ab.id);
    }
  }
  for (const mv of patch.moves || []) {
    if (mv.id > 0) {
      moveById.set(mv.id, mv);
      missingMoveIds.delete(mv.id);
    }
  }
}

function collectMissingIds(configs: StoredLikeConfig[]): {
  formIds: number[];
  pokemonIds: number[];
  itemIds: number[];
  abilityIds: number[];
  moveIds: number[];
} {
  const formSet = new Set<number>();
  const pokeSet = new Set<number>();
  const itemSet = new Set<number>();
  const abilitySet = new Set<number>();
  const moveSet = new Set<number>();

  for (const cfg of configs) {
    if (!cfg) continue;
    const fid = toPosInt(cfg.formId);
    const pid = toPosInt(cfg.pokemonId);
    if (fid) {
      if (!pokemonByFormId.has(fid) && !missingFormIds.has(fid)) {
        formSet.add(fid);
      }
    } else if (pid) {
      if (!pokemonByPokemonId.has(pid) && !missingPokemonIds.has(pid)) {
        pokeSet.add(pid);
      }
    }

    const iid = toPosInt(cfg.itemId);
    if (iid && !itemById.has(iid) && !missingItemIds.has(iid)) {
      itemSet.add(iid);
    }

    const aid = toPosInt(cfg.abilityId);
    if (aid && !abilityById.has(aid) && !missingAbilityIds.has(aid)) {
      abilitySet.add(aid);
    }

    const rawMoveIds = Array.isArray(cfg.moveIds) ? cfg.moveIds : [];
    for (const rawMid of rawMoveIds) {
      const mid = toPosInt(rawMid);
      if (mid && !moveById.has(mid) && !missingMoveIds.has(mid)) {
        moveSet.add(mid);
      }
    }
  }

  return {
    formIds: Array.from(formSet),
    pokemonIds: Array.from(pokeSet),
    itemIds: Array.from(itemSet),
    abilityIds: Array.from(abilitySet),
    moveIds: Array.from(moveSet),
  };
}

interface ResolveApiResp {
  pokemon: Array<ResolvedPokemonMeta | null>;
  items: Array<ResolvedItemMeta | null>;
  abilities: Array<ResolvedAbilityMeta | null>;
  moves: Array<ResolvedMoveMeta | null>;
}

async function flushPendingBatch(): Promise<void> {
  const formIds = Array.from(pendingFormIds);
  const pokeIds = Array.from(pendingPokemonIds);
  const itemIds = Array.from(pendingItemIds);
  const abilityIds = Array.from(pendingAbilityIds);
  const moveIds = Array.from(pendingMoveIds);

  pendingFormIds.clear();
  pendingPokemonIds.clear();
  pendingItemIds.clear();
  pendingAbilityIds.clear();
  pendingMoveIds.clear();

  const pokemonQueries: Array<{ formId?: number; pokemonId?: number }> = [
    ...formIds.map((formId) => ({ formId })),
    ...pokeIds.map((pokemonId) => ({ pokemonId })),
  ];

  if (
    pokemonQueries.length === 0 &&
    itemIds.length === 0 &&
    abilityIds.length === 0 &&
    moveIds.length === 0
  ) {
    return;
  }

  const res = await unifiedApi<ResolveApiResp>("/resolve-names", {
    method: "POST",
    body: JSON.stringify({
      ...(pokemonQueries.length > 0 ? { pokemon: pokemonQueries } : {}),
      ...(itemIds.length > 0 ? { items: itemIds.map((id) => ({ id })) } : {}),
      ...(abilityIds.length > 0 ? { abilities: abilityIds.map((id) => ({ id })) } : {}),
      ...(moveIds.length > 0 ? { moves: moveIds.map((id) => ({ id })) } : {}),
    }),
  });

  const data = res?.data;
  if (!data) return;

  // 写入宝可梦缓存
  const formCount = formIds.length;
  (data.pokemon || []).forEach((item, idx) => {
    if (idx < formCount) {
      const fid = formIds[idx];
      if (item) {
        pokemonByFormId.set(fid, item);
        if (item.formType === "default" && item.pokemonId > 0) {
          pokemonByPokemonId.set(item.pokemonId, item);
        }
      } else {
        missingFormIds.add(fid);
      }
    } else {
      const pid = pokeIds[idx - formCount];
      if (item) {
        pokemonByPokemonId.set(pid, item);
        if (item.formId > 0) {
          pokemonByFormId.set(item.formId, item);
        }
      } else {
        missingPokemonIds.add(pid);
      }
    }
  });

  // 写入道具缓存
  (data.items || []).forEach((item, idx) => {
    const iid = itemIds[idx];
    if (item) itemById.set(iid, item);
    else missingItemIds.add(iid);
  });

  // 写入特性缓存
  (data.abilities || []).forEach((item, idx) => {
    const aid = abilityIds[idx];
    if (item) abilityById.set(aid, item);
    else missingAbilityIds.add(aid);
  });

  // 写入招式缓存
  (data.moves || []).forEach((item, idx) => {
    const mid = moveIds[idx];
    if (item) moveById.set(mid, item);
    else missingMoveIds.add(mid);
  });
}

function enqueueBatchFetch(missing: ReturnType<typeof collectMissingIds>): Promise<void> {
  missing.formIds.forEach((id) => pendingFormIds.add(id));
  missing.pokemonIds.forEach((id) => pendingPokemonIds.add(id));
  missing.itemIds.forEach((id) => pendingItemIds.add(id));
  missing.abilityIds.forEach((id) => pendingAbilityIds.add(id));
  missing.moveIds.forEach((id) => pendingMoveIds.add(id));

  if (!inflightPromise) {
    inflightPromise = Promise.resolve()
      .then(() => flushPendingBatch())
      .finally(() => {
        inflightPromise = null;
        if (
          pendingFormIds.size > 0 ||
          pendingPokemonIds.size > 0 ||
          pendingItemIds.size > 0 ||
          pendingAbilityIds.size > 0 ||
          pendingMoveIds.size > 0
        ) {
          void enqueueBatchFetch({
            formIds: [],
            pokemonIds: [],
            itemIds: [],
            abilityIds: [],
            moveIds: [],
          });
        }
      });
  }
  return inflightPromise;
}

/**
 * 同步从当前内存缓存组装单个配置（零异步等待，缓存未命中时回落至已有字段）
 */
export function hydrateConfigSync(cfg: StoredLikeConfig): HydratedPokemonConfig {
  const fid = toPosInt(cfg.formId);
  const pid = toPosInt(cfg.pokemonId);
  const pokeMeta = (fid ? pokemonByFormId.get(fid) : undefined) || (pid ? pokemonByPokemonId.get(pid) : undefined);

  const iid = toPosInt(cfg.itemId);
  const itemMeta = iid ? itemById.get(iid) : undefined;

  const aid = toPosInt(cfg.abilityId);
  const abilityMeta = aid ? abilityById.get(aid) : undefined;

  const natureId = toPosInt(cfg.natureId) ?? natureNameToId(cfg.nature) ?? 13;
  const champNatureId = toPosInt(cfg.champNatureId) ?? natureNameToId(cfg.champNature) ?? natureId;
  const nature = natureIdToName(natureId) || cfg.nature || "认真";
  const champNature = natureIdToName(champNatureId) || cfg.champNature || nature;

  const teraTypeId = toPosInt(cfg.teraTypeId) ?? (cfg.teraType && cfg.teraType !== "none" ? (typeNameToId(cfg.teraType) ?? null) : null);
  const teraType = teraTypeId ? typeIdToName(teraTypeId) : "";

  const moveIds: number[] = [];
  const moves: string[] = [];
  const movesEn: string[] = [];
  const movesInfo: Record<string, HydratedMoveInfo> = {};

  if (Array.isArray(cfg.moveIds) && cfg.moveIds.length > 0) {
    for (const rawMid of cfg.moveIds) {
      const mid = toPosInt(rawMid);
      if (!mid) continue;
      moveIds.push(mid);
      const mv = moveById.get(mid);
      if (mv) {
        moves.push(mv.nameZh);
        movesEn.push(mv.nameEn || mv.nameZh);
        movesInfo[mv.nameZh] = {
          moveId: mv.id,
          type: mv.type || "",
          category: mv.category || "",
          power: mv.power ?? undefined,
          nameEn: mv.nameEn || "",
        };
      }
    }
  } else if (Array.isArray(cfg.moves) && cfg.moves.length > 0) {
    for (const mvName of cfg.moves) {
      if (!mvName) continue;
      moves.push(mvName);
      const legacyInfo = cfg._movesInfo?.[mvName];
      if (legacyInfo) {
        const mid = toPosInt(legacyInfo.moveId);
        if (mid) moveIds.push(mid);
        movesInfo[mvName] = legacyInfo;
      }
    }
  }

  const effectivePokemonId = pokeMeta?.pokemonId ?? pid ?? cfg.pokemonId ?? "";
  const effectiveFormId = pokeMeta?.formId ?? fid ?? cfg.formId ?? "";

  const hydratedPokemon = !pid && !fid ? true : Boolean(pokeMeta || (fid ? missingFormIds.has(fid) : pid ? missingPokemonIds.has(pid) : true));

  return {
    ...cfg,
    pokemonId: effectivePokemonId,
    formId: effectiveFormId,
    nameZh: pokeMeta?.nameZh || cfg.nameZh || (effectivePokemonId ? `#${effectivePokemonId}` : ""),
    nameEn: pokeMeta?.nameEn || cfg.nameEn || "",
    formName: pokeMeta?.formName || cfg.formName || "",
    formNameEn: pokeMeta?.formNameEn || cfg.formNameEn || "",
    formType: pokeMeta?.formType || cfg.formType || "",
    primaryType: pokeMeta?.primaryType || cfg.primaryType || "",
    secondaryType: pokeMeta?.secondaryType || cfg.secondaryType || "",
    imageUrl: pokeMeta?.imageUrl || cfg.imageUrl || "",
    shinyImageUrl: pokeMeta?.shinyImageUrl || cfg.shinyImageUrl || "",
    baseStats: pokeMeta?.baseStats || cfg.baseStats || null,
    itemId: iid ?? (cfg.itemId || ""),
    itemName: itemMeta?.nameZh || cfg.itemName || "",
    itemNameEn: itemMeta?.nameEn || cfg.itemNameEn || "",
    itemImageUrl: itemMeta?.imageUrl || cfg.itemImageUrl || "",
    abilityId: aid ?? (cfg.abilityId || ""),
    abilityName: abilityMeta?.nameZh || cfg.abilityName || "",
    abilityNameEn: abilityMeta?.nameEn || cfg.abilityNameEn || "",
    natureId,
    champNatureId,
    nature,
    champNature,
    teraTypeId,
    teraType,
    moveIds,
    moves,
    movesEn,
    _movesInfo: movesInfo,
    _hydrated: hydratedPokemon,
  };
}

/**
 * 批量异步水合任意数量的配置对象（合并为单次 POST /api/resolve-names）
 */
export async function hydrateConfigs(configs: StoredLikeConfig[]): Promise<HydratedPokemonConfig[]> {
  if (!Array.isArray(configs) || configs.length === 0) return [];
  const missing = collectMissingIds(configs);
  const needsFetch =
    missing.formIds.length > 0 ||
    missing.pokemonIds.length > 0 ||
    missing.itemIds.length > 0 ||
    missing.abilityIds.length > 0 ||
    missing.moveIds.length > 0;

  if (needsFetch) {
    try {
      await enqueueBatchFetch(missing);
    } catch {
      // 忽略网络错误，降级返回当前可用信息
    }
  }
  return configs.map(hydrateConfigSync);
}

export interface UseHydratedConfigsOptions {
  /** Whether to trigger async POST /api/resolve-names hydration (default true). */
  enabled?: boolean;
}

/**
 * React Hook：对配置列表自动执行单次批量水合，缓存命中时零闪烁。
 * 支持通过 `enabled: false` 延迟网络水合（如全局盒子抽屉未展开时仅保留同步计数，不发 /resolve-names）。
 */
export function useHydratedConfigs(
  configs: StoredLikeConfig[],
  options?: UseHydratedConfigsOptions,
): {
  items: HydratedPokemonConfig[];
  loading: boolean;
} {
  const enabled = options?.enabled ?? true;
  const [version, setVersion] = useState(0);
  const [loading, setLoading] = useState(false);

  const fingerprint = useMemo(() => {
    return (configs || [])
      .map((c) => {
        if (!c) return "";
        const mids = Array.isArray(c.moveIds) ? c.moveIds.join(",") : "";
        return `${c.pokemonId || ""}:${c.formId || ""}:${c.itemId || ""}:${c.abilityId || ""}:${mids}`;
      })
      .join("|");
  }, [configs]);

  const configsRef = useRef(configs);
  configsRef.current = configs;

  useEffect(() => {
    if (!enabled) {
      setLoading(false);
      return;
    }
    const list = configsRef.current || [];
    if (list.length === 0) {
      setLoading(false);
      return;
    }
    const missing = collectMissingIds(list);
    const needsFetch =
      missing.formIds.length > 0 ||
      missing.pokemonIds.length > 0 ||
      missing.itemIds.length > 0 ||
      missing.abilityIds.length > 0 ||
      missing.moveIds.length > 0;

    if (!needsFetch) {
      setLoading(false);
      return;
    }

    let cancelled = false;
    setLoading(true);
    enqueueBatchFetch(missing)
      .then(() => {
        if (!cancelled) {
          setVersion((v) => v + 1);
          setLoading(false);
        }
      })
      .catch(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [fingerprint, enabled]);

  const items = useMemo(
    () => (configs || []).map(hydrateConfigSync),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [configs, version],
  );

  return { items, loading };
}
