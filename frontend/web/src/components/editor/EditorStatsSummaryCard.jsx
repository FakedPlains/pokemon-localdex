import { STAT_KEYS, STAT_LABELS } from "@pokemon-localdex/store-types/constants";

/**
 * Compact stat & nature summary strip for PokemonEditor.
 */
export default function EditorStatsSummaryCard({
  config,
  pokemonId,
  detailLoading,
  isExpanded,
  isChampionsMode,
  activeNature,
  natureEffect,
  investedTotal,
  statTotal,
  finalStats,
  onToggle,
}) {
  return (
    <div
      className={`cfg-card cfg-card-stats${isExpanded ? " is-expanded" : ""}`}
      onClick={onToggle}
    >
      <div className="cfg-stats-head">
        <div className="cfg-stats-meta">
          <span className="cfg-section-label">能力值与性格</span>
          <span className={`cfg-mode-pill${isChampionsMode ? " is-champions" : ""}`}>
            {isChampionsMode ? "🏆 Champions SP" : "经典 EV"}
          </span>
          <span className="cfg-stat-chip">Lv.{config.level || 50}</span>
          <span className="cfg-stat-chip">
            {activeNature}
            {natureEffect?.up && natureEffect?.down && (
              <em className="cfg-nature-mod">
                {" "}+{STAT_LABELS[natureEffect.up] || natureEffect.up} -{STAT_LABELS[natureEffect.down] || natureEffect.down}
              </em>
            )}
          </span>
          <span className="cfg-stat-chip cfg-stat-chip-muted">
            {isChampionsMode ? `SP ${investedTotal}/66` : `EV ${investedTotal}/510`}
          </span>
          {statTotal != null && (
            <span className="cfg-stat-chip cfg-stat-chip-muted">实数和 {statTotal}</span>
          )}
        </div>
        <button
          type="button"
          className="cfg-stats-toggle-btn"
          onClick={(e) => {
            e.stopPropagation();
            onToggle();
          }}
        >
          {isExpanded ? "收起分配" : "调整努力值 / 性格"}
        </button>
      </div>

      {finalStats ? (
        <div className="cfg-stats-strip">
          {STAT_KEYS.map((key) => {
            const invested = isChampionsMode
              ? Number(config.sps?.[key] || 0)
              : Number(config.evs?.[key] || 0);
            const isUp = natureEffect?.up === key;
            const isDown = natureEffect?.down === key;
            return (
              <div key={key} className="cfg-stat-cell">
                <div className="cfg-stat-cell-top">
                  <span className={`cfg-stat-name${isUp ? " is-up" : isDown ? " is-down" : ""}`}>
                    {STAT_LABELS[key] || key}
                    {isUp ? "↑" : isDown ? "↓" : ""}
                  </span>
                  <span className="cfg-stat-val">{finalStats[key]}</span>
                </div>
                <div className="cfg-stat-bar">
                  <div className={`cfg-stat-fill cfg-stat-fill-${key}`} style={{ width: `${Math.min(100, (finalStats[key] || 0) / 2.55)}%` }} />
                </div>
                <span className={`cfg-stat-invested${invested > 0 ? " has-val" : ""}`}>
                  {invested > 0 ? `+${invested}` : "—"}
                </span>
              </div>
            );
          })}
        </div>
      ) : (
        <span className="muted" style={{ fontSize: 12 }}>
          {detailLoading ? "加载能力值中…" : pokemonId ? "暂无数据" : "—"}
        </span>
      )}
    </div>
  );
}
