import { useCallback, useEffect, useRef, useState } from "react";
import type { PokemonCardSummary, PokemonUsageData } from "@pokemon-localdex/store-types";
import { unifiedApi, type ListData, type PaginatedListData } from "../utils/api.js";
import { createLatestRequestGuard, isAbortError } from "../utils/latestRequest.ts";
import { batchExecute, determineKO, describeKO, type KOResult } from "../utils/koCalculation.ts";
import { buildMemberPatchFromUsage } from "../utils/usagePreset.ts";
import { pickDamagingUsageMoves } from "../utils/usageLearnset.ts";

export interface MetaDamageSelfConfig {
  pokemonId: number;
  formId?: number | null;
  nameZh: string;
  nature: string;
  sps: Record<string, number>;
  abilityId?: string;
  abilityName?: string;
  itemId?: string;
  itemName?: string;
  moves: Array<{ id?: number | null; nameZh: string; type?: string }>;
}

export interface MetaDamageMoveResult {
  moveName: string;
  moveType?: string;
  minPercent: number;
  maxPercent: number;
  koText: string;
  koResult: KOResult | null;
}

export interface MetaDamageRow {
  pokemonId: number;
  formId?: number;
  nameZh: string;
  rank?: number;
  imageUrl?: string;
  opponentSet?: {
    itemName?: string;
    abilityName?: string;
    nature?: string;
  };
  best: MetaDamageMoveResult | null;
  moves: MetaDamageMoveResult[];
  error?: string;
}

export interface MetaDamageSummaryCounts {
  ohko: number;
  probable: number;
  two: number;
  fatal: number;
  risk: number;
  safe: number;
}

interface PreviewState {
  mode: "atk" | "def" | null;
  loading: boolean;
  progress: { current: number; total: number };
  rows: MetaDamageRow[];
  summary: string;
  counts: MetaDamageSummaryCounts;
  error: string | null;
  fingerprint: string;
}

interface CachedOpponentEntry {
  card: PokemonCardSummary;
  usage: PokemonUsageData | null;
  usageError?: string;
}

interface BatchDamageItemResponse {
  data?: {
    minPercent?: number;
    maxPercent?: number;
    damageRolls?: number[];
    defenderHp?: number;
  };
  error?: string;
}

const IVS = { hp: 31, atk: 31, def: 31, spa: 31, spd: 31, spe: 31 };
const DAMAGE_BATCH_CHUNK_SIZE = 64;
const META_USAGE_FETCH_CONCURRENCY = 3;

const EMPTY_COUNTS: MetaDamageSummaryCounts = {
  ohko: 0,
  probable: 0,
  two: 0,
  fatal: 0,
  risk: 0,
  safe: 0,
};

/** 前端按 (seasonId, format) 缓存 TOP 12 主流对手及其使用率配置，切换攻/守或微调配装重算时免重复拉取 */
const metaOpponentsCache = new Map<string, Promise<CachedOpponentEntry[]>>();

async function getCachedMetaOpponents(
  seasonId: string,
  format: "double" | "single",
  fetchLimit: number,
): Promise<CachedOpponentEntry[]> {
  const key = `${seasonId}:${format}:${fetchLimit}`;
  const existing = metaOpponentsCache.get(key);
  if (existing) return existing;

  const promise = (async () => {
    const params = new URLSearchParams({
      seasonId,
      format,
      sort: "usage",
      view: "card",
      limit: String(fetchLimit),
    });
    const listResp = await unifiedApi<PaginatedListData<PokemonCardSummary>>(`/pokemon?${params.toString()}`);
    const cards = listResp.data?.list || [];
    if (cards.length === 0) return [];

    return batchExecute(
      cards.map((card) => async (): Promise<CachedOpponentEntry> => {
        const usageParams = new URLSearchParams({ seasonId, format });
        if (card.formId) usageParams.set("formId", String(card.formId));
        try {
          const usageResp = await unifiedApi<PokemonUsageData | null>(
            `/pokemon/${card.id}/usage?${usageParams.toString()}`,
          );
          if (!usageResp.data) {
            return { card, usage: null, usageError: "无使用率配置" };
          }
          return { card, usage: usageResp.data };
        } catch (err) {
          return {
            card,
            usage: null,
            usageError: err instanceof Error ? err.message : "无使用率配置",
          };
        }
      }),
      META_USAGE_FETCH_CONCURRENCY,
    );
  })().catch((err) => {
    metaOpponentsCache.delete(key);
    throw err;
  });

  metaOpponentsCache.set(key, promise);
  return promise;
}

function emptySps(): Record<string, number> {
  return { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 };
}

function toCalcSide(member: {
  pokemonId: string | number;
  formId?: string | number | null;
  nameZh: string;
  nature: string;
  sps?: Record<string, number>;
  abilityId?: string;
  abilityName?: string;
  itemId?: string;
  itemName?: string;
}) {
  return {
    pokemonId: String(member.pokemonId),
    formId: member.formId ? String(member.formId) : "",
    name: member.nameZh,
    level: 50,
    nature: member.nature || "认真",
    abilityId: member.abilityId || "",
    ability: member.abilityName || "",
    itemId: member.itemId || "",
    item: member.itemName || "",
    evs: member.sps && Object.keys(member.sps).length > 0 ? member.sps : emptySps(),
    ivs: IVS,
  };
}

