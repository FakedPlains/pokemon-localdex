import { useMemo } from "react";
import TypeChip from "../TypeChip.tsx";
import {
  analyzeTeamDefense,
  analyzeTeamOffense,
  analyzeTeamSpeed,
  validateTeamCompliance,
  type ChampionsSeasonRulesData,
  type TeamAnalysisMember,
} from "../../utils/teamAnalysis.ts";

export type AnalysisSubTabKey = "defense" | "offense" | "speed" | "compliance";

interface TeamHealthBarProps {
  members: TeamAnalysisMember[];
  seasonRules: ChampionsSeasonRulesData | null;
  analysisOpen: boolean;
  activeSubTab: AnalysisSubTabKey;
  onToggleAnalysis: (tab?: AnalysisSubTabKey) => void;
  onClickWeaknessType: (typeName: string) => void;
}

export default function TeamHealthBar({
  members,
  seasonRules,
  analysisOpen,
  activeSubTab,
  onToggleAnalysis,
  onClickWeaknessType,
}: TeamHealthBarProps) {
  const validMembers = useMemo(
    () => (members || []).filter((m) => m && m.pokemonId),
    [members],
  );

  const defense = useMemo(() => analyzeTeamDefense(validMembers), [validMembers]);
  const offense = useMemo(() => analyzeTeamOffense(validMembers), [validMembers]);
  const speedAxis = useMemo(() => analyzeTeamSpeed(validMembers), [validMembers]);
  const compliance = useMemo(
    () => validateTeamCompliance(validMembers, seasonRules),
    [validMembers, seasonRules],
  );

  if (validMembers.length === 0) {
    return (
      <div className="team-health-bar team-health-bar-empty">
        <span>从右侧盒子池点选/拖拽，或点击下方空槽添加宝可梦，这里将实时呈现联防弱点、打击覆盖、速度轴与赛制校验。</span>
      </div>
    );
  }

  const fastest = speedAxis[0];

  return (
    <div className="team-health-bar">
      {/* 1. 联防弱点（点击属性芯片联动筛选右侧盒子） */}
      <div
        className={`team-health-pill team-health-weak${analysisOpen && activeSubTab === "defense" ? " is-active" : ""}`}
        onClick={() => onToggleAnalysis("defense")}
        role="button"
        tabIndex={0}
      >
        <span className="thb-label">共同弱点</span>
        <div className="thb-weak-chips">
          {defense.majorWeaknesses.length > 0 ? (
            defense.majorWeaknesses.slice(0, 4).map((row) => (
              <button
                key={row.typeId}
                type="button"
                className="thb-weak-btn"
                title={`点击从盒子筛出抵抗/免疫「${row.typeName}」的宝可梦`}
                onClick={(e) => {
                  e.stopPropagation();
                  onClickWeaknessType(row.typeName);
                }}
              >
                <TypeChip type={row.typeName} size="xs" />
                <span className="thb-weak-num">{row.weakTotal}弱</span>
              </button>
            ))
          ) : (
            <span className="thb-ok-text">联防均衡 ✓</span>
          )}
        </div>
      </div>

      {/* 2. 打击面 */}
      <button
        type="button"
        className={`team-health-pill${analysisOpen && activeSubTab === "offense" ? " is-active" : ""}`}
        onClick={() => onToggleAnalysis("offense")}
      >
        <span className="thb-label">2× 打击覆盖</span>
        <strong className="thb-val">
          {offense.superCoveredCount}<small>/18</small>
        </strong>
      </button>

      {/* 3. 最快速度 */}
      <button
        type="button"
        className={`team-health-pill${analysisOpen && activeSubTab === "speed" ? " is-active" : ""}`}
        onClick={() => onToggleAnalysis("speed")}
      >
        <span className="thb-label">队内极速</span>
        <strong className="thb-val">
          {fastest ? (
            <>
              {fastest.effectiveSpeed}
              <small> {fastest.nameZh}{fastest.hasChoiceScarf ? "·围巾" : ""}</small>
            </>
          ) : "—"}
        </strong>
      </button>

      {/* 4. 赛制校验 */}
      <button
        type="button"
        className={`team-health-pill${compliance.errorCount > 0 ? " is-err" : " is-ok"}${analysisOpen && activeSubTab === "compliance" ? " is-active" : ""}`}
        onClick={() => onToggleAnalysis("compliance")}
      >
        <span className="thb-label">规则校验</span>
        <strong className="thb-val">
          {compliance.errorCount > 0 ? `${compliance.errorCount} 项违规` : "通过 ✓"}
        </strong>
      </button>

      {/* 展开/收起完整分析按钮 */}
      <button
        type="button"
        className="thb-expand-btn"
        onClick={() => onToggleAnalysis()}
      >
        {analysisOpen ? "收起详表" : "展开分析"}
      </button>
    </div>
  );
}
