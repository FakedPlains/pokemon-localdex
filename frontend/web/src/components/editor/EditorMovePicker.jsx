import { useRef } from "react";

/**
 * Bottom move selection table panel for PokemonEditor.
 */
export default function EditorMovePicker({
  moveIndex,
  currentMove,
  isSearching,
  moves,
  movesLoading,
  detailLoading,
  closeIcon,
  onSelect,
  onClear,
  onClose,
}) {
  const moveListRef = useRef(null);

  return (
    <>
      <div className="cfg-panel-header">
        <span className="cfg-panel-title">
          选择招式 {moveIndex + 1}
          <span className="cfg-panel-sub">{isSearching ? "全招式搜索结果" : "当前形态可学招式"}</span>
        </span>
        {currentMove && (
          <button
            type="button"
            className="cfg-panel-clear-action"
            onClick={() => {
              onClear();
              onClose();
            }}
          >
            清空该招式
          </button>
        )}
        <button type="button" className="cfg-panel-close" onClick={onClose} aria-label="关闭面板">
          {closeIcon}
        </button>
      </div>
      <div className="cfg-move-panel-wrap" ref={moveListRef}>
        <table className="cfg-move-panel-table">
          <thead>
            <tr>
              <th className="cfg-mth-name">招式</th>
              <th className="cfg-mth-type">属性</th>
              <th className="cfg-mth-cat">类型</th>
              <th className="cfg-mth-num">威力</th>
              <th className="cfg-mth-num">命中</th>
              <th className="cfg-mth-num">PP</th>
              <th className="cfg-mth-desc">描述</th>
            </tr>
          </thead>
          <tbody>
            {moves.map((opt) => (
              <tr
                key={opt.value}
                className={`cfg-move-panel-row${currentMove === opt.value ? " cfg-move-panel-row-active" : ""}`}
                onClick={() => onSelect(opt)}
              >
                <td className="cfg-mtd-name">{opt.label}</td>
                <td className="cfg-mtd-type">
                  {opt.moveType && (
                    <span className={`type-chip type-${opt.moveType}`}>
                      <img className="type-chip-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${opt.moveType}@sm.png`} alt="" />
                      {opt.moveType}
                    </span>
                  )}
                </td>
                <td className="cfg-mtd-cat">
                  {opt.moveCategory && (
                    <span className={`cfg-move-cat-chip cfg-move-cat-${opt.moveCategory}`} title={opt.moveCategory}>
                      <img src={`${import.meta.env.BASE_URL}assets/type-icons/category-${opt.moveCategory}@sm.png`} alt="" />
                    </span>
                  )}
                </td>
                <td className="cfg-mtd-num">{opt.movePower ?? "—"}</td>
                <td className="cfg-mtd-num">{opt.moveAccuracy != null ? `${opt.moveAccuracy}%` : "—"}</td>
                <td className="cfg-mtd-num">{opt.movePP ?? "—"}</td>
                <td className="cfg-mtd-desc" title={opt.moveDescription || ""}>{opt.moveDescription || ""}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {movesLoading && <div className="cfg-panel-empty">加载中…</div>}
        {!movesLoading && moves.length === 0 && (
          <div className="cfg-panel-empty">{detailLoading ? "加载中…" : "无匹配结果"}</div>
        )}
      </div>
    </>
  );
}
