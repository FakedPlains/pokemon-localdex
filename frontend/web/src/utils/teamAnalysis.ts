/**
 * 队伍综合分析工具模块
 * - 18 属性防御联防分析（含特性免疫/减伤/增伤修正）
 * - 招式打击面覆盖分析
 * - 队内速度轴对比（基础实数 / 讲究围巾 / 顺风）
 * - Champions 赛制合规与配置完整性校验
 */
import {
  TYPE_OPTIONS,
  TYPE_IDS,
  TYPE_CHART_BY_ID,
  STAT_KEYS,
  typeNameToId,
} from "@pokemon-localdex/store-types/constants";
import { calcClassicStat, calcChampionsStat, EV_TOTAL_MAX, SP_TOTAL_MAX } from "./statCalcModel.ts";

export interface TeamAnalysisMember {
  slot?: number;
  configId?: string;
  pokemonId?: string | number;
  formId?: string | number;
  formName?: string;
  nameZh?: string;
  primaryType?: string;
  secondaryType?: string;
  abilityId?: string | number;
  abilityName?: string;
  itemId?: string | number;
  itemName?: string;
  itemImageUrl?: string;
  imageUrl?: string;
  level?: number;
  nature?: string;
  champNature?: string;
  statMode?: "classic" | "champions" | string;
  ivs?: Record<string, number>;
  evs?: Record<string, number>;
  sps?: Record<string, number>;
  moves?: string[];
  _movesInfo?: Record<string, { type?: string; category?: string; power?: number; moveId?: number | string }>;
  baseStats?: Record<string, number> | null;
}

export interface ChampionsSeasonRulesData {
  seasonId: number;
  seasonCode: string;
  regulationId: number;
  regulationCode: string;
  regulationName?: string;
  specialFeature?: string;
  heldItemRule?: string;
  pokemonIds: number[];
  formIds: number[];
  itemIds: number[];
}

/** 特性对受击属性的倍率修正：特性中文名 → { 属性中文名: 倍率乘数 } */
const DEFENSIVE_ABILITY_MODIFIERS: Record<string, Record<string, number>> = {
  浮游: { 地面: 0 },
  飘浮: { 地面: 0 },
  食土: { 地面: 0 },
  蓄电: { 电: 0 },
  避雷针: { 电: 0 },
  电气引擎: { 电: 0 },
  储水: { 水: 0 },
  引水: { 水: 0 },
  干燥皮肤: { 水: 0, 火: 1.25 },
  引火: { 火: 0 },
  焦炭烤炉: { 火: 0 },
  焦香之躯: { 火: 0 },
  食草: { 草: 0 },
  厚脂肪: { 火: 0.5, 冰: 0.5 },
  耐热: { 火: 0.5 },
  水泡: { 火: 0.5 },
  洁净之盐: { 幽灵: 0.5 },
  净盐: { 幽灵: 0.5 },
  毛茸茸: { 火: 2 },
  结实: {},
};

export interface MemberDefenseCell {
  memberIndex: number;
  nameZh: string;
  multiplier: number;
  abilityAdjusted: boolean;
  abilityName?: string;
}

export interface DefenseTypeRow {
  typeId: number;
  typeName: string;
  typeColor: string;
  weak4x: number;
  weak2x: number;
  weakTotal: number;
  neutral: number;
  resistHalf: number;
  resistQuarter: number;
  immune: number;
  resistTotal: number;
  score: number; // resistTotal - weakTotal (正=联防好，负=漏洞)
  cells: MemberDefenseCell[];
}

export interface TeamDefenseSummary {
  rows: DefenseTypeRow[];
  majorWeaknesses: DefenseTypeRow[]; // 共同弱点警示
  strongResists: DefenseTypeRow[];   // 联防优势
}

/**
 * 计算单个宝可梦在指定攻击属性下的承伤倍率（含特性修正）
 */
