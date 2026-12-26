import { useRef } from "react";
import { proxyImageUrl } from "../../utils/imageProxy.js";

/**
 * Bottom item selection panel for PokemonEditor with infinite scroll.
 */
export default function EditorItemPicker({
  selectedItemId,
  isItemLocked,
  items,
  loading,
  closeIcon,
  onScroll,
  onSelect,
  onClear,
  onClose,
}) {
  const itemListRef = useRef(null);

  return (
    <>
      <div className="cfg-panel-header">
        <span className="cfg-panel-title">选择携带道具</span>
        {selectedItemId && !isItemLocked && (
          <button
            type="button"
            className="cfg-panel-clear-action"
            onClick={() => {
              onClear();
              onClose();
            }}
          >
            卸下当前道具
          </button>
        )}
        <button type="button" className="cfg-panel-close" onClick={onClose} aria-label="关闭面板">
          {closeIcon}
        </button>
      </div>
      <div className="cfg-item-panel-list" ref={itemListRef} onScroll={onScroll}>
        {items.map((opt) => (
          <div
            key={opt.value}
            className={`cfg-item-panel-row${String(selectedItemId || "") === String(opt.value) ? " cfg-item-panel-row-active" : ""}`}
            onClick={() => onSelect(opt)}
          >
            <div className="cfg-item-panel-img">
              {opt.imageUrl && <img src={proxyImageUrl(opt.imageUrl)} alt="" loading="lazy" />}
            </div>
            <div className="cfg-item-panel-info">
              <span className="cfg-item-panel-name">{opt.label}</span>
              {opt.sublabel && <span className="cfg-item-panel-desc">{opt.sublabel}</span>}
            </div>
          </div>
        ))}
        {loading && <div className="cfg-panel-empty">加载中…</div>}
        {!loading && items.length === 0 && <div className="cfg-panel-empty">无匹配结果</div>}
      </div>
    </>
  );
}
