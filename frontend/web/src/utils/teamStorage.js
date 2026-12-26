/**
 * localStorage 存储工具 —— 管理宝可梦配置（Box）和队伍（Teams）
 *
 * 持久化约定（纯 ID 优先）：
 *   localdex_box: StoredPokemonConfig[]  — 独立配置，仅持久化数字 ID 与用户配置数值
 *   localdex_teams: StoredTeam[]         — 队伍列表，成员为独立快照（策略 1），可选记录 sourceConfigId
 *
 * 所有名称、形态名、属性、官图、闪光图、种族值、招式元数据均由 entityHydration.ts
 * 通过 POST /api/resolve-names 批量按 ID 水合，不再冗余落盘。
 */

import {
  STAT_KEYS,
  natureNameToId,
  typeNameToId,
} from "@pokemon-localdex/store-types/constants";
import { notifyBoxChanged, notifyTeamsChanged } from "./boxFly.ts";

export const BOX_KEY = "localdex_box";
export const TEAMS_KEY = "localdex_teams";

const DEFAULT_NATURE_ID = 13; // 认真 (Serious)

export function generateLocalId() {
  return Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
}

function toPositiveInt(value) {
  if (value === null || value === undefined || value === "") return null;
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : null;
}

function normalizeStatBlock(raw, fallbackVal) {
  const out = {};
  for (const k of STAT_KEYS) {
    const v = raw && raw[k] !== undefined && raw[k] !== "" ? Number(raw[k]) : fallbackVal;
    out[k] = Number.isFinite(v) ? v : fallbackVal;
  }
  return out;
}

function extractMoveIds(raw) {
  const out = [];
  if (Array.isArray(raw?.moveIds)) {
    for (const id of raw.moveIds) {
      const n = toPositiveInt(id);
      if (n && !out.includes(n)) out.push(n);
      if (out.length >= 4) break;
    }
    return out;
  }

  // 从旧字段 moves + _movesInfo 提取 moveId
  if (Array.isArray(raw?.moves)) {
    const infoMap = raw._movesInfo && typeof raw._movesInfo === "object" ? raw._movesInfo : {};
    for (const mv of raw.moves) {
      if (!mv) continue;
      let id = toPositiveInt(mv);
      if (!id && typeof mv === "object") {
        id = toPositiveInt(mv.id ?? mv.moveId);
      }
      if (!id && typeof mv === "string" && infoMap[mv]) {
        id = toPositiveInt(infoMap[mv].moveId ?? infoMap[mv].id);
      }
      if (id && !out.includes(id)) out.push(id);
      if (out.length >= 4) break;
    }
  }
  return out;
}

/**
 * 将任意配置对象归一化为纯 ID 持久化结构（剥离所有服务端派生字段）
 */
export function normalizeConfigForStorage(raw, options = {}) {
  if (!raw || typeof raw !== "object") return null;
  const { forTeamMember = false, now = Date.now() } = options;

  const pokemonId = toPositiveInt(raw.pokemonId);
  const formId = toPositiveInt(raw.formId);
  const itemId = toPositiveInt(raw.itemId);
  const abilityId = toPositiveInt(raw.abilityId);
  const moveIds = extractMoveIds(raw);

  const natureId =
    toPositiveInt(raw.natureId) ??
    natureNameToId(raw.nature) ??
    DEFAULT_NATURE_ID;
  const champNatureId =
    toPositiveInt(raw.champNatureId) ??
    natureNameToId(raw.champNature) ??
    natureId;
  const teraTypeId =
    toPositiveInt(raw.teraTypeId) ??
    (raw.teraType && raw.teraType !== "none" ? (typeNameToId(raw.teraType) ?? null) : null);

  const statMode = raw.statMode === "champions" ? "champions" : "classic";
  const levelNum = Number(raw.level);
  const level = Number.isFinite(levelNum) && levelNum >= 1 && levelNum <= 100 ? Math.round(levelNum) : 50;

  const normalized = {
    pokemonId,
    formId,
    itemId,
    abilityId,
    moveIds,
    natureId,
    champNatureId,
    ...(teraTypeId ? { teraTypeId } : {}),
    level,
    isShiny: Boolean(raw.isShiny),
    statMode,
    ivs: normalizeStatBlock(raw.ivs, 31),
    evs: normalizeStatBlock(raw.evs, 0),
    sps: normalizeStatBlock(raw.sps, 0),
  };

  if (typeof raw.configName === "string" && raw.configName.trim()) {
    normalized.configName = raw.configName.trim();
  }

  if (forTeamMember) {
    normalized.memberId = raw.memberId ? String(raw.memberId) : generateLocalId();
    if (raw.slot !== undefined) normalized.slot = Number(raw.slot) || 1;
    const srcId = raw.sourceConfigId || raw.configId;
    if (srcId) normalized.sourceConfigId = String(srcId);
  } else {
    normalized.configId = raw.configId ? String(raw.configId) : generateLocalId();
    normalized.createdAt = raw.createdAt || now;
    normalized.updatedAt = now;
  }

  return normalized;
}

