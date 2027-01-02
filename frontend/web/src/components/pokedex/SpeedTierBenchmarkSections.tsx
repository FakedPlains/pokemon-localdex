import ExternalImage from "../ExternalImage.tsx";
import {
  formatSpeedPokemonName,
  type SpeedBenchmarkItem,
  type SpeedFocusEvaluation,
  type SpeedInvestmentSolution,
  type SpeedScenarioSummary,
} from "../../utils/speedTierModel.ts";

interface SpeedTierBenchmarkSectionsProps {
  pokemonId: number;
  formId?: number | null;
  pokemonName: string;
  selfEffectiveSpeed: number;
  trickRoom: boolean;
  activeTabLabel: string;
  searchQuery: string;
  focused: SpeedFocusEvaluation;
  filteredNext: SpeedBenchmarkItem[];
  visibleNext: SpeedBenchmarkItem[];
  defaultNextVisible: number;
  showAllNext: boolean;
  onToggleShowAllNext: () => void;
  solutionMap: Map<string, SpeedInvestmentSolution>;
  filteredBeaten: SpeedBenchmarkItem[];
  visibleBeaten: SpeedBenchmarkItem[];
  defaultBeatenVisible: number;
  showAllBeaten: boolean;
  onToggleShowAllBeaten: () => void;
  scenarios: SpeedScenarioSummary[];
  showScenarios: boolean;
  onToggleShowScenarios: () => void;
  onApplyScenario: (scenarioId: string) => void;
  onTuneToTarget: (sol: SpeedInvestmentSolution) => void;
  onSelectPokemon?: (pokemonId: number, formId?: number) => void;
}

function isSamePokemon(item: SpeedBenchmarkItem, pokemonId: number, formId?: number | null): boolean {
  if (item.pokemonId !== pokemonId) return false;
  if (formId != null && item.formId != null) return item.formId === formId;
  return true;
}

