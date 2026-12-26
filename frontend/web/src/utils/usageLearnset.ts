/**
 * 将可学招式表与赛季使用率招式合并，供图鉴右栏按使用率排序。
 */
import type { LearnsetRecord, PokemonUsageMove } from "@pokemon-localdex/store-types";

export interface LearnsetMoveWithUsage extends LearnsetRecord {
  usage?: number;
  usageRank?: number;
}

function usageKey(id: number | null | undefined, nameZh: string | undefined): string {
  if (id != null && Number(id) > 0) return `id:${id}`;
  return `name:${nameZh || ""}`;
}

/** 同一招式多种学习方式时只保留第一条，便于按使用率排序。 */
export function dedupeLearnsetByMove(entries: LearnsetRecord[]): LearnsetRecord[] {
  const seen = new Set<string>();
  const result: LearnsetRecord[] = [];
  for (const entry of entries) {
    const key = usageKey(entry.moveId ?? null, entry.moveNameZh);
    if (seen.has(key)) continue;
    seen.add(key);
    result.push(entry);
  }
  return result;
}

export function mergeLearnsetWithUsage(
  learnset: LearnsetRecord[],
  usageMoves: PokemonUsageMove[] | null | undefined,
): LearnsetMoveWithUsage[] {
  const usageByKey = new Map<string, PokemonUsageMove>();
  for (const move of usageMoves || []) {
    usageByKey.set(usageKey(move.id, move.nameZh), move);
    if (move.nameZh) usageByKey.set(`name:${move.nameZh}`, move);
  }

  return learnset.map((entry) => {
    const hit =
      usageByKey.get(usageKey(entry.moveId ?? null, entry.moveNameZh)) ||
      (entry.moveNameZh ? usageByKey.get(`name:${entry.moveNameZh}`) : undefined);
    if (!hit) return { ...entry };
    return { ...entry, usage: hit.usage, usageRank: hit.rank };
  });
}

/** 有使用率的招式按使用率降序，其余保持原顺序接在后面。 */
export function sortLearnsetByUsage(entries: LearnsetMoveWithUsage[]): LearnsetMoveWithUsage[] {
  const ranked: LearnsetMoveWithUsage[] = [];
  const rest: LearnsetMoveWithUsage[] = [];
  for (const entry of entries) {
    if (entry.usage != null && entry.usage > 0) ranked.push(entry);
    else rest.push(entry);
  }
  ranked.sort((a, b) => (b.usage || 0) - (a.usage || 0) || (a.usageRank || 99) - (b.usageRank || 99));
  return [...ranked, ...rest];
}

export function pickDamagingUsageMoves(moves: PokemonUsageMove[] | null | undefined, limit = 4): PokemonUsageMove[] {
  const damaging = (moves || []).filter((move) => move.category !== "变化");
  const source = damaging.length > 0 ? damaging : (moves || []);
  return source.slice(0, limit);
}

export function formatUsagePercent(usage: number | undefined): string {
  if (usage == null) return "—";
  return `${usage.toFixed(1)}%`;
}
