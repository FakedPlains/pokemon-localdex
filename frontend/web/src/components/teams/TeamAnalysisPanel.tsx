import { useEffect, useMemo, useState } from "react";
import type { ChampionsSeasonSummary } from "@pokemon-localdex/store-types";
import { unifiedApi, type ListData } from "../../utils/api.ts";
import ExternalImage from "../ExternalImage.tsx";
import CustomSelect from "../CustomSelect.jsx";
import TypeChip from "../TypeChip.tsx";
import {
  analyzeTeamDefense,
  analyzeTeamOffense,
  analyzeTeamSpeed,
  validateTeamCompliance,
  type TeamAnalysisMember,
  type ChampionsSeasonRulesData,
} from "../../utils/teamAnalysis.ts";

interface TeamAnalysisPanelProps {
  members: TeamAnalysisMember[];
  teamName?: string;
  format?: string;
  compact?: boolean;
  initialSubTab?: AnalysisSubTab;
  externalSeasonId?: string;
  onClickWeaknessType?: (typeName: string) => void;
}

type AnalysisSubTab = "defense" | "offense" | "speed" | "compliance";

function formatMult(mult: number): string {
  if (mult === 0) return "0";
  if (mult === 0.25) return "¼";
  if (mult === 0.5) return "½";
  if (mult === 1) return "—";
  if (mult === 1.25) return "1.25×";
  if (mult === 2) return "2×";
  if (mult === 4) return "4×";
  return `${mult}×`;
}

function getMultCellClass(mult: number): string {
  if (mult === 0) return "ta-cell-immune";
  if (mult <= 0.25) return "ta-cell-resist-strong";
  if (mult < 1) return "ta-cell-resist";
  if (mult >= 4) return "ta-cell-weak-strong";
  if (mult > 1) return "ta-cell-weak";
  return "ta-cell-neutral";
}