export function calcMemberDefenseMultiplier(
  member: TeamAnalysisMember,
  attackTypeName: string,
): { multiplier: number; abilityAdjusted: boolean } {
  const atkId = typeNameToId(attackTypeName);
  if (!atkId) return { multiplier: 1, abilityAdjusted: false };
  const row = TYPE_CHART_BY_ID[atkId];
  if (!row) return { multiplier: 1, abilityAdjusted: false };

  const primaryId = typeNameToId(member.primaryType);
  const secondaryId = typeNameToId(member.secondaryType);

  let mult = 1;
  if (primaryId) {
    const idx = TYPE_IDS.indexOf(primaryId);
    if (idx >= 0) mult *= row[idx];
  }
  if (secondaryId && secondaryId !== primaryId) {
    const idx = TYPE_IDS.indexOf(secondaryId);
    if (idx >= 0) mult *= row[idx];
  }

  let abilityAdjusted = false;
  const abilityName = (member.abilityName || "").trim();
  if (abilityName && DEFENSIVE_ABILITY_MODIFIERS[abilityName]) {
    const mod = DEFENSIVE_ABILITY_MODIFIERS[abilityName][attackTypeName];
    if (mod !== undefined) {
      mult *= mod;
      abilityAdjusted = true;
    }
  }

  // 神奇守护特殊处理：非效果拔群均无效
  if (abilityName === "神奇守护" && mult < 2) {
    mult = 0;
    abilityAdjusted = true;
  }

  return { multiplier: mult, abilityAdjusted };
}

/**
 * 分析全队 18 属性防御联防情况
 */
export function analyzeTeamDefense(members: TeamAnalysisMember[]): TeamDefenseSummary {
  const validMembers = (members || []).filter((m) => m && (m.pokemonId || m.primaryType));

  const rows: DefenseTypeRow[] = TYPE_OPTIONS.map((typeOpt) => {
    let weak4x = 0;
    let weak2x = 0;
    let neutral = 0;
    let resistHalf = 0;
    let resistQuarter = 0;
    let immune = 0;

    const cells: MemberDefenseCell[] = validMembers.map((m, idx) => {
      const { multiplier, abilityAdjusted } = calcMemberDefenseMultiplier(m, typeOpt.nameZh);
      if (multiplier === 0) immune++;
      else if (multiplier <= 0.25) resistQuarter++;
      else if (multiplier < 1) resistHalf++;
      else if (multiplier >= 4) weak4x++;
      else if (multiplier > 1) weak2x++;
      else neutral++;

      return {
        memberIndex: idx,
        nameZh: m.nameZh || String(m.pokemonId || `#${idx + 1}`),
        multiplier,
        abilityAdjusted,
        abilityName: abilityAdjusted ? m.abilityName : undefined,
      };
    });

    const weakTotal = weak4x + weak2x;
    const resistTotal = resistHalf + resistQuarter + immune;

    return {
      typeId: typeOpt.id,
      typeName: typeOpt.nameZh,
      typeColor: typeOpt.color,
      weak4x,
      weak2x,
      weakTotal,
      neutral,
      resistHalf,
      resistQuarter,
      immune,
      resistTotal,
      score: resistTotal - weakTotal,
      cells,
    };
  });

  // 共同弱点警示：弱点数 >= 3，或（弱点数 >= 2 且无抗性/免疫）
  const majorWeaknesses = rows
    .filter((r) => r.weakTotal >= 3 || (r.weakTotal >= 2 && r.resistTotal === 0))
    .sort((a, b) => b.weakTotal - a.weakTotal || a.resistTotal - b.resistTotal);

  const strongResists = rows
    .filter((r) => r.resistTotal >= 3 && r.weakTotal <= 1)
    .sort((a, b) => b.resistTotal - a.resistTotal || a.weakTotal - b.weakTotal);

  return { rows, majorWeaknesses, strongResists };
}

export interface OffenseMoveSource {
  memberName: string;
  moveName: string;
  moveType: string;
}

export interface OffenseTypeCoverageRow {
  typeId: number;
  typeName: string;
  typeColor: string;
  bestMultiplier: number; // 对该单属性防守方能打出的最高倍率
  superEffectiveCount: number;
  superEffectiveMoves: OffenseMoveSource[];
}

