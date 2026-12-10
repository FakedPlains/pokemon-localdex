/**
 * Champions 对战使用率主流配置转换 & 跨页面传参工具
 * - 将 PokemonUsageData 转换为伤害计算器 / 盒子配置补丁
 * - 通过 sessionStorage 支持从图鉴 BattleTab 一键发送到伤害计算器（攻/守）
 */
import type { PokemonUsageData } from "@pokemon-localdex/store-types";
import { STAT_KEYS } from "@pokemon-localdex/store-types/constants";
import { convertSpsToEvs } from "./statCalcModel.ts";

const DAMAGE_TRANSFER_KEY = "localdex_damage_transfer";

export interface UsagePresetPatch {
  nature: string;
  champNature: string;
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

  const topMoves = (usage.moves || []).slice(0, 4);
  const moves = [0, 1, 2, 3].map((i) => topMoves[i]?.nameZh || "");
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
    champNature: nature,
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
    _movesInfo,
  };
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
