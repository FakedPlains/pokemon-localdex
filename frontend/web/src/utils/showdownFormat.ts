/**
 * Pokémon Showdown / Pokepaste 导入导出 & 本地 JSON 备份工具
 *
 * 支持：
 * - 标准英文 Showdown / Pokepaste 文本解析与导出
 * - 中文可读格式解析与导出
 * - 本地盒子与队伍的 JSON 完整备份与恢复
 */
import {
  STAT_KEYS,
  NATURES,
  NATURE_ZH_TO_EN,
  TYPE_ZH_TO_EN,
  TYPE_EN_TO_ZH,
} from "@pokemon-localdex/store-types/constants";
import { convertSpsToEvs } from "./statCalcModel.ts";

const SHOWDOWN_STAT_TO_KEY: Record<string, string> = {
  hp: "hp",
  atk: "atk",
  def: "def",
  spa: "spa",
  spd: "spd",
  spe: "spe",
  // 中文别名
  攻击: "atk",
  物攻: "atk",
  防御: "def",
  物防: "def",
  特攻: "spa",
  特防: "spd",
  速度: "spe",
};

const KEY_TO_SHOWDOWN_STAT: Record<string, string> = {
  hp: "HP",
  atk: "Atk",
  def: "Def",
  spa: "SpA",
  spd: "SpD",
  spe: "Spe",
};

const KEY_TO_ZH_STAT: Record<string, string> = {
  hp: "HP",
  atk: "攻击",
  def: "防御",
  spa: "特攻",
  spd: "特防",
  spe: "速度",
};

const NATURE_EN_TO_ZH: Record<string, string> = Object.fromEntries(
  NATURES.map((n) => [n.nameEn.toLowerCase(), n.nameZh]),
);
const NATURE_ZH_SET = new Set(NATURES.map((n) => n.nameZh));

export interface ParsedShowdownSet {
  nickname?: string;
  species: string;
  gender?: "M" | "F";
  item: string;
  ability: string;
  level: number;
  shiny: boolean;
  teraType: string;
  nature: string; // 归一化为中文性格名
  evs: Record<string, number>;
  ivs: Record<string, number>;
  moves: string[];
}

function defaultEvs(): Record<string, number> {
  return { hp: 0, atk: 0, def: 0, spa: 0, spd: 0, spe: 0 };
}

function defaultIvs(): Record<string, number> {
  return { hp: 31, atk: 31, def: 31, spa: 31, spd: 31, spe: 31 };
}

function normalizeNature(raw: string): string {
  const s = raw.trim();
  if (!s) return "认真";
  if (NATURE_ZH_SET.has(s)) return s;
  const en = NATURE_EN_TO_ZH[s.toLowerCase()];
  if (en) return en;
  return "认真";
}

function normalizeTeraType(raw: string): string {
  const s = raw.trim();
  if (!s) return "";
  if (TYPE_ZH_TO_EN[s]) return s;
  const matched = Object.entries(TYPE_EN_TO_ZH).find(([en]) => en.toLowerCase() === s.toLowerCase());
  return matched ? matched[1] : s;
}

function parseStatLine(body: string, base: Record<string, number>): Record<string, number> {
  const result = { ...base };
  const parts = body.split(/[/,，]/);
  for (const part of parts) {
    const trimmed = part.trim();
    if (!trimmed) continue;
    // 支持 "252 SpA" 或 "SpA 252" 或 "252 特攻" 或 "特攻 252"
    let m = trimmed.match(/^(\d+)\s*([A-Za-z\u4e00-\u9fff]+)$/);
    if (m) {
      const val = Number(m[1]);
      const key = SHOWDOWN_STAT_TO_KEY[m[2].toLowerCase()] || SHOWDOWN_STAT_TO_KEY[m[2]];
      if (key && Number.isFinite(val)) result[key] = val;
      continue;
    }
    m = trimmed.match(/^([A-Za-z\u4e00-\u9fff]+)\s*[:：]?\s*(\d+)$/);
    if (m) {
      const key = SHOWDOWN_STAT_TO_KEY[m[1].toLowerCase()] || SHOWDOWN_STAT_TO_KEY[m[1]];
      const val = Number(m[2]);
      if (key && Number.isFinite(val)) result[key] = val;
    }
  }
  return result;
}

/**
 * 解析一段 Pokepaste / Showdown 文本（支持 1~N 只宝可梦，兼容中/英文）
 */
