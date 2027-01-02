/**
 * Champions 对战使用率主流配置转换 & 跨页面传参工具
 * - 将 PokemonUsageData 转换为伤害计算器 / 盒子 / 队伍成员配置补丁
 * - 提供赛季列表缓存加载与一键拉取某形态主流配置的完整配置构造器
 * - 通过 sessionStorage 支持从图鉴详情页一键发送到伤害计算器（攻/守）
 */
import type { ChampionsSeasonSummary, PokemonUsageData } from "@pokemon-localdex/store-types";
import { STAT_KEYS, natureNameToId } from "@pokemon-localdex/store-types/constants";
import { convertSpsToEvs } from "./statCalcModel.ts";
import { getCachedApiData, unifiedApi, type ListData } from "./api.ts";
import { primeEntityCache, type StoredLikeConfig } from "./entityHydration.ts";

const DAMAGE_TRANSFER_KEY = "localdex_damage_transfer";

export interface UsagePresetPatch {
  nature: string;
  natureId: number;
  champNature: string;
  champNatureId: number;
  abilityId: string;
  abilityName: string;
  itemId: string;
  itemName: string;
  itemImageUrl: string;
  statMode: "champions" | "classic";
  sps: Record<string, number>;
  evs: Record<string, number>;
  ivs: Record<string, number>;
  moves: string[];
  moveIds: number[];
  _movesInfo: Record<string, { moveId: number | null; type: string; category: string }>;
}

/**
 * 从使用率数据构建配置补丁（默认取 TOP 1 道具/特性/性格/指定索引 SP 分布 + TOP 4 招式）
 */
export function buildMemberPatchFromUsage(
  usage: PokemonUsageData,
  opts: { isChampions?: boolean; spreadIndex?: number; lockItem?: boolean } = {},
): UsagePresetPatch {
  const isChampions = opts.isChampions ?? true;
  const spreadIdx = opts.spreadIndex ?? 0;

  const topAbility = usage.abilities?.[0];
  const topItem = usage.items?.[0];
  const topNature = usage.natures?.[0];
  const spread = usage.spreads?.[spreadIdx] || usage.spreads?.[0];

  const sps: Record<string, number> = {
    hp: spread?.hp ?? 0,
    atk: spread?.atk ?? 0,
    def: spread?.def ?? 0,
    spa: spread?.spa ?? 0,
    spd: spread?.spd ?? 0,
    spe: spread?.spe ?? 0,
  };
  const evs = convertSpsToEvs(sps);
  const ivs: Record<string, number> = Object.fromEntries(STAT_KEYS.map((k) => [k, 31]));

  const nature = topNature?.nameZh || "认真";
  const natureId = Number(topNature?.natureId || 0) || natureNameToId(nature) || 13;

  const topMoves = (usage.moves || []).slice(0, 4);
  const moves = [0, 1, 2, 3].map((i) => topMoves[i]?.nameZh || "");
  const moveIds = [0, 1, 2, 3].map((i) => Number(topMoves[i]?.id || 0));
  const _movesInfo: Record<string, { moveId: number | null; type: string; category: string }> = {};
  for (const m of topMoves) {
    if (!m.nameZh) continue;
    _movesInfo[m.nameZh] = {
      moveId: m.id ?? null,
      type: m.type || "",
      category: m.category || "",
    };
  }

  return {
    nature,
    natureId,
    champNature: nature,
    champNatureId: natureId,
    abilityId: topAbility?.id ? String(topAbility.id) : "",
    abilityName: topAbility?.nameZh || "",
    itemId: opts.lockItem ? "" : (topItem?.id ? String(topItem.id) : ""),
    itemName: opts.lockItem ? "" : (topItem?.nameZh || ""),
    itemImageUrl: opts.lockItem ? "" : (topItem?.imageUrl || ""),
    statMode: isChampions ? "champions" : "classic",
    sps,
    evs,
    ivs,
    moves,
    moveIds,
    _movesInfo,
  };
}

// Process-level cache for Champions seasons list so drawers/editors do not refetch on every open.
let cachedSeasonsPromise: Promise<ChampionsSeasonSummary[]> | null = null;
let cachedSeasonsData: ChampionsSeasonSummary[] | null = null;

export function getCachedChampionsSeasons(): ChampionsSeasonSummary[] | null {
  if (cachedSeasonsData) return cachedSeasonsData;
  // Fall back to unifiedApi's GET cache populated by pages using useApi("/champions/seasons")
  // (e.g. PokedexPage) so consumers share one warm season list without duplicate fetches.
  const apiCached = getCachedApiData<ListData<ChampionsSeasonSummary>>("/champions/seasons")?.list;
  if (Array.isArray(apiCached) && apiCached.length > 0) {
    cachedSeasonsData = apiCached;
    return apiCached;
  }
  return null;
}