export interface TeamOffenseSummary {
  totalAttackingMoves: number;
  rows: OffenseTypeCoverageRow[];
  superCoveredCount: number; // 能打出 2x 的属性数（满分 18）
  uncoveredTypes: OffenseTypeCoverageRow[]; // 无法打出 2x 的属性
  resistedTypes: OffenseTypeCoverageRow[];  // 全队最高倍率 < 1（严格打击盲点）
}

function isStatusCategory(category?: string): boolean {
  if (!category) return false;
  const c = category.trim().toLowerCase();
  return c === "变化" || c === "status";
}

/**
 * 分析全队招式打击面覆盖
 */
export function analyzeTeamOffense(
  members: TeamAnalysisMember[],
  extraMoveInfo?: Record<string, { type?: string; category?: string; power?: number }>,
): TeamOffenseSummary {
  const validMembers = (members || []).filter((m) => m && m.pokemonId);
  const attackingMoves: OffenseMoveSource[] = [];

  for (const m of validMembers) {
    const memberName = m.nameZh || String(m.pokemonId || "");
    const moves = (m.moves || []).filter(Boolean);
    for (const moveName of moves) {
      const info = m._movesInfo?.[moveName] || extraMoveInfo?.[moveName];
      if (!info?.type) continue;
      if (isStatusCategory(info.category)) continue;
      attackingMoves.push({
        memberName,
        moveName,
        moveType: info.type,
      });
    }
  }

  const rows: OffenseTypeCoverageRow[] = TYPE_OPTIONS.map((defOpt, defIdx) => {
    let bestMult = attackingMoves.length > 0 ? 0 : 1;
    const superMoves: OffenseMoveSource[] = [];

    for (const mv of attackingMoves) {
      const atkId = typeNameToId(mv.moveType);
      if (!atkId) continue;
      const chartRow = TYPE_CHART_BY_ID[atkId];
      if (!chartRow) continue;
      const mult = chartRow[defIdx] ?? 1;
      if (mult > bestMult) bestMult = mult;
      if (mult >= 2) superMoves.push(mv);
    }

    return {
      typeId: defOpt.id,
      typeName: defOpt.nameZh,
      typeColor: defOpt.color,
      bestMultiplier: bestMult,
      superEffectiveCount: superMoves.length,
      superEffectiveMoves: superMoves,
    };
  });

  const superCoveredCount = rows.filter((r) => r.bestMultiplier >= 2).length;
  const uncoveredTypes = rows.filter((r) => r.bestMultiplier < 2);
  const resistedTypes = attackingMoves.length > 0 ? rows.filter((r) => r.bestMultiplier < 1) : [];

  return {
    totalAttackingMoves: attackingMoves.length,
    rows,
    superCoveredCount,
    uncoveredTypes,
    resistedTypes,
  };
}

export interface SpeedAxisEntry {
  memberIndex: number;
  nameZh: string;
  imageUrl?: string;
  baseSpe: number;
  actualSpeed: number;
  scarfSpeed: number;
  tailwindSpeed: number;
  hasChoiceScarf: boolean;
  effectiveSpeed: number; // 若携带讲究围巾则显示围巾速度
  nature: string;
  statMode: "classic" | "champions";
  investmentLabel: string;
}

/**
 * 分析全队速度轴（Lv.50）
 */