function computeSummary(
  mode: "atk" | "def",
  rows: MetaDamageRow[],
): { summary: string; counts: MetaDamageSummaryCounts } {
  const counts: MetaDamageSummaryCounts = { ...EMPTY_COUNTS };
  if (mode === "atk") {
    for (const row of rows) {
      const ko = row.best?.koResult;
      if (!ko) continue;
      if (ko.n === 1 && ko.guaranteed) counts.ohko += 1;
      else if (ko.n === 1) counts.probable += 1;
      else if (ko.n === 2) counts.two += 1;
    }
    return {
      summary: `TOP ${rows.length} 中 确一 ${counts.ohko} · 乱一 ${counts.probable} · 二击 ${counts.two}`,
      counts,
    };
  }
  for (const row of rows) {
    const ko = row.best?.koResult;
    if (!ko) {
      counts.safe += 1;
      continue;
    }
    if (ko.n === 1 && ko.guaranteed) counts.fatal += 1;
    else if (ko.n === 1) counts.risk += 1;
    else if (ko.n === 2) counts.risk += 1;
    else counts.safe += 1;
  }
  return {
    summary: `TOP ${rows.length} 中 致命 ${counts.fatal} · 高风险 ${counts.risk} · 可承受 ${counts.safe}`,
    counts,
  };
}

function pickBest(moves: MetaDamageMoveResult[]): MetaDamageMoveResult | null {
  if (moves.length === 0) return null;
  return [...moves].sort((a, b) => {
    const an = a.koResult?.n ?? 99;
    const bn = b.koResult?.n ?? 99;
    if (an !== bn) return an - bn;
    if (a.koResult?.guaranteed !== b.koResult?.guaranteed) {
      return a.koResult?.guaranteed ? -1 : 1;
    }
    return (b.maxPercent || 0) - (a.maxPercent || 0);
  })[0];
}

export function buildMetaDamageFingerprint(
  config: MetaDamageSelfConfig,
  mode: "atk" | "def",
  seasonId: string,
  format: string,
): string {
  return JSON.stringify({
    mode,
    seasonId,
    format,
    pokemonId: config.pokemonId,
    formId: config.formId ?? null,
    nature: config.nature,
    sps: config.sps,
    abilityId: config.abilityId || "",
    itemId: config.itemId || "",
    moves: config.moves.map((m) => m.nameZh),
  });
}