/**
 * Selects the default Champions season for ranked usage views, matching the backend's
 * FindLatestActiveChampionsSeason semantics so pre-populated future seasons are skipped:
 * 1. Latest active season covering `nowMs` (startAt <= now <= endAt)
 * 2. Latest already-started season (startAt <= now) during brief off-season gaps
 * 3. First season in the list (ordered start_at DESC, id DESC) as fallback
 */
export function pickDefaultChampionsSeason(
  seasons: readonly ChampionsSeasonSummary[] | null | undefined,
  nowMs: number = Date.now(),
): ChampionsSeasonSummary | null {
  if (!seasons || seasons.length === 0) return null;

  let latestStarted: ChampionsSeasonSummary | null = null;
  for (const season of seasons) {
    const startMs = season.startAt ? Date.parse(season.startAt) : Number.NaN;
    const endMs = season.endAt ? Date.parse(season.endAt) : Number.NaN;
    if (Number.isFinite(startMs) && startMs <= nowMs) {
      if (!latestStarted) {
        latestStarted = season;
      }
      if (!Number.isFinite(endMs) || endMs >= nowMs) {
        return season;
      }
    }
  }

  return latestStarted ?? seasons[0];
}

export function loadChampionsSeasons(): Promise<ChampionsSeasonSummary[]> {
  if (cachedSeasonsData) return Promise.resolve(cachedSeasonsData);
  if (cachedSeasonsPromise) return cachedSeasonsPromise;
  cachedSeasonsPromise = unifiedApi<ListData<ChampionsSeasonSummary>>("/champions/seasons")
    .then((res) => {
      const list = Array.isArray(res?.data?.list) ? res.data.list : [];
      cachedSeasonsData = list;
      return list;
    })
    .catch((err) => {
      cachedSeasonsPromise = null;
      throw err;
    });
  return cachedSeasonsPromise;
}

/**
 * Fetch species detail + Champions usage for a picker row and assemble a hydrated config ready to save.
 * Falls back to the default form's usage if the requested form has no standalone usage record.
 */
