import { useMemo, useState } from "react";
import TypeChip from "../TypeChip.jsx";
import { determineKO, describeKO } from "../../utils/koCalculation.ts";

/** 因素类别对应的图标/标签 */
const CATEGORY_LABELS = {
  type: "属性",
  stab: "本属性",
  weather: "天气",
  terrain: "场地",
  ability: "特性",
  item: "道具",
  field: "场地效果",
  status: "状态",
  critical: "暴击",
};

function FactorChip({ factor }) {
  const effectClass = factor.effect === "boost"
    ? "dc-factor-boost"
    : factor.effect === "reduce"
      ? "dc-factor-reduce"
      : "dc-factor-neutral";

  return (
    <span className={`dc-factor-chip ${effectClass}`} title={factor.value || ""}>
      <span className="dc-factor-category">{CATEGORY_LABELS[factor.category] || factor.category}</span>
      <span className="dc-factor-name">{factor.name}</span>
      {factor.value && <span className="dc-factor-value">{factor.value}</span>}
    </span>
  );
}

function BreakdownSection({ breakdown }) {
  if (!breakdown || !breakdown.factors || breakdown.factors.length === 0) {
    return null;
  }

  return (
    <div className="dc-breakdown">
      <div className="dc-breakdown-header">伤害因素</div>
      <div className="dc-breakdown-factors">
        {breakdown.factors.map((factor, idx) => (
          <FactorChip key={`${factor.category}-${factor.name}-${idx}`} factor={factor} />
        ))}
      </div>
    </div>
  );
}

function getKoToneClass(koResult) {
  if (!koResult) return "dc-ko-badge--none";
  if (koResult.n === 1 && koResult.guaranteed) return "dc-ko-badge--ohko";
  if (koResult.n === 1) return "dc-ko-badge--ohko-prob";
  if (koResult.n === 2) return "dc-ko-badge--2hko";
  return "dc-ko-badge--multi";
}

function getHpColor(remainPct) {
  if (remainPct <= 0) return "#E8453C";
  if (remainPct <= 25) return "#EF4444";
  if (remainPct <= 50) return "#F59E0B";
  return "#22C55E";
}