export function parseShowdownText(rawText: string): ParsedShowdownSet[] {
  if (!rawText || !rawText.trim()) return [];
  const normalized = rawText.replace(/\r\n/g, "\n").trim();

  // 按空行拆分块；如果没有空行但出现多个招式块后的新首行，也能容错切分
  const blocks = normalized
    .split(/\n\s*\n+/)
    .map((b) => b.split("\n").map((l) => l.trim()).filter(Boolean))
    .filter((lines) => lines.length > 0);

  const results: ParsedShowdownSet[] = [];

  for (const lines of blocks) {
    const firstLine = lines[0];
    if (!firstLine || firstLine.startsWith("===")) continue;

    // 解析首行：Nickname (Species) (M/F) @ Item  或  Species @ Item
    let leftPart = firstLine;
    let item = "";
    const atIdx = firstLine.indexOf("@");
    if (atIdx >= 0) {
      leftPart = firstLine.slice(0, atIdx).trim();
      item = firstLine.slice(atIdx + 1).trim();
    }

    let gender: "M" | "F" | undefined;
    const genderMatch = leftPart.match(/\s*\(([MF])\)\s*$/);
    if (genderMatch) {
      gender = genderMatch[1] as "M" | "F";
      leftPart = leftPart.slice(0, genderMatch.index).trim();
    }

    let nickname: string | undefined;
    let species = leftPart;
    // 形如 "MyNick (Flutter Mane)" → nickname="MyNick", species="Flutter Mane"
    const nickMatch = leftPart.match(/^(.+?)\s*\(([^()]+)\)\s*$/);
    if (nickMatch) {
      const candidateSpecies = nickMatch[2].trim();
      // 排除 "(M)"/"(F)" 或中文形态括号（如 "喷火龙（超级喷火龙X）" 一般是全角括号，半角时若是英文或短名则当作 species）
      if (candidateSpecies && candidateSpecies !== "M" && candidateSpecies !== "F") {
        nickname = nickMatch[1].trim();
        species = candidateSpecies;
      }
    }

    const set: ParsedShowdownSet = {
      nickname,
      species: species.trim(),
      gender,
      item,
      ability: "",
      level: 50,
      shiny: false,
      teraType: "",
      nature: "认真",
      evs: defaultEvs(),
      ivs: defaultIvs(),
      moves: [],
    };

    for (let i = 1; i < lines.length; i++) {
      const line = lines[i];

      if (/^(Ability|特性)\s*[:：]/i.test(line)) {
        set.ability = line.replace(/^(Ability|特性)\s*[:：]/i, "").trim();
      } else if (/^(Level|等级)\s*[:：]/i.test(line)) {
        const lv = parseInt(line.replace(/^(Level|等级)\s*[:：]/i, "").trim(), 10);
        if (Number.isFinite(lv) && lv >= 1 && lv <= 100) set.level = lv;
      } else if (/^(Shiny|闪光|异色)\s*[:：]/i.test(line)) {
        const v = line.replace(/^(Shiny|闪光|异色)\s*[:：]/i, "").trim().toLowerCase();
        set.shiny = v === "yes" || v === "true" || v === "是";
      } else if (/^(Tera Type|太晶属性)\s*[:：]/i.test(line)) {
        set.teraType = normalizeTeraType(line.replace(/^(Tera Type|太晶属性)\s*[:：]/i, "").trim());
      } else if (/^(EVs|努力值)\s*[:：]/i.test(line)) {
        set.evs = parseStatLine(line.replace(/^(EVs|努力值)\s*[:：]/i, "").trim(), set.evs);
      } else if (/^(IVs|个体值)\s*[:：]/i.test(line)) {
        set.ivs = parseStatLine(line.replace(/^(IVs|个体值)\s*[:：]/i, "").trim(), set.ivs);
      } else if (/^(Nature|性格)\s*[:：]/i.test(line)) {
        set.nature = normalizeNature(line.replace(/^(Nature|性格)\s*[:：]/i, "").trim());
      } else if (/^[A-Za-z]+\s+Nature$/i.test(line)) {
        const nat = line.replace(/\s+Nature$/i, "").trim();
        set.nature = normalizeNature(nat);
      } else if (/^[-•·]\s*/.test(line)) {
        const mv = line.replace(/^[-•·]\s*/, "").trim();
        if (mv && set.moves.length < 4) set.moves.push(mv);
      }
    }

    if (set.species) {
      results.push(set);
    }
  }

  return results;
}

export interface ShowdownExportMember {
  nameZh?: string;
  nameEn?: string;
  formName?: string;
  formNameEn?: string;
  itemName?: string;
  itemNameEn?: string;
  abilityName?: string;
  abilityNameEn?: string;
  level?: number;
  isShiny?: boolean;
  teraType?: string;
  nature?: string;
  champNature?: string;
  statMode?: "classic" | "champions" | string;
  evs?: Record<string, number>;
  sps?: Record<string, number>;
  ivs?: Record<string, number>;
  moves?: string[];
  movesEn?: string[];
}

/**
 * 将单只宝可梦配置导出为 Showdown / Pokepaste 文本
 */
