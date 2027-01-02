/**
 * localStorage 数据迁移工具（v7：纯 ID 持久化 + 策略 1 独立快照）
 *
 * 相比旧版逐条发请求，v7 合并全部待解析实体为单次 POST /api/resolve-names：
 * 1. 展开旧队伍中仅存 { slot, configId } 的引用成员为独立快照（保留 sourceConfigId）
 * 2. 批量将旧中文名（pokemonId/formName/itemId/abilityId/moves）解析为数字 ID
 * 3. 通过 normalizeConfigForStorage 剥离所有服务端冗余字段，仅持久化纯 ID 与用户配置数值
 */

import { unifiedApi } from "./api.ts";
import {
  BOX_KEY,
  TEAMS_KEY,
  generateLocalId,
  normalizeConfigForStorage,
} from "./teamStorage.js";
import { notifyBoxChanged, notifyTeamsChanged } from "./boxFly.ts";
import { primeEntityCache } from "./entityHydration.ts";

const MIGRATION_FLAG = "localdex_migration_v7";

function readJSON(key) {
  try {
    const parsed = JSON.parse(localStorage.getItem(key) || "[]");
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function toPosInt(value) {
  if (value === null || value === undefined || value === "") return null;
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : null;
}

/**
 * 批量解析并归一化任意 box / teams 数组为纯 ID 格式（v7 启动迁移与旧 JSON 备份恢复共用）
 */
export async function migrateRawLocalData(rawBox, rawTeams) {
  const boxList = Array.isArray(rawBox) ? rawBox.map((c) => ({ ...c })) : [];
  const teamList = Array.isArray(rawTeams) ? rawTeams.map((t) => ({ ...t })) : [];

  const boxById = new Map(boxList.map((c) => [String(c.configId || ""), c]));

  // 1. 展开旧队伍引用为完整草稿（保留 sourceConfigId）
  const expandedTeams = teamList.map((t) => {
    const members = (Array.isArray(t.members) ? t.members : []).map((m, idx) => {
      if (!m) return null;
      if (!m.pokemonId && m.configId && boxById.has(String(m.configId))) {
        return {
          ...boxById.get(String(m.configId)),
          slot: m.slot ?? (idx + 1),
          sourceConfigId: String(m.configId),
          memberId: m.memberId || generateLocalId(),
        };
      }
      return {
        ...m,
        slot: m.slot ?? (idx + 1),
        sourceConfigId: m.sourceConfigId || (m.configId ? String(m.configId) : undefined),
        memberId: m.memberId || generateLocalId(),
      };
    }).filter(Boolean);
    return { ...t, members };
  });

  const allConfigs = [
    ...boxList,
    ...expandedTeams.flatMap((t) => t.members || []),
  ];

  // 2. 收集全部需要通过 /resolve-names 补全数字 ID 的查询项
  const pokeQueries = [];
  const pokeSlots = []; // { cfg }
  const itemQueries = [];
  const itemSlots = [];
  const abilityQueries = [];
  const abilitySlots = [];
  const moveQueries = [];
  const moveSlots = []; // { cfg, idx }

  for (const cfg of allConfigs) {
    if (!cfg || typeof cfg !== "object") continue;

    const pid = toPosInt(cfg.pokemonId);
    const fid = toPosInt(cfg.formId);
    if (!pid || !fid) {
      const query = cfg.formName || cfg.nameZh || (typeof cfg.pokemonId === "string" && !pid ? cfg.pokemonId : "");
      if (pid || fid || query) {
        pokeQueries.push({
          ...(pid ? { pokemonId: pid } : {}),
          ...(fid ? { formId: fid } : {}),
          ...(query ? { query } : {}),
        });
        pokeSlots.push(cfg);
      }
    }

    const iid = toPosInt(cfg.itemId);
    if (!iid) {
      const itemQuery = cfg.itemName || (typeof cfg.itemId === "string" ? cfg.itemId : "");
      if (itemQuery) {
        itemQueries.push({ query: itemQuery });
        itemSlots.push(cfg);
      }
    }

    const aid = toPosInt(cfg.abilityId);
    if (!aid) {
      const abQuery = cfg.abilityName || (typeof cfg.abilityId === "string" ? cfg.abilityId : "");
      if (abQuery) {
        abilityQueries.push({ query: abQuery });
        abilitySlots.push(cfg);
      }
    }

    // 若尚未有数字 moveIds，则从 moves + _movesInfo 提取或加入批量解析
    if (!Array.isArray(cfg.moveIds) || cfg.moveIds.length === 0) {
      const rawMoves = Array.isArray(cfg.moves) ? cfg.moves : [];
      const infoMap = cfg._movesInfo && typeof cfg._movesInfo === "object" ? cfg._movesInfo : {};
      const resolvedMoveIds = [];
      rawMoves.forEach((mv) => {
        if (!mv) return;
        const directId = toPosInt(mv) || (typeof mv === "string" && infoMap[mv] ? toPosInt(infoMap[mv].moveId ?? infoMap[mv].id) : null);
        if (directId) {
          resolvedMoveIds.push(directId);
        } else if (typeof mv === "string" && mv.trim()) {
          const targetIdx = resolvedMoveIds.length;
          resolvedMoveIds.push(0);
          moveQueries.push({ query: mv.trim() });
          moveSlots.push({ arr: resolvedMoveIds, idx: targetIdx });
        }
      });
      cfg.moveIds = resolvedMoveIds;
    }
  }

  // 3. 单次批量请求补全全部缺失 ID
  if (
    pokeQueries.length > 0 ||
    itemQueries.length > 0 ||
    abilityQueries.length > 0 ||
    moveQueries.length > 0
  ) {
    const res = await unifiedApi("/resolve-names", {
      method: "POST",
      body: JSON.stringify({
        ...(pokeQueries.length > 0 ? { pokemon: pokeQueries } : {}),
        ...(itemQueries.length > 0 ? { items: itemQueries } : {}),
        ...(abilityQueries.length > 0 ? { abilities: abilityQueries } : {}),
        ...(moveQueries.length > 0 ? { moves: moveQueries } : {}),
      }),
    });
    const d = res?.data;
    if (d) {
      primeEntityCache({
        pokemon: (d.pokemon || []).filter(Boolean),
        items: (d.items || []).filter(Boolean),
        abilities: (d.abilities || []).filter(Boolean),
        moves: (d.moves || []).filter(Boolean),
      });

      (d.pokemon || []).forEach((pk, i) => {
        if (!pk) return;
        pokeSlots[i].pokemonId = pk.pokemonId;
        pokeSlots[i].formId = pk.formId;
      });
      (d.items || []).forEach((it, i) => {
        if (!it) return;
        itemSlots[i].itemId = it.id;
      });
      (d.abilities || []).forEach((ab, i) => {
        if (!ab) return;
        abilitySlots[i].abilityId = ab.id;
      });
      (d.moves || []).forEach((mv, i) => {
        if (!mv) return;
        moveSlots[i].arr[moveSlots[i].idx] = mv.id;
      });
    }
  }

  // 4. 全部清洗为纯 ID 持久化结构
  const now = Date.now();
  const normalizedBox = boxList
    .map((c) => {
      // 如果旧 configName 恰好等于物种名，置空以便展示实时水合的物种名
      const cleaned = { ...c };
      if (cleaned.configName && cleaned.nameZh && cleaned.configName === cleaned.nameZh) {
        cleaned.configName = "";
      }
      return normalizeConfigForStorage(cleaned, { forTeamMember: false, now: c.updatedAt || now });
    })
    .filter((c) => c && c.pokemonId);

  const normalizedTeams = expandedTeams.map((t) => {
    const members = (t.members || [])
      .map((m, idx) => normalizeConfigForStorage({ ...m, slot: idx + 1 }, { forTeamMember: true, now }))
      .filter((m) => m && m.pokemonId)
      .slice(0, 6);
    const seasonId = toPosInt(t.seasonId);
    return {
      teamId: t.teamId ? String(t.teamId) : generateLocalId(),
      name: typeof t.name === "string" ? t.name : "",
      format: t.format === "doubles" ? "doubles" : "singles",
      ...(seasonId ? { seasonId } : {}),
      members,
      createdAt: t.createdAt || now,
      updatedAt: t.updatedAt || now,
    };
  });

  return { box: normalizedBox, teams: normalizedTeams };
}

function needsMigration() {
  if (localStorage.getItem(MIGRATION_FLAG)) return false;

  const box = readJSON(BOX_KEY);
  const teams = readJSON(TEAMS_KEY);
  if (box.length === 0 && teams.length === 0) {
    localStorage.setItem(MIGRATION_FLAG, "done");
    return false;
  }
  return true;
}

export async function runMigrationIfNeeded() {
  try {
    if (!needsMigration()) return;

    const rawBox = readJSON(BOX_KEY);
    const rawTeams = readJSON(TEAMS_KEY);
    const { box, teams } = await migrateRawLocalData(rawBox, rawTeams);
    localStorage.setItem(BOX_KEY, JSON.stringify(box));
    localStorage.setItem(TEAMS_KEY, JSON.stringify(teams));
    localStorage.setItem(MIGRATION_FLAG, "done");
    notifyBoxChanged();
    notifyTeamsChanged();
  } catch (err) {
    console.error("[LocalDex Migration v7] 迁移失败:", err);
    try {
      localStorage.removeItem(MIGRATION_FLAG);
    } catch {
      // Ignore storage access errors in private mode / restricted WebViews.
    }
  }
}