/**
 * 将盒子配置复制为队伍独立成员快照（策略 1）
 */
export function createTeamMemberSnapshot(boxConfig, slot) {
  const base = normalizeConfigForStorage(boxConfig, { forTeamMember: true });
  if (!base) return null;
  return {
    ...base,
    memberId: generateLocalId(),
    slot: Number(slot) || 1,
    sourceConfigId: boxConfig?.configId ? String(boxConfig.configId) : base.sourceConfigId,
  };
}

// ── 通用读写 ──

function readJSON(key) {
  try {
    const parsed = JSON.parse(localStorage.getItem(key) || "[]");
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function writeJSON(key, data) {
  localStorage.setItem(key, JSON.stringify(data));
  if (key === BOX_KEY) notifyBoxChanged();
  if (key === TEAMS_KEY) notifyTeamsChanged();
}

// ══════════════════════════════════════════════
//  宝可梦盒子（独立配置）
// ══════════════════════════════════════════════

export function getBox() {
  return readJSON(BOX_KEY);
}

export function getBoxConfig(configId) {
  if (!configId) return undefined;
  return getBox().find((c) => String(c.configId) === String(configId));
}

export function saveBoxConfig(config) {
  const box = getBox();
  const now = Date.now();
  const existingIdx = config?.configId
    ? box.findIndex((c) => String(c.configId) === String(config.configId))
    : -1;
  const createdAt = existingIdx >= 0 ? (box[existingIdx].createdAt || now) : (config?.createdAt || now);
  const normalized = normalizeConfigForStorage(
    { ...config, createdAt },
    { forTeamMember: false, now },
  );
  if (!normalized) return null;

  if (existingIdx >= 0) {
    box[existingIdx] = normalized;
  } else {
    box.push(normalized);
  }

  writeJSON(BOX_KEY, box);
  return normalized;
}

export function deleteBoxConfig(configId) {
  const box = getBox().filter((c) => String(c.configId) !== String(configId));
  writeJSON(BOX_KEY, box);
}

export function duplicateBoxConfig(configId) {
  const original = getBoxConfig(configId);
  if (!original) return null;
  const now = Date.now();
  const baseLabel = original.configName ? `${original.configName} (副本)` : "";
  const copy = normalizeConfigForStorage(
    {
      ...original,
      configId: generateLocalId(),
      configName: baseLabel,
      createdAt: now,
    },
    { forTeamMember: false, now },
  );
  const box = getBox();
  box.push(copy);
  writeJSON(BOX_KEY, box);
  return copy;
}

/**
 * 策略 1 反向同步：将队伍成员快照同步更新回来源盒子配置，或另存为新盒子配置
 */
export function syncMemberToBox(member, { createNew = false } = {}) {
  if (!member?.pokemonId) return null;
  const sourceId = !createNew && member.sourceConfigId ? String(member.sourceConfigId) : "";
  const existing = sourceId ? getBoxConfig(sourceId) : null;
  if (existing) {
    const updated = saveBoxConfig({
      ...member,
      configId: existing.configId,
      configName: member.configName || existing.configName || "",
      createdAt: existing.createdAt,
    });
    return { mode: "updated", config: updated };
  }
  const created = saveBoxConfig({
    ...member,
    configId: undefined,
  });
  return { mode: "created", config: created };
}

// ══════════════════════════════════════════════
//  队伍管理
// ══════════════════════════════════════════════

export function getTeams() {
  return readJSON(TEAMS_KEY);
}

export function getTeam(teamId) {
  if (!teamId) return undefined;
  return getTeams().find((t) => String(t.teamId) === String(teamId));
}

export function saveTeam(team) {
  const teams = getTeams();
  const now = Date.now();
  const existingIdx = team?.teamId
    ? teams.findIndex((t) => String(t.teamId) === String(team.teamId))
    : -1;

  const boxMap = new Map(getBox().map((c) => [String(c.configId), c]));
  const rawMembers = Array.isArray(team?.members) ? team.members : [];
  const members = [];
  for (let i = 0; i < rawMembers.length && members.length < 6; i++) {
    const raw = rawMembers[i];
    if (!raw) continue;
    // 兼容旧引用结构 { slot, configId } -> 展开为独立快照
    const source = (!raw.pokemonId && raw.configId && boxMap.has(String(raw.configId)))
      ? { ...boxMap.get(String(raw.configId)), slot: raw.slot ?? (i + 1), sourceConfigId: raw.configId }
      : raw;
    if (!toPositiveInt(source.pokemonId)) continue;
    const normalized = normalizeConfigForStorage(
      { ...source, slot: members.length + 1 },
      { forTeamMember: true, now },
    );
    if (normalized) members.push(normalized);
  }

  const seasonId = toPositiveInt(team?.seasonId);
  const saved = {
    teamId: team?.teamId ? String(team.teamId) : generateLocalId(),
    name: typeof team?.name === "string" ? team.name : "",
    format: team?.format === "doubles" ? "doubles" : "singles",
    ...(seasonId ? { seasonId } : {}),
    members,
    createdAt: existingIdx >= 0 ? (teams[existingIdx].createdAt || now) : (team?.createdAt || now),
    updatedAt: now,
  };

  if (existingIdx >= 0) {
    teams[existingIdx] = saved;
  } else {
    teams.push(saved);
  }

  writeJSON(TEAMS_KEY, teams);
  return saved;
}

export function deleteTeam(teamId) {
  const teams = getTeams().filter((t) => String(t.teamId) !== String(teamId));
  writeJSON(TEAMS_KEY, teams);
}

export function duplicateTeam(teamId) {
  const original = getTeam(teamId);
  if (!original) return null;
  const now = Date.now();
  const members = (original.members || []).map((m, idx) => ({
    ...m,
    memberId: generateLocalId(),
    slot: idx + 1,
  }));
  return saveTeam({
    ...original,
    teamId: "",
    name: (original.name || "未命名队伍") + " (副本)",
    members,
    createdAt: now,
  });
}

export function replaceAllLocalData(box, teams) {
  const normalizedBox = (Array.isArray(box) ? box : [])
    .map((c) => normalizeConfigForStorage(c, { forTeamMember: false }))
    .filter((c) => c && c.pokemonId);
  writeJSON(BOX_KEY, normalizedBox);

  const boxMap = new Map(normalizedBox.map((c) => [String(c.configId), c]));
  const normalizedTeams = (Array.isArray(teams) ? teams : []).map((t) => {
    const members = (Array.isArray(t?.members) ? t.members : [])
      .map((m, idx) => {
        const src = (!m?.pokemonId && m?.configId && boxMap.has(String(m.configId)))
          ? { ...boxMap.get(String(m.configId)), slot: m.slot ?? (idx + 1), sourceConfigId: m.configId }
          : m;
        return normalizeConfigForStorage(
          { ...src, slot: idx + 1 },
          { forTeamMember: true },
        );
      })
      .filter((m) => m && m.pokemonId)
      .slice(0, 6);
    const seasonId = toPositiveInt(t?.seasonId);
    return {
      teamId: t?.teamId ? String(t.teamId) : generateLocalId(),
      name: typeof t?.name === "string" ? t.name : "",
      format: t?.format === "doubles" ? "doubles" : "singles",
      ...(seasonId ? { seasonId } : {}),
      members,
      createdAt: t?.createdAt || Date.now(),
      updatedAt: t?.updatedAt || Date.now(),
    };
  });
  writeJSON(TEAMS_KEY, normalizedTeams);
}

// ══════════════════════════════════════════════
//  辅助：解析队伍成员（兼容旧 configId 引用并按 slot 排序）
// ══════════════════════════════════════════════

export function resolveTeamMembers(team) {
  if (!team?.members || !Array.isArray(team.members)) return [];
  const box = getBox();
  const boxMap = new Map(box.map((c) => [String(c.configId), c]));

  return [...team.members]
    .sort((a, b) => (Number(a?.slot) || 0) - (Number(b?.slot) || 0))
    .map((m, idx) => {
      if (!m?.pokemonId && m?.configId && boxMap.has(String(m.configId))) {
        return {
          ...boxMap.get(String(m.configId)),
          slot: Number(m.slot) || idx + 1,
          sourceConfigId: String(m.configId),
          memberId: m.memberId || `legacy-${m.configId}-${idx}`,
        };
      }
      return {
        ...m,
        slot: Number(m?.slot) || idx + 1,
      };
    });
}