export function formatPokemonToShowdown(
  member: ShowdownExportMember,
  lang: "en" | "zh" = "en",
): string {
  const isEn = lang === "en";
  const speciesName = isEn
    ? (member.formNameEn || member.nameEn || member.nameZh || "Unknown")
    : (member.formName && member.formName !== "默认形态" && member.formName !== member.nameZh
      ? `${member.nameZh} (${member.formName})`
      : (member.nameZh || member.nameEn || "未知"));

  const itemName = isEn ? (member.itemNameEn || member.itemName || "") : (member.itemName || "");
  const abilityName = isEn ? (member.abilityNameEn || member.abilityName || "") : (member.abilityName || "");

  const lines: string[] = [];
  lines.push(itemName ? `${speciesName} @ ${itemName}` : speciesName);

  if (abilityName) {
    lines.push(isEn ? `Ability: ${abilityName}` : `特性: ${abilityName}`);
  }

  const level = Number(member.level || 50);
  if (level !== 100) {
    lines.push(isEn ? `Level: ${level}` : `等级: ${level}`);
  }

  if (member.isShiny) {
    lines.push(isEn ? "Shiny: Yes" : "异色: 是");
  }

  if (member.teraType && member.teraType !== "none") {
    const teraStr = isEn ? (TYPE_ZH_TO_EN[member.teraType] || member.teraType) : member.teraType;
    lines.push(isEn ? `Tera Type: ${teraStr}` : `太晶属性: ${teraStr}`);
  }

  // EVs（如果是 Champions 模式则转换为等价经典 EV 以便 Showdown 兼容）
  const effectiveEvs = member.statMode === "champions" && member.sps
    ? convertSpsToEvs(member.sps)
    : (member.evs || {});

  const statLabels = isEn ? KEY_TO_SHOWDOWN_STAT : KEY_TO_ZH_STAT;
  const evParts = STAT_KEYS
    .filter((k) => Number(effectiveEvs[k] || 0) > 0)
    .map((k) => `${effectiveEvs[k]} ${statLabels[k]}`);
  if (evParts.length > 0) {
    lines.push(`${isEn ? "EVs" : "努力值"}: ${evParts.join(" / ")}`);
  }

  // Nature
  const rawNature = member.statMode === "champions"
    ? (member.champNature || member.nature || "认真")
    : (member.nature || "认真");
  if (isEn) {
    const natureEn = NATURE_ZH_TO_EN[rawNature] || "Serious";
    lines.push(`${natureEn} Nature`);
  } else {
    lines.push(`性格: ${rawNature}`);
  }

  // IVs（仅输出非 31 的项）
  const ivs = member.ivs || {};
  const ivParts = STAT_KEYS
    .filter((k) => ivs[k] !== undefined && Number(ivs[k]) !== 31)
    .map((k) => `${ivs[k]} ${statLabels[k]}`);
  if (ivParts.length > 0) {
    lines.push(`${isEn ? "IVs" : "个体值"}: ${ivParts.join(" / ")}`);
  }

  // Moves
  const movesList = (member.moves || []).filter(Boolean);
  movesList.forEach((mv, idx) => {
    const disp = isEn ? (member.movesEn?.[idx] || mv) : mv;
    lines.push(`- ${disp}`);
  });

  return lines.join("\n");
}

/**
 * 将整支队伍导出为 Showdown / Pokepaste 文本
 */
export function formatTeamToShowdown(
  members: ShowdownExportMember[],
  lang: "en" | "zh" = "en",
): string {
  return (members || [])
    .filter((m) => m && (m.nameZh || m.nameEn))
    .map((m) => formatPokemonToShowdown(m, lang))
    .join("\n\n");
}

// ═══════════════════════════════════════════════
// 本地 JSON 完整备份与恢复
// ═══════════════════════════════════════════════

export interface LocalDexBackupPayload {
  version: number;
  exportedAt: string;
  box: Record<string, unknown>[];
  teams: Record<string, unknown>[];
}

export function createLocalBackupPayload(
  box: Record<string, unknown>[],
  teams: Record<string, unknown>[],
): string {
  const payload: LocalDexBackupPayload = {
    version: 1,
    exportedAt: new Date().toISOString(),
    box: Array.isArray(box) ? box : [],
    teams: Array.isArray(teams) ? teams : [],
  };
  return JSON.stringify(payload, null, 2);
}

export function parseLocalBackupPayload(jsonText: string): LocalDexBackupPayload {
  let parsed: unknown;
  try {
    parsed = JSON.parse(jsonText);
  } catch {
    throw new Error("备份文件不是有效的 JSON 格式。");
  }
  if (!parsed || typeof parsed !== "object") {
    throw new Error("备份文件内容无效。");
  }
  const obj = parsed as Record<string, unknown>;
  if (!Array.isArray(obj.box) && !Array.isArray(obj.teams)) {
    throw new Error("备份文件缺少 box 或 teams 数据字段。");
  }
  return {
    version: Number(obj.version || 1),
    exportedAt: typeof obj.exportedAt === "string" ? obj.exportedAt : "",
    box: Array.isArray(obj.box) ? (obj.box as Record<string, unknown>[]) : [],
    teams: Array.isArray(obj.teams) ? (obj.teams as Record<string, unknown>[]) : [],
  };
}