export function useMetaDamagePreview() {
  const [state, setState] = useState<PreviewState>({
    mode: null,
    loading: false,
    progress: { current: 0, total: 0 },
    rows: [],
    summary: "",
    counts: EMPTY_COUNTS,
    error: null,
    fingerprint: "",
  });
  const requestGuardRef = useRef(createLatestRequestGuard());

  useEffect(() => {
    const guard = requestGuardRef.current;
    return () => guard.invalidate();
  }, []);

  const reset = useCallback(() => {
    requestGuardRef.current.invalidate();
    setState({
      mode: null,
      loading: false,
      progress: { current: 0, total: 0 },
      rows: [],
      summary: "",
      counts: EMPTY_COUNTS,
      error: null,
      fingerprint: "",
    });
  }, []);

  const run = useCallback(async (opts: {
    mode: "atk" | "def";
    seasonId: string;
    format: "double" | "single";
    self: MetaDamageSelfConfig;
    limit?: number;
  }) => {
    const token = requestGuardRef.current.next();
    const limit = opts.limit ?? 10;
    const fingerprint = buildMetaDamageFingerprint(opts.self, opts.mode, opts.seasonId, opts.format);
    setState({
      mode: opts.mode,
      loading: true,
      progress: { current: 0, total: limit },
      rows: [],
      summary: "",
      counts: EMPTY_COUNTS,
      error: null,
      fingerprint,
    });

    try {
      const cached = await getCachedMetaOpponents(opts.seasonId, opts.format, limit + 2);
      if (!token.isCurrent()) return;

      const opponents = cached
        .filter(
          ({ card }) =>
            !(
              card.id === opts.self.pokemonId &&
              (opts.self.formId == null || card.formId === opts.self.formId)
            ),
        )
        .slice(0, limit);

      if (opponents.length === 0) {
        setState((prev) => ({ ...prev, loading: false, error: "当前赛季没有可对战的主流对手" }));
        return;
      }

      const selfMoves = opts.self.moves.filter((m) => m.nameZh);
      if (opts.mode === "atk" && selfMoves.length === 0) {
        setState((prev) => ({ ...prev, loading: false, error: "当前未配置招式，请在右侧招式表点击 + 添加招式或点击「恢复主流」" }));
        return;
      }

      setState((prev) => ({ ...prev, progress: { current: 0, total: opponents.length } }));

      const selfMember = {
        pokemonId: opts.self.pokemonId,
        formId: opts.self.formId,
        nameZh: opts.self.nameZh,
        nature: opts.self.nature,
        sps: opts.self.sps,
        abilityId: opts.self.abilityId,
        abilityName: opts.self.abilityName,
        itemId: opts.self.itemId,
        itemName: opts.self.itemName,
      };
      const gameType = opts.format === "single" ? "singles" : "doubles";

      const rows: MetaDamageRow[] = new Array(opponents.length);
      interface BatchJob {
        rowIndex: number;
        moveName: string;
        moveType?: string;
        payload: Record<string, unknown>;
      }
      const jobs: BatchJob[] = [];

      opponents.forEach(({ card: opponent, usage, usageError }, rowIndex) => {
        if (!usage) {
          rows[rowIndex] = {
            pokemonId: opponent.id,
            formId: opponent.formId,
            nameZh: opponent.formName || opponent.nameZh,
            rank: opponent.usageRank,
            imageUrl: opponent.image?.url,
            best: null,
            moves: [],
            error: usageError || "无使用率配置",
          };
          return;
        }

        const patch = buildMemberPatchFromUsage(usage, { isChampions: true, spreadIndex: 0 });
        const oppMember = {
          pokemonId: opponent.id,
          formId: opponent.formId,
          nameZh: opponent.formName || opponent.nameZh,
          nature: patch.nature,
          sps: patch.sps,
          abilityId: patch.abilityId,
          abilityName: patch.abilityName,
          itemId: patch.itemId,
          itemName: patch.itemName,
        };

        const moveList = opts.mode === "atk"
          ? selfMoves
          : pickDamagingUsageMoves(usage.moves, 4).map((m) => ({
            id: m.id,
            nameZh: m.nameZh,
            type: m.type,
          }));

        rows[rowIndex] = {
          pokemonId: opponent.id,
          formId: opponent.formId,
          nameZh: opponent.formName || opponent.nameZh,
          rank: opponent.usageRank,
          imageUrl: opponent.image?.url,
          opponentSet: {
            itemName: patch.itemName,
            abilityName: patch.abilityName,
            nature: patch.nature,
          },
          best: null,
          moves: [],
        };

        for (const move of moveList) {
          jobs.push({
            rowIndex,
            moveName: move.nameZh,
            moveType: move.type,
            payload: {
              generation: 0,
              attacker: toCalcSide(opts.mode === "atk" ? selfMember : oppMember),
              defender: toCalcSide(opts.mode === "atk" ? oppMember : selfMember),
              move: { id: move.id ? String(move.id) : "", name: move.nameZh },
              field: { gameType },
            },
          });
        }
      });

      // Evaluate all opponent-move pairs in a single POST /battle/damage/batch request
      // (chunked sequentially only when exceeding backend MaxBatchSize) to avoid
      // concurrent goja runtime spikes on 1C1G servers.
      const completedRowSet = new Set<number>();
      for (let start = 0; start < jobs.length; start += DAMAGE_BATCH_CHUNK_SIZE) {
        if (!token.isCurrent()) return;
        const chunk = jobs.slice(start, start + DAMAGE_BATCH_CHUNK_SIZE);
        const batchResp = await unifiedApi<ListData<BatchDamageItemResponse>>("/battle/damage/batch", {
          method: "POST",
          body: JSON.stringify({ items: chunk.map((j) => j.payload) }),
          signal: token.signal,
        });
        if (!token.isCurrent()) return;

        const batchItems = Array.isArray(batchResp.data?.list) ? batchResp.data.list : [];
        chunk.forEach((job, idx) => {
          const item = batchItems[idx];
          if (!item || item.error || !item.data) {
            rows[job.rowIndex].moves.push({
              moveName: job.moveName,
              moveType: job.moveType,
              minPercent: 0,
              maxPercent: 0,
              koText: item?.error || "计算失败",
              koResult: null,
            });
          } else {
            const data = item.data;
            const rolls = Array.isArray(data.damageRolls) ? data.damageRolls : [];
            const hp = Number(data.defenderHp || 0);
            const koResult = rolls.length > 0 && hp > 0 ? determineKO(rolls, hp) : null;
            rows[job.rowIndex].moves.push({
              moveName: job.moveName,
              moveType: job.moveType,
              minPercent: Number(data.minPercent || 0),
              maxPercent: Number(data.maxPercent || 0),
              koText: describeKO(koResult),
              koResult,
            });
          }
          completedRowSet.add(job.rowIndex);
        });

        setState((prev) => ({
          ...prev,
          progress: { current: Math.min(opponents.length, completedRowSet.size), total: opponents.length },
        }));
      }

      for (const row of rows) {
        if (row && row.moves.length > 0) {
          row.best = pickBest(row.moves);
        }
      }

      if (!token.isCurrent()) return;
      const { summary, counts } = computeSummary(opts.mode, rows);
      setState({
        mode: opts.mode,
        loading: false,
        progress: { current: opponents.length, total: opponents.length },
        rows,
        summary,
        counts,
        error: null,
        fingerprint,
      });
    } catch (err) {
      if (!token.isCurrent() || isAbortError(err)) return;
      setState((prev) => ({
        ...prev,
        loading: false,
        error: err instanceof Error ? err.message : "计算失败",
      }));
    }
  }, []);

  return { ...state, run, reset };
}