export default function DamageResultPanel({ result, calculating }) {
  const [rollsExpanded, setRollsExpanded] = useState(true);
  const [copied, setCopied] = useState(false);

  const rollAnalysis = useMemo(() => {
    if (!result) return null;
    const rolls = Array.isArray(result.damageRolls) ? result.damageRolls : [];
    const maxHp = Number(result.defHp || 0);
    const effectiveHp = result.defCurHp > 0 && result.defCurHp <= maxHp ? Number(result.defCurHp) : maxHp;
    const koResult = rolls.length > 0 && effectiveHp > 0 ? determineKO(rolls, effectiveHp) : null;
    const koText = effectiveHp > 0 ? describeKO(koResult) : "";
    const killRollCount = effectiveHp > 0 ? rolls.filter((r) => r >= effectiveHp).length : 0;

    // 残血区间（占满血百分比）
    const startPct = maxHp > 0 ? Math.min(100, (effectiveHp / maxHp) * 100) : 100;
    const minRemainPct = maxHp > 0 ? Math.max(0, ((effectiveHp - result.max) / maxHp) * 100) : 0;
    const maxRemainPct = maxHp > 0 ? Math.max(0, ((effectiveHp - result.min) / maxHp) * 100) : 0;

    return {
      rolls,
      maxHp,
      effectiveHp,
      koResult,
      koText,
      killRollCount,
      startPct,
      minRemainPct,
      maxRemainPct,
    };
  }, [result]);

  const handleCopyDesc = () => {
    if (!result?.description) return;
    navigator.clipboard?.writeText(result.description).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    }).catch(() => {});
  };

  return (
    <div className="dc-result-section">
      {result ? (
        <div className={`dc-result-card${calculating ? " dc-result-updating" : ""}`}>
          <div className="dc-result-headline">
            <strong>{result.attackerName}</strong>
            <span> 的 {result.moveName}</span>
            {result.moveType && <TypeChip type={result.moveType} size="sm" />}
            <span className="dc-result-category">{result.category === "physical" ? "物理" : "特殊"}</span>
            <span> → </span>
            <strong>{result.defenderName}</strong>
          </div>

          <div className="dc-result-numbers">
            <div className="dc-result-num">
              <span className="dc-result-label">最小</span>
              <span className="dc-result-value">{result.min}</span>
            </div>
            <div className="dc-result-num dc-result-num-main">
              <span className="dc-result-label">平均</span>
              <span className="dc-result-value">{result.average}</span>
            </div>
            <div className="dc-result-num">
              <span className="dc-result-label">最大</span>
              <span className="dc-result-value">{result.max}</span>
            </div>
          </div>

          {result.defHp > 0 && rollAnalysis && (
            <div className="dc-result-hp-block">
              <div className="dc-result-percent-row">
                <span className="dc-result-percent">
                  {result.minPercent}% - {result.maxPercent}% HP
                </span>
                {rollAnalysis.koText && (
                  <span className={`dc-ko-badge ${getKoToneClass(rollAnalysis.koResult)}`}>
                    {rollAnalysis.koText}
                  </span>
                )}
              </div>

              {/* 残余 HP 可视化条 */}
              <div className="dc-hp-bar-wrap" title={`防守方 HP: ${rollAnalysis.effectiveHp}/${rollAnalysis.maxHp}`}>
                <div className="dc-hp-bar-track">
                  {/* 最大伤害后的残血（确定保留部分） */}
                  <div
                    className="dc-hp-bar-safe"
                    style={{
                      width: `${rollAnalysis.minRemainPct}%`,
                      background: getHpColor(rollAnalysis.minRemainPct),
                    }}
                  />
                  {/* 乱数波动区间 */}
                  <div
                    className="dc-hp-bar-range"
                    style={{
                      left: `${rollAnalysis.minRemainPct}%`,
                      width: `${Math.max(0, rollAnalysis.maxRemainPct - rollAnalysis.minRemainPct)}%`,
                    }}
                  />
                </div>
                <div className="dc-hp-bar-meta">
                  <span>
                    剩余 HP：{Math.max(0, rollAnalysis.effectiveHp - result.max)}–{Math.max(0, rollAnalysis.effectiveHp - result.min)} / {rollAnalysis.maxHp}
                  </span>
                  {rollAnalysis.killRollCount > 0 && rollAnalysis.rolls.length > 0 && (
                    <span className="dc-hp-kill-count">
                      {rollAnalysis.killRollCount}/{rollAnalysis.rolls.length} 乱数击杀
                    </span>
                  )}
                </div>
              </div>
            </div>
          )}

          {/* 16 乱数明细 */}
          {rollAnalysis && rollAnalysis.rolls.length > 0 && (
            <div className="dc-rolls-section">
              <button
                type="button"
                className="dc-rolls-toggle"
                onClick={() => setRollsExpanded((v) => !v)}
              >
                <span>{rollAnalysis.rolls.length} 乱数明细</span>
                <span className="dc-rolls-toggle-arrow">{rollsExpanded ? "▴" : "▾"}</span>
              </button>
              {rollsExpanded && (
                <div className="dc-rolls-grid">
                  {rollAnalysis.rolls.map((val, idx) => {
                    const isKill = rollAnalysis.effectiveHp > 0 && val >= rollAnalysis.effectiveHp;
                    return (
                      <span
                        key={idx}
                        className={`dc-roll-chip${isKill ? " dc-roll-chip-kill" : ""}`}
                        title={
                          rollAnalysis.maxHp > 0
                            ? `乱数 #${idx + 1}: ${val} (${((val / rollAnalysis.maxHp) * 100).toFixed(1)}%)${isKill ? " · 击杀" : ""}`
                            : `乱数 #${idx + 1}: ${val}`
                        }
                      >
                        {val}
                      </span>
                    );
                  })}
                </div>
              )}
            </div>
          )}

          <BreakdownSection breakdown={result.breakdown} />
          {result.description && (
            <div className="dc-result-desc">
              <code>{result.description}</code>
              <button
                type="button"
                className="dc-result-copy-btn"
                onClick={handleCopyDesc}
                title="复制计算描述"
              >
                {copied ? "已复制" : "复制"}
              </button>
            </div>
          )}
        </div>
      ) : calculating ? (
        <div className="dc-result-card dc-result-loading">
          <span>计算中...</span>
        </div>
      ) : (
        <div className="dc-result-empty">
          <p>选择攻守双方宝可梦并点击招式开始计算</p>
        </div>
      )}
    </div>
  );
}
