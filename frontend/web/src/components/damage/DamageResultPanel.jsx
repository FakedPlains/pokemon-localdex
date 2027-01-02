import { useMemo, useState } from "react";
import TypeChip from "../TypeChip.tsx";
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
      <div className="dc-breakdown-header">伤害修正因素</div>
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
    // Prefer smogon-calc's hazard/EOT-aware KO verdict from backend so the hero badge
    // matches descriptionZh; fall back to local roll math only when backend KO is absent.
    let koResult = null;
    let koText = "";
    if (result.koN > 0 || result.koTextZh) {
      koResult = result.koN > 0
        ? {
            n: result.koN,
            guaranteed: Boolean(result.koGuaranteed),
            percent: typeof result.koChance === "number" ? Math.round(result.koChance * 1000) / 10 : null,
          }
        : null;
      koText = result.koTextZh || describeKO(koResult);
    } else if (rolls.length > 0 && effectiveHp > 0) {
      koResult = determineKO(rolls, effectiveHp);
      koText = describeKO(koResult);
    }
    const killRollCount = effectiveHp > 0 ? rolls.filter((r) => r >= effectiveHp).length : 0;
    // When Focus Sash / Sturdy prevents a turn-1 OHKO (koN > 1), floor remaining HP at 1
    // so the HP bar and roll highlights stay consistent with the 2HKO+ verdict.
    const survivalPreventsOhko = Boolean(result.survivesAtOneHp && result.koN > 1);
    const remainFloor = survivalPreventsOhko ? 1 : 0;
    const minRemainHp = Math.max(remainFloor, effectiveHp - result.max);
    const maxRemainHp = Math.max(remainFloor, effectiveHp - result.min);

    // Remaining HP range as percentage of defender max HP.
    const startPct = maxHp > 0 ? Math.min(100, (effectiveHp / maxHp) * 100) : 100;
    const minRemainPct = maxHp > 0 ? (minRemainHp / maxHp) * 100 : 0;
    const maxRemainPct = maxHp > 0 ? (maxRemainHp / maxHp) * 100 : 0;

    return {
      rolls,
      maxHp,
      effectiveHp,
      koResult,
      koText,
      killRollCount,
      survivalPreventsOhko,
      minRemainHp,
      maxRemainHp,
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
        <div className={`dc-card dc-result-card${calculating ? " dc-result-updating" : ""}`}>
          <div className="dc-result-headline">
            <strong className="dc-result-actor">{result.attackerName}</strong>
            <span className="dc-result-move-tag">
              <span>{result.moveName}</span>
              {result.moveType && <TypeChip type={result.moveType} size="xs" />}
              <span className="dc-result-category">
                {result.category === "physical" ? "物理" : result.category === "status" ? "变化" : "特殊"}
              </span>
              {result.movePower > 0 && (
                <span className="dc-result-move-meta">威力 {result.movePower}</span>
              )}
              {result.moveHits > 1 && (
                <span className="dc-result-move-meta">×{result.moveHits}</span>
              )}
            </span>
            <svg className="dc-result-arrow" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M3 8h10M9 4l4 4-4 4" />
            </svg>
            <strong className="dc-result-actor">{result.defenderName}</strong>
          </div>

          {/* 视觉主角：百分比区间 + KO 判定 + 残血进度条 */}
          {result.defHp > 0 && rollAnalysis && (
            <div className="dc-result-hero">
              <div className="dc-result-percent-row">
                <span className="dc-result-percent">
                  {result.minPercent}% – {result.maxPercent}%
                </span>
                {rollAnalysis.koText && (
                  <span className={`dc-ko-badge ${getKoToneClass(rollAnalysis.koResult)}`}>
                    {rollAnalysis.koText}
                  </span>
                )}
              </div>

              <div className="dc-hp-bar-wrap" title={`防守方 HP: ${rollAnalysis.effectiveHp}/${rollAnalysis.maxHp}`}>
                <div className="dc-hp-bar-track">
                  <div
                    className="dc-hp-bar-safe"
                    style={{
                      width: `${rollAnalysis.minRemainPct}%`,
                      background: getHpColor(rollAnalysis.minRemainPct),
                    }}
                  />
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
                    残余 HP：{rollAnalysis.minRemainHp}–{rollAnalysis.maxRemainHp} / {rollAnalysis.maxHp}
                  </span>
                  {rollAnalysis.survivalPreventsOhko ? (
                    <span className="dc-hp-survive-note">满血保命留 1 HP</span>
                  ) : rollAnalysis.killRollCount > 0 && rollAnalysis.rolls.length > 0 && (
                    <span className="dc-hp-kill-count">
                      {rollAnalysis.killRollCount}/{rollAnalysis.rolls.length} 乱数击杀
                    </span>
                  )}
                </div>
              </div>
            </div>
          )}

          {/* 伤害三列 KPI */}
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

          {(result.recovery?.textZh || result.recoil?.textZh || result.hazardDamage > 0) && (
            <div className="dc-result-extras">
              {result.recovery?.textZh && (
                <span className={`dc-result-extra-chip ${result.recovery.min < 0 ? "is-recoil" : "is-heal"}`}>
                  {result.recovery.textZh}
                </span>
              )}
              {result.recoil?.textZh && (
                <span className="dc-result-extra-chip is-recoil">
                  {result.recoil.textZh}
                </span>
              )}
              {result.hazardDamage > 0 && (
                <span className="dc-result-extra-chip is-hazard">
                  钉子 -{result.hazardDamage} HP
                </span>
              )}
            </div>
          )}

          <BreakdownSection breakdown={result.breakdown} />

          {/* 16 乱数明细 */}
          {rollAnalysis && rollAnalysis.rolls.length > 0 && (
            <div className="dc-rolls-section">
              <button
                type="button"
                className={`dc-rolls-toggle${rollsExpanded ? " is-open" : ""}`}
                aria-expanded={rollsExpanded}
                onClick={() => setRollsExpanded((v) => !v)}
              >
                <span>{rollAnalysis.rolls.length} 乱数明细</span>
                <svg className="dc-chevron-svg" width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M3 4.5L6 7.5L9 4.5" />
                </svg>
              </button>
              {rollsExpanded && (
                <div className="dc-rolls-grid">
                  {rollAnalysis.rolls.map((val, idx) => {
                    const isKill = !rollAnalysis.survivalPreventsOhko && rollAnalysis.effectiveHp > 0 && val >= rollAnalysis.effectiveHp;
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

          {result.description && (
            <div className="dc-result-desc">
              <code>{result.description}</code>
              <button
                type="button"
                className={`dc-result-copy-btn${copied ? " is-copied" : ""}`}
                onClick={handleCopyDesc}
                title="复制计算描述"
              >
                {copied ? "已复制" : "复制"}
              </button>
            </div>
          )}
        </div>
      ) : calculating ? (
        <div className="dc-card dc-result-card dc-result-loading">
          <span className="pulse-dot" aria-hidden="true" />
          <span>正在计算伤害…</span>
        </div>
      ) : (
        <div className="dc-card dc-result-empty">
          <div className="dc-result-empty-icon" aria-hidden="true">
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
              <polyline points="14.5 17.5 3 6 3 3 6 3 17.5 14.5" />
              <line x1="13" y1="19" x2="19" y2="13" />
              <line x1="16" y1="16" x2="20" y2="20" />
              <line x1="19" y1="21" x2="21" y2="19" />
              <polyline points="14.5 6.5 18 3 21 3 21 6 17.5 9.5" />
              <line x1="5" y1="14" x2="9" y2="18" />
              <line x1="7" y1="17" x2="4" y2="20" />
              <line x1="3" y1="19" x2="5" y2="21" />
            </svg>
          </div>
          <p className="dc-result-empty-title">准备开始算伤</p>
          <p className="dc-result-empty-hint">选择攻守双方宝可梦，点选任一招式即可计算伤害</p>
          <div className="dc-result-empty-steps">
            <span>1. 选双方宝可梦</span>
            <span>2. 点招式即时计算</span>
            <span>3. 调场地与状态</span>
          </div>
        </div>
      )}
    </div>
  );
}