export function analyzeTeamSpeed(
  members: TeamAnalysisMember[],
  baseStatsMap?: Record<string, Record<string, number>>,
): SpeedAxisEntry[] {
  const validMembers = (members || []).filter((m) => m && m.pokemonId);
  const entries: SpeedAxisEntry[] = [];

  validMembers.forEach((m, idx) => {
    const key = m.formId ? `${m.pokemonId}-f${m.formId}` : String(m.pokemonId);
    const bs = m.baseStats || baseStatsMap?.[key] || baseStatsMap?.[String(m.pokemonId)];
    const baseSpe = bs?.spe;
    if (baseSpe === undefined || baseSpe === null) return;

    const isChamp = m.statMode === "champions";
    const nature = isChamp ? (m.champNature || m.nature || "认真") : (m.nature || "认真");
    const level = Number(m.level || 50);

    let actualSpeed: number;
    let investmentLabel: string;
    if (isChamp) {
      const sp = Number(m.sps?.spe ?? 0);
      actualSpeed = calcChampionsStat(baseSpe, sp, nature, "spe");
      investmentLabel = sp > 0 ? `${sp} SP` : "0 SP";
    } else {
      const iv = Number(m.ivs?.spe ?? 31);
      const ev = Number(m.evs?.spe ?? 0);
      actualSpeed = calcClassicStat(baseSpe, iv, ev, level, nature, "spe");
      investmentLabel = ev > 0 ? `${ev} EV` : (iv === 0 ? "0 IV" : "0 EV");
    }

    const itemName = (m.itemName || "").trim();
    const hasChoiceScarf = itemName === "讲究围巾" || itemName.toLowerCase() === "choice scarf";
    const scarfSpeed = Math.floor(actualSpeed * 1.5);
    const tailwindSpeed = actualSpeed * 2;

    entries.push({
      memberIndex: idx,
      nameZh: m.nameZh || String(m.pokemonId),
      imageUrl: m.imageUrl,
      baseSpe,
      actualSpeed,
      scarfSpeed,
      tailwindSpeed,
      hasChoiceScarf,
      effectiveSpeed: hasChoiceScarf ? scarfSpeed : actualSpeed,
      nature,
      statMode: isChamp ? "champions" : "classic",
      investmentLabel,
    });
  });

  return entries.sort((a, b) => b.effectiveSpeed - a.effectiveSpeed || b.actualSpeed - a.actualSpeed);
}

export interface ComplianceIssue {
  severity: "error" | "warning" | "info";
  category: string;
  message: string;
}

export interface TeamComplianceResult {
  passed: boolean;
  errorCount: number;
  warningCount: number;
  issues: ComplianceIssue[];
}

/**
 * 校验队伍基础规范 & Champions 赛制合规性
 */