export async function buildConfigWithUsagePreset(params: {
  pokemon: {
    id: number | string;
    nameZh?: string;
    nameEn?: string;
    formId?: number | string | null;
    formName?: string;
    formType?: string;
    primaryType?: string;
    secondaryType?: string;
  };
  seasonId: string;
  format: "double" | "single";
  baseDraft?: StoredLikeConfig | null;
  isChampions?: boolean;
}): Promise<{ config: StoredLikeConfig; usage: PokemonUsageData | null; usedFallback: boolean }> {
  const { pokemon, seasonId, format, baseDraft, isChampions = true } = params;
  const pokemonIdNum = Number(pokemon.id);
  const requestedFormId = pokemon.formId ? Number(pokemon.formId) : null;

  const detailRes = await unifiedApi<any>(`/pokemon/${pokemonIdNum}`);
  const detail = detailRes?.data;
  const forms: any[] = detail?.forms || [];
  const defaultForm = forms.find((f) => f.isDefault) || forms[0] || null;
  const targetForm =
    (requestedFormId ? forms.find((f) => Number(f.id) === requestedFormId) : null) ||
    defaultForm;

  const targetFormId = targetForm?.id ? Number(targetForm.id) : requestedFormId;
  const fallbackFormId = defaultForm?.id ? Number(defaultForm.id) : null;

  let usage: PokemonUsageData | null = null;
  let usedFallback = false;

  if (seasonId) {
    const fetchOne = async (fId: number | null) => {
      const qs = new URLSearchParams({ seasonId, format });
      if (fId) qs.set("formId", String(fId));
      const r = await unifiedApi<PokemonUsageData | null>(`/pokemon/${pokemonIdNum}/usage?${qs.toString()}`);
      return r?.data || null;
    };

    usage = await fetchOne(targetFormId);
    if (!usage && fallbackFormId && fallbackFormId !== targetFormId) {
      usage = await fetchOne(fallbackFormId);
      if (usage) usedFallback = true;
    }
  }

  const imgs = targetForm?.images || detail?.images;
  const officialUrl = (imgs?.official || imgs?.sprite)?.url || detail?.image?.url || "";
  const shinyObj = imgs?.shiny || imgs?.shinyOfficial || imgs?.shinySprite;
  const shinyUrl = shinyObj?.url || (typeof shinyObj === "string" ? shinyObj : "");
  const primaryType = targetForm?.primaryType || detail?.primaryType || pokemon.primaryType || "";
  const secondaryType = targetForm?.secondaryType || detail?.secondaryType || pokemon.secondaryType || "";
  const baseStats = targetForm?.baseStats || detail?.baseStats || null;
  const requiredItem = targetForm?.requiredItem || null;

  const formAbilities: any[] = targetForm?.abilities || [];
  const firstNormalAbility = formAbilities.find((a) => !a.isHidden) || formAbilities[0] || null;

  const patch = usage
    ? buildMemberPatchFromUsage(usage, {
        isChampions,
        lockItem: Boolean(requiredItem),
      })
    : null;

  // Prime global entity cache so immediately saved configs render with zero extra resolve-names round-trips.
  const primeMoves = (usage?.moves || []).slice(0, 4)
    .filter((m) => m.id && m.nameZh)
    .map((m) => ({
      id: Number(m.id),
      nameZh: m.nameZh,
      type: m.type || "",
      category: m.category || "",
    }));
  const resolvedAbilityId = patch?.abilityId || (firstNormalAbility?.abilityId ? String(firstNormalAbility.abilityId) : "");
  const resolvedAbilityName = patch?.abilityName || firstNormalAbility?.nameZh || detail?.abilities?.[0] || "";
  const resolvedItemId = requiredItem?.id ? String(requiredItem.id) : (patch?.itemId || "");
  const resolvedItemName = requiredItem?.nameZh || patch?.itemName || "";
  const resolvedItemImage = requiredItem?.imageUrl || patch?.itemImageUrl || "";

  primeEntityCache({
    pokemon: targetFormId
      ? [{
          pokemonId: pokemonIdNum,
          formId: targetFormId,
          formType: targetForm?.formType || pokemon.formType || "",
          formName: targetForm?.displayNameZh || targetForm?.nameZh || pokemon.formName || "",
          nameZh: detail?.nameZh || pokemon.nameZh || "",
          nameEn: detail?.nameEn || pokemon.nameEn || "",
          formNameEn: targetForm?.nameEn || "",
          primaryType,
          secondaryType,
          imageUrl: officialUrl,
          shinyImageUrl: shinyUrl,
          baseStats,
        }]
      : [],
    abilities: resolvedAbilityId && resolvedAbilityName
      ? [{ id: Number(resolvedAbilityId), nameZh: resolvedAbilityName }]
      : [],
    items: resolvedItemId && resolvedItemName
      ? [{ id: Number(resolvedItemId), nameZh: resolvedItemName, imageUrl: resolvedItemImage }]
      : [],
    moves: primeMoves,
  });

  const config: StoredLikeConfig = {
    ...(baseDraft || {}),
    pokemonId: String(pokemonIdNum),
    formId: targetFormId ? String(targetFormId) : "",
    formName: targetForm?.displayNameZh || targetForm?.nameZh || pokemon.formName || "",
    nameZh: detail?.nameZh || pokemon.nameZh || "",
    primaryType,
    secondaryType,
    imageUrl: officialUrl,
    shinyImageUrl: shinyUrl,
    baseStats,
    level: baseDraft?.level || 50,
    abilityId: resolvedAbilityId,
    abilityName: resolvedAbilityName,
    itemId: resolvedItemId,
    itemName: resolvedItemName,
    itemImageUrl: resolvedItemImage,
    nature: patch?.nature || baseDraft?.nature || "认真",
    natureId: patch?.natureId || natureNameToId(baseDraft?.nature || "认真") || 13,
    champNature: patch?.champNature || baseDraft?.champNature || "认真",
    champNatureId: patch?.champNatureId || natureNameToId(baseDraft?.champNature || "认真") || 13,
    statMode: patch?.statMode || (isChampions ? "champions" : "classic"),
    ivs: patch?.ivs || baseDraft?.ivs || Object.fromEntries(STAT_KEYS.map((k) => [k, 31])),
    evs: patch?.evs || baseDraft?.evs || Object.fromEntries(STAT_KEYS.map((k) => [k, 0])),
    sps: patch?.sps || baseDraft?.sps || Object.fromEntries(STAT_KEYS.map((k) => [k, 0])),
    moves: patch?.moves || ["", "", "", ""],
    moveIds: patch?.moveIds || [0, 0, 0, 0],
    _movesInfo: patch?._movesInfo || {},
  };

  return { config, usage, usedFallback };
}

export interface DamageTransferPayload {
  side: "atk" | "def";
  generation: string;
  battleMode: "singles" | "doubles";
  member: Record<string, unknown>;
}

export function saveDamageTransfer(payload: DamageTransferPayload): void {
  try {
    sessionStorage.setItem(DAMAGE_TRANSFER_KEY, JSON.stringify(payload));
  } catch {
    // ignore storage quota errors
  }
}

export function consumeDamageTransfer(): DamageTransferPayload | null {
  try {
    const raw = sessionStorage.getItem(DAMAGE_TRANSFER_KEY);
    if (!raw) return null;
    sessionStorage.removeItem(DAMAGE_TRANSFER_KEY);
    const parsed = JSON.parse(raw);
    if (parsed && (parsed.side === "atk" || parsed.side === "def") && parsed.member) {
      return parsed as DamageTransferPayload;
    }
    return null;
  } catch {
    return null;
  }
}
