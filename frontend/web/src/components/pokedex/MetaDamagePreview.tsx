import { useState } from "react";
import ExternalImage from "../ExternalImage.tsx";
import TypeChip from "../TypeChip.jsx";
import type { MetaDamageRow, MetaDamageSummaryCounts } from "../../hooks/useMetaDamagePreview.ts";
import type { KOResult } from "../../utils/koCalculation.ts";

interface MetaDamagePreviewProps {
  mode: "atk" | "def";
  format: "double" | "single";
  loading: boolean;
  progress: { current: number; total: number };
  rows: MetaDamageRow[];
  summary: string;
  counts: MetaDamageSummaryCounts;
  error: string | null;
  stale: boolean;
  onRecalc: () => void;
  onClose: () => void;
  onSelectPokemon?: (pokemonId: number, formId?: number) => void;
  onOpenCalculator: () => void;
}

function getKoTone(mode: "atk" | "def", ko: KOResult | null | undefined): "danger" | "warn" | "info" | "safe" {
  if (!ko) return "safe";
  if (mode === "atk") {
    if (ko.n === 1 && ko.guaranteed) return "danger";
    if (ko.n === 1) return "warn";
    if (ko.n === 2) return "info";
    return "safe";
  }
  if (ko.n === 1 && ko.guaranteed) return "danger";
  if (ko.n === 1 || ko.n === 2) return "warn";
  return "safe";
}

