import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { TYPE_OPTIONS, TYPE_CHART_BY_ID } from "@pokemon-localdex/store-types/constants";

const EFFECTIVENESS_LABELS: Record<number, string> = {
  0: "无效",
  0.5: "½",
  1: "",
  2: "2×",
};

interface TypeChartDropdownProps {
  open: boolean;
  pinned: boolean;
  isNarrow: boolean;
  topOffset: number;
  onMouseEnter?: () => void;
  onMouseLeave?: () => void;
  onTogglePin: () => void;
  onClose: () => void;
}

/**
 * 顶栏属性克制表悬浮下拉抽屉：
 * - 桌面端支持鼠标悬停预览，点击顶栏「克制表」可固定常驻
 * - 窄屏端作为带遮罩的快捷抽屉展示，支持横向滑动查阅完整 18×18 矩阵
 */
export default function TypeChartDropdown({
  open,
  pinned,
  isNarrow,
  topOffset,
  onMouseEnter,
  onMouseLeave,
  onTogglePin,
  onClose,
}: TypeChartDropdownProps) {
  const [highlightAtk, setHighlightAtk] = useState<number | null>(null);
  const [highlightDef, setHighlightDef] = useState<number | null>(null);

  useEffect(() => {
    if (!open) {
      setHighlightAtk(null);
      setHighlightDef(null);
      return;
    }
    const handleKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", handleKey);
    return () => document.removeEventListener("keydown", handleKey);
  }, [open, onClose]);

  const chartData = useMemo(() => (
    TYPE_OPTIONS.map((type) => ({
      type,
      row: TYPE_CHART_BY_ID[type.id],
    }))
  ), []);

  if (!open) return null;

  const hasHover = highlightAtk !== null || highlightDef !== null;

  const getCellClass = (value: number) => {
    if (value === 0) return "tc-cell tc-immune";
    if (value === 0.5) return "tc-cell tc-resist";
    if (value === 2) return "tc-cell tc-super";
    return "tc-cell tc-neutral";
  };

  return createPortal(
    <>
      {isNarrow && (
        <div
          className="tc-drawer-backdrop"
          onClick={onClose}
          aria-hidden="true"
        />
      )}
      <div
        className={`tc-drawer-panel${pinned ? " is-pinned" : ""}${isNarrow ? " is-narrow" : ""}`}
        style={{ top: `${topOffset}px` }}
        role="dialog"
        aria-label="属性克制表"
        onMouseEnter={onMouseEnter}
        onMouseLeave={onMouseLeave}
      >
        <div className="tc-drawer-header">
          <div className="tc-drawer-title-group">
            <strong className="tc-drawer-title">属性克制表</strong>
            {pinned ? (
              <span className="tc-drawer-pin-badge">已固定</span>
            ) : (
              <span className="tc-drawer-hint">行 = 攻击方 · 列 = 防守方 · 点击「克制表」可固定</span>
            )}
          </div>

          <div className="tc-drawer-actions">
            {!isNarrow && (
              <button
                type="button"
                className={`tc-drawer-action-btn${pinned ? " is-active" : ""}`}
                onClick={onTogglePin}
                title={pinned ? "取消固定" : "固定在屏幕上"}
                aria-pressed={pinned}
              >
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="M12 17v5" />
                  <path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z" />
                </svg>
                <span>{pinned ? "取消固定" : "固定"}</span>
              </button>
            )}
            <button
              type="button"
              className="tc-drawer-close-btn"
              onClick={onClose}
              title="关闭克制表"
              aria-label="关闭克制表"
            >
              <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                <path d="M2.5 2.5l7 7M9.5 2.5l-7 7" />
              </svg>
            </button>
          </div>
        </div>

        <div className="tc-drawer-body">
          <div className="tc-table-scroll">
            <table
              className={`tc-table${hasHover ? " tc-has-hover" : ""}`}
              onMouseLeave={() => { setHighlightAtk(null); setHighlightDef(null); }}
            >
              <thead>
                <tr>
                  <th className={`tc-corner${hasHover ? " tc-header-highlight" : ""}`}>
                    <span className="tc-corner-atk">攻↓</span>
                    <span className="tc-corner-def">防→</span>
                  </th>
                  {TYPE_OPTIONS.map((defType) => (
                    <th
                      key={defType.id}
                      className={`tc-header-col${highlightDef === defType.id ? " tc-header-highlight" : ""}`}
                    >
                      <span className={`tc-type-label type-bg-solid-${defType.nameZh}`}>
                        <img className="tc-type-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${defType.nameZh}@sm.png`} alt="" />
                        <span className="tc-type-text">{defType.nameZh}</span>
                      </span>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {chartData.map(({ type: atkType, row }) => (
                  <tr
                    key={atkType.id}
                    onMouseEnter={() => setHighlightAtk(atkType.id)}
                  >
                    <th className={`tc-header-row${highlightAtk === atkType.id ? " tc-header-highlight" : ""}`}>
                      <span className={`tc-type-label type-bg-solid-${atkType.nameZh}`}>
                        <img className="tc-type-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${atkType.nameZh}@sm.png`} alt="" />
                        <span className="tc-type-text">{atkType.nameZh}</span>
                      </span>
                    </th>
                    {row.map((value, i) => {
                      const defType = TYPE_OPTIONS[i];
                      const isHighlighted = highlightAtk === atkType.id || highlightDef === defType.id;
                      return (
                        <td
                          key={defType.id}
                          className={`${getCellClass(value)}${isHighlighted ? " tc-cell-highlight" : ""}`}
                          title={`${atkType.nameZh} → ${defType.nameZh}: ${value === 0 ? "无效" : value === 0.5 ? "效果不好" : value === 2 ? "效果拔群" : "普通"}`}
                          onMouseEnter={() => setHighlightDef(defType.id)}
                        >
                          {EFFECTIVENESS_LABELS[value]}
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <div className="tc-legend">
            <span className="tc-legend-item"><span className="tc-legend-dot tc-super" />2× 效果拔群</span>
            <span className="tc-legend-item"><span className="tc-legend-dot tc-neutral" />1× 普通</span>
            <span className="tc-legend-item"><span className="tc-legend-dot tc-resist" />½ 效果不好</span>
            <span className="tc-legend-item"><span className="tc-legend-dot tc-immune" />0 无效</span>
          </div>
        </div>
      </div>
    </>,
    document.body,
  );
}
