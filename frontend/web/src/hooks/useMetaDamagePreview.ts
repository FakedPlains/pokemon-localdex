import { useCallback, useRef, useState } from "react";
import type { PokemonCardSummary, PokemonUsageData } from "@pokemon-localdex/store-types";
import { unifiedApi } from "../utils/api.js";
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

const IVS = { hp: 31, atk: 31, def: 31, spa: 31, spd: 31, spe: 31 };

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
    const listResp = await unifiedApi<PokemonCardSummary[]>(`/pokemon?${params.toString()}`);
    const cards = listResp.data || [];
    if (cards.length === 0) return [];

    return batchExecute(
      cards.map((card) => async (): Promise<CachedOpponentEntry> => {
        const usageParams = new URLSearchParams({ seasonId, format });
        if (card.formId) usageParams.set("formId", String(card.formId));
        try {
          const usageResp = await unifiedApi<PokemonUsageData>(
            `/pokemon/${card.id}/usage?${usageParams.toString()}`,
          );
          return { card, usage: usageResp.data };
        } catch (err) {
          return {
            card,
            usage: null,
            usageError: err instanceof Error ? err.message : "无使用率配置",
          };
        }
      }),
      6,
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
  const runIdRef = useRef(0);

  const reset = useCallback(() => {
    runIdRef.current += 1;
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
    const runId = ++runIdRef.current;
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
        if (runId !== runIdRef.current) return;
        setState((prev) => ({ ...prev, loading: false, error: "当前赛季没有可对战的主流对手" }));
        return;
      }

      if (runId !== runIdRef.current) return;
      setState((prev) => ({ ...prev, progress: { current: 0, total: opponents.length } }));

      const selfMoves = opts.self.moves.filter((m) => m.nameZh);
      if (opts.mode === "atk" && selfMoves.length === 0) {
        setState((prev) => ({ ...prev, loading: false, error: "当前未配置招式，请在右侧招式表点击 + 添加招式或点击「恢复主流」" }));
        return;
      }

      let done = 0;
      const rows = await batchExecute(
        opponents.map(({ card: opponent, usage, usageError }) => async (): Promise<MetaDamageRow> => {
          if (!usage) {
            done += 1;
            if (runId === runIdRef.current) {
              setState((prev) => ({ ...prev, progress: { current: done, total: opponents.length } }));
            }
            return {
              pokemonId: opponent.id,
              formId: opponent.formId,
              nameZh: opponent.formName || opponent.nameZh,
              rank: opponent.usageRank,
              imageUrl: opponent.image?.url,
              best: null,
              moves: [],
              error: usageError || "无使用率配置",
            };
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

          const moveList = opts.mode === "atk"
            ? selfMoves
            : pickDamagingUsageMoves(usage.moves, 4).map((m) => ({
              id: m.id,
              nameZh: m.nameZh,
              type: m.type,
            }));

          const moveResults = await Promise.all(
            moveList.map(async (move): Promise<MetaDamageMoveResult> => {
              try {
                const payload = {
                  generation: 0,
                  attacker: toCalcSide(opts.mode === "atk" ? selfMember : oppMember),
                  defender: toCalcSide(opts.mode === "atk" ? oppMember : selfMember),
                  move: { id: move.id ? String(move.id) : "", name: move.nameZh },
                  field: { gameType: opts.format === "single" ? "Singles" : "Doubles" },
                };
                const calcResp = await unifiedApi<{
                  minPercent?: number;
                  maxPercent?: number;
                  damageRolls?: number[];
                  defenderHp?: number;
                }>("/battle/damage", {
                  method: "POST",
                  body: JSON.stringify(payload),
                });
                const data = calcResp.data || {};
                const rolls = Array.isArray(data.damageRolls) ? data.damageRolls : [];
                const hp = Number(data.defenderHp || 0);
                const koResult = rolls.length > 0 && hp > 0 ? determineKO(rolls, hp) : null;
                return {
                  moveName: move.nameZh,
                  moveType: move.type,
                  minPercent: Number(data.minPercent || 0),
                  maxPercent: Number(data.maxPercent || 0),
                  koText: describeKO(koResult),
                  koResult,
                };
              } catch (err) {
                return {
                  moveName: move.nameZh,
                  moveType: move.type,
                  minPercent: 0,
                  maxPercent: 0,
                  koText: err instanceof Error ? err.message : "计算失败",
                  koResult: null,
                };
              }
            }),
          );

          done += 1;
          if (runId === runIdRef.current) {
            setState((prev) => ({ ...prev, progress: { current: done, total: opponents.length } }));
          }

          return {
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
            best: pickBest(moveResults),
            moves: moveResults,
          };
        }),
        4,
      );

      if (runId !== runIdRef.current) return;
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
      if (runId !== runIdRef.current) return;
      setState((prev) => ({
        ...prev,
        loading: false,
        error: err instanceof Error ? err.message : "计算失败",
      }));
    }
  }, []);

  return { ...state, run, reset };
}