export default function TeamAnalysisPanel({
  members,
  teamName,
  format,
  compact = false,
  initialSubTab,
  externalSeasonId,
  onClickWeaknessType,
}: TeamAnalysisPanelProps) {
  const [subTab, setSubTab] = useState<AnalysisSubTab>(initialSubTab || "defense");
  const [extraMoveInfo, setExtraMoveInfo] = useState<Record<string, { type?: string; category?: string; power?: number }>>({});
  const [baseStatsMap, setBaseStatsMap] = useState<Record<string, Record<string, number>>>({});
  const [seasons, setSeasons] = useState<ChampionsSeasonSummary[]>([]);
  const [selectedSeasonId, setSelectedSeasonId] = useState<string>(externalSeasonId ?? "");
  const [seasonRules, setSeasonRules] = useState<ChampionsSeasonRulesData | null>(null);
  const [rulesLoading, setRulesLoading] = useState(false);

  useEffect(() => {
    if (initialSubTab) setSubTab(initialSubTab);
  }, [initialSubTab]);

  useEffect(() => {
    if (externalSeasonId !== undefined) setSelectedSeasonId(externalSeasonId);
  }, [externalSeasonId]);

  const validMembers = useMemo(
    () => (members || []).filter((m) => m && m.pokemonId),
    [members],
  );

  // 拉取 Champions 赛季列表（用于合规校验）
  useEffect(() => {
    let cancelled = false;
    unifiedApi<ListData<ChampionsSeasonSummary>>("/champions/seasons")
      .then((r) => {
        if (!cancelled) {
          const list = r?.data?.list || [];
          setSeasons(list);
          if (list.length > 0 && externalSeasonId === undefined && !selectedSeasonId) {
            setSelectedSeasonId(String(list[0].id));
          }
        }
      })
      .catch(() => {});
    return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 拉取选定赛季的合规规则
  useEffect(() => {
    if (!selectedSeasonId) {
      setSeasonRules(null);
      return;
    }
    let cancelled = false;
    setRulesLoading(true);
    unifiedApi<ChampionsSeasonRulesData>(`/champions/seasons/${selectedSeasonId}/rules`)
      .then((r) => {
        if (!cancelled) {
          setSeasonRules(r?.data || null);
          setRulesLoading(false);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setSeasonRules(null);
          setRulesLoading(false);
        }
      });
    return () => { cancelled = true; };
  }, [selectedSeasonId]);

  // 批量补全缺失的招式属性/分类与成员种族值（单次 POST /resolve-names）
  useEffect(() => {
    const missingMoves = new Set<string>();
    const missingPokemon: Array<{ key: string; pokemonId: number; formId?: number }> = [];

    for (const m of validMembers) {
      for (const mv of (m.moves || []).filter(Boolean)) {
        if (!m._movesInfo?.[mv]?.type && !extraMoveInfo[mv]?.type) {
          missingMoves.add(mv);
        }
      }
      const key = m.formId ? `${m.pokemonId}-f${m.formId}` : String(m.pokemonId);
      if (!m.baseStats && !baseStatsMap[key]) {
        const pid = Number(m.pokemonId);
        const fid = m.formId ? Number(m.formId) : undefined;
        if (pid > 0) missingPokemon.push({ key, pokemonId: pid, formId: fid });
      }
    }

    if (missingMoves.size === 0 && missingPokemon.length === 0) return;

    let cancelled = false;
    const moveNames = Array.from(missingMoves);
    unifiedApi<{
      pokemon?: Array<{ pokemonId: number; formId: number; baseStats?: Record<string, number> } | null>;
      moves?: Array<{ query?: string; nameZh: string; type?: string; category?: string; power?: number } | null>;
    }>("/resolve-names", {
      method: "POST",
      body: JSON.stringify({
        pokemon: missingPokemon.map((p) => ({ pokemonId: p.pokemonId, formId: p.formId })),
        moves: moveNames.map((q) => ({ query: q })),
      }),
    })
      .then((r) => {
        if (cancelled || !r?.data) return;
        if (r.data.moves && r.data.moves.length > 0) {
          const patch: Record<string, { type?: string; category?: string; power?: number }> = {};
          r.data.moves.forEach((mv, idx) => {
            if (mv) {
              const origName = moveNames[idx];
              patch[origName] = { type: mv.type, category: mv.category, power: mv.power };
              if (mv.nameZh) patch[mv.nameZh] = patch[origName];
            }
          });
          if (Object.keys(patch).length > 0) {
            setExtraMoveInfo((prev) => ({ ...prev, ...patch }));
          }
        }
        if (r.data.pokemon && r.data.pokemon.length > 0) {
          const bsPatch: Record<string, Record<string, number>> = {};
          r.data.pokemon.forEach((pk, idx) => {
            if (pk?.baseStats) {
              bsPatch[missingPokemon[idx].key] = pk.baseStats;
            }
          });
          if (Object.keys(bsPatch).length > 0) {
            setBaseStatsMap((prev) => ({ ...prev, ...bsPatch }));
          }
        }
      })
      .catch(() => {});

    return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [validMembers]);

  const defense = useMemo(() => analyzeTeamDefense(validMembers), [validMembers]);
  const offense = useMemo(() => analyzeTeamOffense(validMembers, extraMoveInfo), [validMembers, extraMoveInfo]);
  const speedAxis = useMemo(() => analyzeTeamSpeed(validMembers, baseStatsMap), [validMembers, baseStatsMap]);
  const compliance = useMemo(
    () => validateTeamCompliance(validMembers, selectedSeasonId ? seasonRules : null),
    [validMembers, selectedSeasonId, seasonRules],
  );

  const seasonSelectOptions = useMemo(
    () => [
      { value: "", label: "仅通用排位规则（Species / Item Clause）" },
      ...seasons.map((s) => ({
        value: String(s.id),
        label: `${s.seasonCode} · ${s.regulationCode}${s.regulationName && s.regulationName !== s.regulationCode ? ` (${s.regulationName})` : ""}`,
      })),
    ],
    [seasons],
  );

  if (validMembers.length === 0) {
    return (
      <div className="team-analysis-empty">
        请先向队伍中添加至少 1 只宝可梦，即可实时查看联防热力表、打击面覆盖、速度轴与赛制合规校验。
      </div>
    );
  }

  const maxSpeedRef = Math.max(220, ...speedAxis.map((s) => s.tailwindSpeed));

  return (
    <div className={`team-analysis-panel${compact ? " team-analysis-compact" : ""}`}>
      {/* 顶部标题与子 Tab */}
      <div className="team-analysis-header">
        <div className="team-analysis-title-group">
          <h4 className="team-analysis-title">
            {teamName ? `「${teamName}」队伍分析` : "队伍综合分析"}
          </h4>
          {format && (
            <span className="team-analysis-format-tag">{format === "doubles" ? "双打" : "单打"}</span>
          )}
        </div>
        <div className="team-analysis-tabs">
          <button
            type="button"
            className={`team-analysis-tab${subTab === "defense" ? " team-analysis-tab-active" : ""}`}
            onClick={() => setSubTab("defense")}
          >
            属性联防
            {defense.majorWeaknesses.length > 0 && (
              <span className="team-analysis-tab-badge team-analysis-badge-warn">
                {defense.majorWeaknesses.length}
              </span>
            )}
          </button>
          <button
            type="button"
            className={`team-analysis-tab${subTab === "offense" ? " team-analysis-tab-active" : ""}`}
            onClick={() => setSubTab("offense")}
          >
            打击覆盖
            <span className="team-analysis-tab-badge">{offense.superCoveredCount}/18</span>
          </button>
          <button
            type="button"
            className={`team-analysis-tab${subTab === "speed" ? " team-analysis-tab-active" : ""}`}
            onClick={() => setSubTab("speed")}
          >
            速度轴
          </button>
          <button
            type="button"
            className={`team-analysis-tab${subTab === "compliance" ? " team-analysis-tab-active" : ""}`}
            onClick={() => setSubTab("compliance")}
          >
            赛制校验
            <span
              className={`team-analysis-tab-badge ${
                compliance.errorCount > 0 ? "team-analysis-badge-err" : "team-analysis-badge-ok"
              }`}
            >
              {compliance.errorCount > 0 ? `${compliance.errorCount}项违规` : "通过"}
            </span>
          </button>
        </div>
      </div>

      {/* ── 1. 属性联防热力表 ── */}
      {subTab === "defense" && (
        <div key="defense" className="team-analysis-body shared-tab-pane">
          {/* 摘要警示条 */}
          <div className="ta-summary-row">
            <div className="ta-summary-card ta-summary-warn">
              <span className="ta-summary-label">共同弱点警示</span>
              <div className="ta-summary-chips">
                {defense.majorWeaknesses.length > 0 ? (
                  defense.majorWeaknesses.map((r) => (
                    <span
                      key={r.typeId}
                      className={`ta-summary-chip-wrap${onClickWeaknessType ? " ta-summary-chip-clickable" : ""}`}
                      onClick={onClickWeaknessType ? () => onClickWeaknessType(r.typeName) : undefined}
                      title={onClickWeaknessType ? `点击从盒子筛选抵抗「${r.typeName}」的宝可梦` : undefined}
                    >
                      <TypeChip type={r.typeName} size="xs" />
                      <small>{r.weakTotal}弱</small>
                    </span>
                  ))
                ) : (
                  <span className="ta-summary-none">联防均衡，无明显共同弱点</span>
                )}
              </div>
            </div>
            <div className="ta-summary-card ta-summary-ok">
              <span className="ta-summary-label">核心抗性优势</span>
              <div className="ta-summary-chips">
                {defense.strongResists.length > 0 ? (
                  defense.strongResists.slice(0, 6).map((r) => (
                    <span key={r.typeId} className="ta-summary-chip-wrap">
                      <TypeChip type={r.typeName} size="xs" />
                      <small>{r.resistTotal}抗</small>
                    </span>
                  ))
                ) : (
                  <span className="ta-summary-none">暂无 3+ 成员共抗属性</span>
                )}
              </div>
            </div>
          </div>

          <div className="ta-table-scroll">
            <table className="ta-defense-table">
              <thead>
                <tr>
                  <th className="ta-th-type">受击属性</th>
                  {validMembers.map((m, idx) => (
                    <th key={idx} className="ta-th-member" title={`${m.nameZh || m.pokemonId}${m.abilityName ? ` (${m.abilityName})` : ""}`}>
                      <div className="ta-member-head">
                        {m.imageUrl && (
                          <ExternalImage className="ta-member-avatar" src={m.imageUrl} alt="" fallbackText="" />
                        )}
                        <span className="ta-member-name">{m.nameZh || `#${idx + 1}`}</span>
                      </div>
                    </th>
                  ))}
                  <th className="ta-th-stat">弱</th>
                  <th className="ta-th-stat">抗/免</th>
                </tr>
              </thead>
              <tbody>
                {defense.rows.map((row) => {
                  const isDanger = row.weakTotal >= 3 || (row.weakTotal >= 2 && row.resistTotal === 0);
                  return (
                    <tr key={row.typeId} className={isDanger ? "ta-row-danger" : ""}>
                      <td className="ta-td-type">
                        <TypeChip type={row.typeName} size="xs" />
                      </td>
                      {row.cells.map((cell) => (
                        <td
                          key={cell.memberIndex}
                          className={`ta-td-cell ${getMultCellClass(cell.multiplier)}`}
                          title={
                            cell.abilityAdjusted
                              ? `${cell.nameZh} 因特性「${cell.abilityName}」承伤变为 ${formatMult(cell.multiplier)}`
                              : `${cell.nameZh} 承受 ${row.typeName} 属性: ${formatMult(cell.multiplier)}`
                          }
                        >
                          {formatMult(cell.multiplier)}
                          {cell.abilityAdjusted && <span className="ta-ability-mark">✦</span>}
                        </td>
                      ))}
                      <td className={`ta-td-count ${row.weakTotal >= 3 ? "ta-count-danger" : row.weakTotal >= 2 ? "ta-count-warn" : ""}`}>
                        {row.weakTotal || "—"}
                      </td>
                      <td className={`ta-td-count ${row.resistTotal >= 3 ? "ta-count-good" : ""}`}>
                        {row.resistTotal || "—"}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <div className="ta-footnote">✦ 表示计入了防御型特性修正（如浮游、引火、储水、避雷针、厚脂肪等）。</div>
        </div>
      )}

      {/* ── 2. 打击面覆盖 ── */}
      {subTab === "offense" && (
        <div key="offense" className="team-analysis-body shared-tab-pane">
          {offense.totalAttackingMoves === 0 ? (
            <div className="team-analysis-empty">
              队伍成员尚未配置攻击招式（仅含变化招式或未配招），请先为成员添加招式。
            </div>
          ) : (
            <>
              <div className="ta-offense-stats">
                <div className="ta-stat-pill">
                  <span className="ta-stat-pill-label">攻击招式数</span>
                  <strong>{offense.totalAttackingMoves}</strong>
                </div>
                <div className="ta-stat-pill ta-stat-pill-good">
                  <span className="ta-stat-pill-label">2× 克制覆盖</span>
                  <strong>{offense.superCoveredCount} / 18</strong>
                </div>
                <div className="ta-stat-pill">
                  <span className="ta-stat-pill-label">未 2× 覆盖</span>
                  <strong>{offense.uncoveredTypes.length}</strong>
                </div>
                {offense.resistedTypes.length > 0 && (
                  <div className="ta-stat-pill ta-stat-pill-danger">
                    <span className="ta-stat-pill-label">严格盲点（&lt;1×）</span>
                    <strong>{offense.resistedTypes.length}</strong>
                  </div>
                )}
              </div>

              <div className="ta-offense-grid">
                {offense.rows.map((row) => {
                  const statusClass =
                    row.bestMultiplier >= 2
                      ? "ta-off-card-super"
                      : row.bestMultiplier < 1
                        ? "ta-off-card-blind"
                        : "ta-off-card-neutral";
                  return (
                    <div
                      key={row.typeId}
                      className={`ta-off-card ${statusClass}`}
                      title={
                        row.superEffectiveMoves.length > 0
                          ? `2× 招式：${row.superEffectiveMoves.map((m) => `${m.memberName}·${m.moveName}`).join("、")}`
                          : "当前无 2× 克制招式"
                      }
                    >
                      <div className="ta-off-card-top">
                        <TypeChip type={row.typeName} size="xs" />
                        <span className="ta-off-mult">
                          {row.bestMultiplier >= 2 ? "2×" : row.bestMultiplier < 1 ? "盲点" : "1×"}
                        </span>
                      </div>
                      <div className="ta-off-card-sub">
                        {row.superEffectiveCount > 0
                          ? `${row.superEffectiveCount} 招克制`
                          : "无克制招式"}
                      </div>
                    </div>
                  );
                })}
              </div>
            </>
          )}
        </div>
      )}

      {/* ── 3. 速度轴 ── */}
      {subTab === "speed" && (
        <div key="speed" className="team-analysis-body shared-tab-pane">
          {speedAxis.length === 0 ? (
            <div className="team-analysis-empty">正在读取成员种族值以计算速度轴…</div>
          ) : (
            <div className="ta-speed-list">
              <div className="ta-speed-head">
                <span>宝可梦</span>
                <span>速度线（Lv.50）</span>
                <span>实数</span>
                <span>围巾(1.5×)</span>
                <span>顺风(2×)</span>
              </div>
              {speedAxis.map((item) => {
                const basePct = Math.min(100, (item.actualSpeed / maxSpeedRef) * 100);
                const scarfPct = Math.min(100, (item.scarfSpeed / maxSpeedRef) * 100);
                const twPct = Math.min(100, (item.tailwindSpeed / maxSpeedRef) * 100);
                return (
                  <div key={item.memberIndex} className="ta-speed-row">
                    <div className="ta-speed-member">
                      {item.imageUrl && (
                        <ExternalImage className="ta-speed-avatar" src={item.imageUrl} alt="" fallbackText="" />
                      )}
                      <div className="ta-speed-meta">
                        <strong>
                          {item.nameZh}
                          {item.hasChoiceScarf && <span className="ta-scarf-tag">围巾</span>}
                        </strong>
                        <small>
                          种族 {item.baseSpe} · {item.nature} · {item.investmentLabel}
                        </small>
                      </div>
                    </div>
                    <div className="ta-speed-bar-wrap">
                      <div className="ta-speed-bar-tw" style={{ width: `${twPct}%` }} title={`顺风: ${item.tailwindSpeed}`} />
                      <div className="ta-speed-bar-scarf" style={{ width: `${scarfPct}%` }} title={`讲究围巾: ${item.scarfSpeed}`} />
                      <div className="ta-speed-bar-base" style={{ width: `${basePct}%` }} title={`基础实数: ${item.actualSpeed}`} />
                    </div>
                    <span className="ta-speed-num ta-speed-num-main">{item.actualSpeed}</span>
                    <span className="ta-speed-num">{item.scarfSpeed}</span>
                    <span className="ta-speed-num">{item.tailwindSpeed}</span>
                  </div>
                );
              })}
              <div className="ta-speed-legend">
                <span><i className="ta-leg-dot ta-leg-base" />基础实数</span>
                <span><i className="ta-leg-dot ta-leg-scarf" />讲究围巾 / +1</span>
                <span><i className="ta-leg-dot ta-leg-tw" />顺风 / 天气提速</span>
              </div>
            </div>
          )}
        </div>
      )}

      {/* ── 4. 赛制合规校验 ── */}
      {subTab === "compliance" && (
        <div key="compliance" className="team-analysis-body shared-tab-pane">
          <div className="ta-compliance-toolbar">
            <label className="ta-compliance-label" htmlFor="ta-season-select">校验赛制：</label>
            <CustomSelect
              id="ta-season-select"
              className="ta-season-select"
              value={selectedSeasonId}
              options={seasonSelectOptions}
              onChange={setSelectedSeasonId}
            />
            {rulesLoading && <span className="ta-rules-loading">加载赛制池…</span>}
            {seasonRules && !rulesLoading && (
              <span className="ta-rules-meta">
                可用池：{seasonRules.pokemonIds.length} 种宝可梦 · {seasonRules.itemIds.length} 种道具
              </span>
            )}
          </div>

          {compliance.issues.length === 0 ? (
            <div className="ta-compliance-pass">
              ✓ 队伍完全通过当前规则校验（无重复宝可梦、无重复道具、全部在赛制可用池内）。
            </div>
          ) : (
            <ul className="ta-compliance-list">
              {compliance.issues.map((issue, idx) => (
                <li key={idx} className={`ta-compliance-item ta-compliance-${issue.severity}`}>
                  <span className="ta-compliance-tag">{issue.category}</span>
                  <span className="ta-compliance-msg">{issue.message}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}