export function validateTeamCompliance(
  members: TeamAnalysisMember[],
  rules?: ChampionsSeasonRulesData | null,
): TeamComplianceResult {
  const issues: ComplianceIssue[] = [];
  const validMembers = (members || []).filter((m) => m && m.pokemonId);

  if (validMembers.length === 0) {
    issues.push({ severity: "warning", category: "人数", message: "队伍尚无宝可梦成员。" });
  } else if (validMembers.length < 4) {
    issues.push({
      severity: "info",
      category: "人数",
      message: `当前仅配置了 ${validMembers.length} 只宝可梦（标准对战通常需要 6 只）。`,
    });
  } else if (validMembers.length > 6) {
    issues.push({ severity: "error", category: "人数", message: `队伍成员超过 6 只上限（当前 ${validMembers.length} 只）。` });
  }

  // 1. Species Clause（重复图鉴宝可梦）
  const pokeCount = new Map<string, string[]>();
  for (const m of validMembers) {
    const pid = String(m.pokemonId);
    const list = pokeCount.get(pid) || [];
    list.push(m.nameZh || pid);
    pokeCount.set(pid, list);
  }
  for (const [, names] of pokeCount.entries()) {
    if (names.length > 1) {
      issues.push({
        severity: "error",
        category: "Species Clause",
        message: `存在重复宝可梦「${names[0]}」（${names.length} 只），违反同种限制。`,
      });
    }
  }

  // 2. Item Clause（重复道具）
  const itemCount = new Map<string, { name: string; holders: string[] }>();
  for (const m of validMembers) {
    const itemKey = m.itemId ? String(m.itemId) : (m.itemName || "").trim();
    if (!itemKey) continue;
    const rec = itemCount.get(itemKey) || { name: m.itemName || itemKey, holders: [] };
    rec.holders.push(m.nameZh || String(m.pokemonId));
    itemCount.set(itemKey, rec);
  }
  for (const [, rec] of itemCount.entries()) {
    if (rec.holders.length > 1) {
      issues.push({
        severity: "error",
        category: "Item Clause",
        message: `道具「${rec.name}」被重复携带（${rec.holders.join("、")}），排位赛制不允许重复道具。`,
      });
    }
  }

  // 3. 基础配置完整性提醒
  for (const m of validMembers) {
    const name = m.nameZh || String(m.pokemonId);
    const moves = (m.moves || []).filter(Boolean);
    if (moves.length === 0) {
      issues.push({ severity: "warning", category: "配置", message: `「${name}」尚未配置任何招式。` });
    }
    if (!m.abilityName && !m.abilityId) {
      issues.push({ severity: "warning", category: "配置", message: `「${name}」尚未选择特性。` });
    }
    if (m.statMode === "champions") {
      const spTotal = STAT_KEYS.reduce((s, k) => s + Number(m.sps?.[k] ?? 0), 0);
      if (spTotal > SP_TOTAL_MAX) {
        issues.push({
          severity: "error",
          category: "能力点",
          message: `「${name}」SP 总和为 ${spTotal}，超过 Champions 上限 ${SP_TOTAL_MAX}。`,
        });
      }
    } else {
      const evTotal = STAT_KEYS.reduce((s, k) => s + Number(m.evs?.[k] ?? 0), 0);
      if (evTotal > EV_TOTAL_MAX) {
        issues.push({
          severity: "error",
          category: "努力值",
          message: `「${name}」EV 总和为 ${evTotal}，超过上限 ${EV_TOTAL_MAX}。`,
        });
      }
    }
  }

  // 4. Champions 赛制可用池校验
  if (rules) {
    const allowedPids = new Set(rules.pokemonIds || []);
    const allowedFids = new Set(rules.formIds || []);
    const allowedItems = new Set(rules.itemIds || []);
    const seasonLabel = `${rules.seasonCode}${rules.regulationCode ? ` (${rules.regulationCode})` : ""}`;

    if (allowedPids.size > 0 || allowedFids.size > 0) {
      for (const m of validMembers) {
        const pid = Number(m.pokemonId);
        const fid = m.formId ? Number(m.formId) : 0;
        const name = m.nameZh || String(m.pokemonId);
        const formAllowed = fid > 0 && allowedFids.size > 0 ? allowedFids.has(fid) : false;
        const pokeAllowed = pid > 0 && allowedPids.has(pid);

        if (fid > 0 && allowedFids.size > 0) {
          if (!formAllowed && !pokeAllowed) {
            issues.push({
              severity: "error",
              category: "赛制可用池",
              message: `「${name}」不在 ${seasonLabel} 赛制允许出战名单中。`,
            });
          } else if (!formAllowed && pokeAllowed) {
            issues.push({
              severity: "warning",
              category: "形态池",
              message: `「${name}」当前形态未直接列于 ${seasonLabel} 形态池中，请确认具体形态规则。`,
            });
          }
        } else if (!pokeAllowed) {
          issues.push({
            severity: "error",
            category: "赛制可用池",
            message: `「${name}」不在 ${seasonLabel} 赛制允许出战名单中。`,
          });
        }
      }
    }

    if (allowedItems.size > 0) {
      for (const m of validMembers) {
        const iid = Number(m.itemId);
        if (iid > 0 && !allowedItems.has(iid)) {
          issues.push({
            severity: "error",
            category: "赛制道具池",
            message: `「${m.nameZh || m.pokemonId}」携带的「${m.itemName || m.itemId}」不在 ${seasonLabel} 可用道具池中。`,
          });
        }
      }
    }
  }

  const errorCount = issues.filter((i) => i.severity === "error").length;
  const warningCount = issues.filter((i) => i.severity === "warning").length;

  return {
    passed: errorCount === 0,
    errorCount,
    warningCount,
    issues,
  };
}