export default function MetaDamagePreview({
  mode,
  format,
  loading,
  progress,
  rows,
  counts,
  error,
  stale,
  onRecalc,
  onClose,
  onSelectPokemon,
  onOpenCalculator,
}: MetaDamagePreviewProps) {
  const [expandedKey, setExpandedKey] = useState<string | null>(null);

  return (
    <div className="dex-meta-damage">
      <div className="dex-meta-damage-header">
        <div className="dex-meta-damage-title-wrap">
          <strong>{mode === "atk" ? "主流对局速算 · 进攻" : "主流对局速算 · 防守"}</strong>
          <span className="dex-meta-damage-note">
            Champions {format === "single" ? "单打" : "双打"} · 无天气/场地 · 对手默认 TOP1 配装
          </span>
        </div>
        <div className="dex-meta-damage-head-actions">
          <button type="button" className="dex-meta-damage-open-calc" onClick={onOpenCalculator}>
            完整计算器 ↗
          </button>
          <button type="button" className="dex-meta-damage-close" onClick={onClose} title="收起">
            收起
          </button>
        </div>
      </div>

      {stale && (
        <div className="dex-meta-damage-stale-bar">
          <span>当前配装或能力值已变更</span>
          <button type="button" className="dex-meta-damage-stale-btn" onClick={onRecalc}>
            重新计算
          </button>
        </div>
      )}

      {loading && (
        <div className="dex-meta-damage-loading">
          <div className="dex-meta-damage-progress-bar">
            <span
              style={{
                width: `${Math.min(100, Math.round((progress.current / Math.max(progress.total || 10, 1)) * 100))}%`,
              }}
            />
          </div>
          <span className="dex-meta-damage-progress-text">
            正在计算 {progress.current}/{progress.total || 10}
          </span>
        </div>
      )}

      {error && <p className="dex-meta-damage-error">{error}</p>}

      {!loading && rows.length > 0 && (
        <div className="dex-meta-damage-kpis">
          {mode === "atk" ? (
            <>
              <span className="dex-kpi dex-kpi-danger">确一 <b>{counts.ohko}</b></span>
              <span className="dex-kpi dex-kpi-warn">乱一 <b>{counts.probable}</b></span>
              <span className="dex-kpi dex-kpi-info">二击 <b>{counts.two}</b></span>
              <span className="dex-kpi dex-kpi-muted">共 TOP {rows.length}</span>
            </>
          ) : (
            <>
              <span className="dex-kpi dex-kpi-danger">致命 <b>{counts.fatal}</b></span>
              <span className="dex-kpi dex-kpi-warn">高风险 <b>{counts.risk}</b></span>
              <span className="dex-kpi dex-kpi-safe">可承受 <b>{counts.safe}</b></span>
              <span className="dex-kpi dex-kpi-muted">共 TOP {rows.length}</span>
            </>
          )}
        </div>
      )}

      {rows.length > 0 && (
        <div className="dex-meta-damage-table">
          <div className="dex-meta-damage-row dex-meta-damage-head">
            <span>对手</span>
            <span>最优招式</span>
            <span>伤害范围</span>
            <span>判定</span>
          </div>
          {rows.map((row) => {
            const key = `${row.pokemonId}-${row.formId || "d"}`;
            const open = expandedKey === key;
            const tone = getKoTone(mode, row.best?.koResult);
            const barWidth = Math.min(100, Math.max(0, row.best?.maxPercent || 0));

            return (
              <div key={key} className={`dex-meta-damage-block${open ? " is-open" : ""}`}>
                <div
                  className="dex-meta-damage-row"
                  role="button"
                  tabIndex={0}
                  onClick={() => setExpandedKey(open ? null : key)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      setExpandedKey(open ? null : key);
                    }
                  }}
                >
                  <span className="dex-meta-damage-opp">
                    {row.rank != null && <em className="dex-meta-damage-rank">#{row.rank}</em>}
                    {row.imageUrl && <ExternalImage src={row.imageUrl} alt="" className="dex-meta-damage-icon" />}
                    <a
                      href={row.pokemonId ? `#/pokemon?id=${row.pokemonId}${row.formId ? `&formId=${row.formId}` : ""}` : "#/pokedex"}
                      onClick={(e) => {
                        e.preventDefault();
                        e.stopPropagation();
                        onSelectPokemon?.(row.pokemonId, row.formId);
                      }}
                    >
                      {row.nameZh}
                    </a>
                  </span>

                  <span className="dex-meta-damage-move">
                    {row.best?.moveType && <TypeChip type={row.best.moveType} iconOnly />}
                    <span className="dex-meta-damage-move-name">{row.error || row.best?.moveName || "—"}</span>
                  </span>

                  <span className="dex-meta-damage-pct-cell">
                    {row.best ? (
                      <>
                        <span className="dex-meta-damage-pct">
                          {row.best.minPercent.toFixed(1)}–{row.best.maxPercent.toFixed(1)}%
                        </span>
                        <span className="dex-meta-damage-bar">
                          <i className={`dex-tone-${tone}`} style={{ width: `${barWidth}%` }} />
                        </span>
                      </>
                    ) : "—"}
                  </span>

                  <span className={`dex-ko-badge dex-ko-${tone}`}>
                    {row.best?.koText || row.error || "—"}
                  </span>
                </div>

                {open && (
                  <div className="dex-meta-damage-detail">
                    {row.opponentSet && (
                      <div className="dex-meta-damage-opp-set">
                        对手主流：
                        {[row.opponentSet.itemName, row.opponentSet.abilityName, row.opponentSet.nature]
                          .filter(Boolean)
                          .join(" · ") || "暂无详细配置"}
                      </div>
                    )}
                    {row.moves.length > 0 && (
                      <ul className="dex-meta-damage-detail-list">
                        {row.moves.map((move) => {
                          const moveTone = getKoTone(mode, move.koResult);
                          return (
                            <li key={move.moveName}>
                              <span className="dex-meta-damage-move">
                                {move.moveType && <TypeChip type={move.moveType} iconOnly />}
                                <span>{move.moveName}</span>
                              </span>
                              <span className="dex-meta-damage-pct">
                                {move.minPercent.toFixed(1)}–{move.maxPercent.toFixed(1)}%
                              </span>
                              <span className={`dex-ko-badge dex-ko-badge-sm dex-ko-${moveTone}`}>
                                {move.koText}
                              </span>
                            </li>
                          );
                        })}
                      </ul>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