export default function SpeedTierBenchmarkSections({
  pokemonId,
  formId,
  pokemonName,
  selfEffectiveSpeed,
  trickRoom,
  activeTabLabel,
  searchQuery,
  focused,
  filteredNext,
  visibleNext,
  defaultNextVisible,
  showAllNext,
  onToggleShowAllNext,
  solutionMap,
  filteredBeaten,
  visibleBeaten,
  defaultBeatenVisible,
  showAllBeaten,
  onToggleShowAllBeaten,
  scenarios,
  showScenarios,
  onToggleShowScenarios,
  onApplyScenario,
  onTuneToTarget,
  onSelectPokemon,
}: SpeedTierBenchmarkSectionsProps) {
  const scarfScenario = scenarios.find((s) => s.id === "plus1");
  const tailwindScenario = scenarios.find((s) => s.id === "tailwind");

  return (
    <>
      {/* 4. Section A: Next Targets (Actionable, closest ahead of self) */}
      <div className="dex-st-section">
        <div className="dex-st-sec-head">
          <span className="dex-st-sec-title">
            {trickRoom ? "先于我方出手" : "卡在前面 · 差一点就能过"}
            <em className="dex-st-sec-count">{filteredNext.length}</em>
          </span>
          {!searchQuery && filteredNext.length > defaultNextVisible && (
            <button
              type="button"
              className="dex-st-expand-link"
              onClick={onToggleShowAllNext}
            >
              {showAllNext ? "只看最近 4 只" : `展开全部 (${filteredNext.length})`}
            </button>
          )}
        </div>

        {visibleNext.length === 0 ? (
          <div className="dex-st-all-clear">
            {searchQuery ? "没有匹配的更快对手" : `当前速度已${trickRoom ? "慢过" : "领跑"}本视角全部环境对手`}
          </div>
        ) : (
          <div className="dex-st-next-list">
            {visibleNext.map((item) => {
              const sol = solutionMap.get(item.id);
              const isSelf = isSamePokemon(item, pokemonId, formId);
              const displayName = formatSpeedPokemonName(item.nameZh, item.formName);
              return (
                <div
                  key={item.id}
                  className={`dex-st-next-row${item.relation === "tie" ? " is-tie" : ""}${isSelf ? " is-self" : ""}`}
                >
                  <div className="dex-st-opp">
                    {item.usageRank != null && <em className="dex-meta-damage-rank">#{item.usageRank}</em>}
                    {item.imageUrl && (
                      <ExternalImage src={item.imageUrl} alt="" className="dex-meta-damage-icon" />
                    )}
                    <a
                      className="dex-st-opp-name"
                      href={`/pokemon?id=${item.pokemonId}${item.formId ? `&formId=${item.formId}` : ""}`}
                      title={item.resolvedItemName ? `按持有物「${item.resolvedItemName}」解析为该形态（速度种族值 ${item.baseSpe}）` : undefined}
                      onClick={(e) => {
                        e.preventDefault();
                        onSelectPokemon?.(item.pokemonId, item.formId);
                      }}
                    >
                      {displayName.primary}
                      {displayName.suffix && <small>{displayName.suffix}</small>}
                    </a>
                    <span className={`dex-st-build-pill${item.isScarfVariant ? " is-scarf" : ""}`}>
                      {item.buildLabel}
                      {item.usageHint && <em>{item.usageHint}</em>}
                    </span>
                  </div>

                  <div className="dex-st-next-right">
                    <span className="dex-st-opp-speed">{item.speed}</span>
                    <span className={`dex-st-delta${item.relation === "tie" ? " is-tie" : ""}`}>
                      {item.relation === "tie" ? "同速" : `${trickRoom ? "慢" : "差"}${Math.abs(item.margin)}`}
                    </span>
                    {sol && sol.achievable && !sol.alreadyBeating ? (
                      <button
                        type="button"
                        className="dex-st-tune-btn"
                        onClick={() => onTuneToTarget(sol)}
                        title={
                          trickRoom
                            ? `一键调整速度至 ${sol.resultingEffectiveSpeed} 空间先手`
                            : `一键调整速度至 ${sol.resultingEffectiveSpeed} 刚好压过`
                        }
                      >
                        {sol.label}
                      </button>
                    ) : (
                      <span className="dex-st-unreach">{sol?.label || "不可超"}</span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>

      {/* 5. Self Watershed Divider */}
      <div className={`dex-st-watershed${trickRoom ? " is-tr" : ""}`}>
        <span className="dex-st-self-dot" aria-hidden="true" />
        <span className="dex-st-ws-text">
          <strong>{pokemonName}</strong> 当前{trickRoom ? "空间" : ""}速度 <b>{selfEffectiveSpeed}</b>
        </span>
        <span className="dex-st-ws-summary">
          {trickRoom ? "先手" : "已过"} <b>{focused.fasterCount}</b> / {focused.total} 个{activeTabLabel}
          {focused.tieCount > 0 ? ` · ${focused.tieCount} 同速` : ""}
        </span>
      </div>

      {/* 6. Section B: Beaten Opponents (Watershed-first Compact Grid) */}
      <div className="dex-st-section">
        <div className="dex-st-sec-head">
          <span className="dex-st-sec-title">
            {trickRoom ? "我方可先手压制" : `已超越的${activeTabLabel}`}
            <em className="dex-st-sec-count is-good">{filteredBeaten.length}</em>
            {filteredBeaten.length > 0 && (
              <small className="dex-st-sec-note">按最接近当前速度排前</small>
            )}
          </span>
          {!searchQuery && filteredBeaten.length > defaultBeatenVisible && (
            <button
              type="button"
              className="dex-st-expand-link"
              onClick={onToggleShowAllBeaten}
            >
              {showAllBeaten ? "收起列表" : `展开全部 (${filteredBeaten.length})`}
            </button>
          )}
        </div>

        {visibleBeaten.length === 0 ? (
          <div className="dex-st-empty">
            {searchQuery ? "没有匹配的已超越对手" : "当前速度暂未超越本视角内的环境对手，可拉高速度或开启顺风/围巾试算"}
          </div>
        ) : (
          <div className="dex-st-beaten-grid">
            {visibleBeaten.map((item) => {
              const isExact = item.margin <= 2;
              const isSelf = isSamePokemon(item, pokemonId, formId);
              const displayName = formatSpeedPokemonName(item.nameZh, item.formName);
              const fullLabel = displayName.suffix ? `${displayName.primary} ${displayName.suffix}` : displayName.primary;
              return (
                <a
                  key={item.id}
                  className={`dex-st-beaten-card${isExact ? " is-exact" : ""}${isSelf ? " is-self" : ""}`}
                  href={`/pokemon?id=${item.pokemonId}${item.formId ? `&formId=${item.formId}` : ""}`}
                  onClick={(e) => {
                    e.preventDefault();
                    onSelectPokemon?.(item.pokemonId, item.formId);
                  }}
                  title={`#${item.usageRank ?? "—"} ${fullLabel} · ${item.buildLabel} ${item.speed}（${trickRoom ? "比对方慢" : "快"}${item.margin}${item.resolvedItemName ? ` · ${item.resolvedItemName}` : ""}）`}
                >
                  {item.imageUrl && (
                    <ExternalImage src={item.imageUrl} alt="" className="dex-st-beaten-icon" />
                  )}
                  <div className="dex-st-beaten-info">
                    <span className="dex-st-beaten-name">
                      {displayName.primary}
                      {displayName.suffix && <small>{displayName.suffix}</small>}
                    </span>
                    <span className="dex-st-beaten-meta">
                      <span className={item.isScarfVariant ? "is-scarf-text" : ""}>{item.buildLabel}</span>
                      {item.usageRank != null && <em>#{item.usageRank}</em>}
                    </span>
                  </div>
                  <div className="dex-st-beaten-speed">
                    <strong>{item.speed}</strong>
                    <small className={isExact ? "is-exact-text" : ""}>
                      {item.margin === 1 ? "压线+1" : `+${item.margin}`}
                    </small>
                  </div>
                </a>
              );
            })}
          </div>
        )}
      </div>

      {/* 7. Collapsible Multi-Scenario Control Summary */}
      <div className="dex-st-scenario-wrap">
        <button
          type="button"
          className="dex-st-scenario-toggle"
          onClick={onToggleShowScenarios}
          aria-expanded={showScenarios}
        >
          <span>
            多维控速收益：
            {scarfScenario && <> 围巾/+1 可过 <b>{scarfScenario.metaBeatPct}%</b> 热门</>}
            {tailwindScenario && <> · 顺风可过 <b>{tailwindScenario.maxBeatPct}%</b> 极速</>}
          </span>
          <span>{showScenarios ? "收起 ▴" : "展开统计 ▾"}</span>
        </button>

        {showScenarios && (
          <div className="dex-st-scenario-grid">
            {scenarios.map((sc) => (
              <button
                key={sc.id}
                type="button"
                className="dex-st-scenario-card"
                onClick={() => onApplyScenario(sc.id)}
                title={`点击将我方条件切至「${sc.label}」`}
              >
                <div className="dex-st-sc-head">
                  <span>{sc.label}</span>
                  <em>{sc.multiplierText}</em>
                </div>
                <strong className="dex-st-sc-speed">{sc.effectiveSpeed}</strong>
                <div className="dex-st-sc-metrics">
                  <span>热门 {sc.metaBeatPct}%</span>
                  <span>极速 {sc.maxBeatPct}%</span>
                </div>
              </button>
            ))}
          </div>
        )}
      </div>
    </>
  );
}
