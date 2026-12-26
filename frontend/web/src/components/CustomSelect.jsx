import { useState, useEffect, useRef, useCallback } from "react";
import { createPortal } from "react-dom";

/**
 * 自定义下拉选择器（替代原生 select）
 * 胶囊形触发按钮 + Portal 固定定位浮层，避免被 overflow 容器裁切
 */
export default function CustomSelect({
  id,
  value,
  options,
  placeholder,
  onChange,
  className,
  disabled = false,
  align = "left",
}) {
  const [open, setOpen] = useState(false);
  const [menuPos, setMenuPos] = useState(null);
  const wrapRef = useRef(null);
  const triggerRef = useRef(null);
  const dropdownRef = useRef(null);

  const computePos = useCallback(() => {
    const el = triggerRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const estHeight = Math.min(240, Math.max(44, (options?.length || 1) * 34 + 10));
    const spaceBelow = window.innerHeight - rect.bottom;
    const flipUp = spaceBelow < estHeight + 12 && rect.top > estHeight + 12;
    const minWidth = Math.max(rect.width, 120);
    const maxLeft = Math.max(8, window.innerWidth - minWidth - 8);

    if (align === "right") {
      setMenuPos({
        top: flipUp ? rect.top - 4 : rect.bottom + 4,
        right: Math.max(8, window.innerWidth - rect.right),
        left: undefined,
        minWidth,
        flipUp,
      });
    } else {
      setMenuPos({
        top: flipUp ? rect.top - 4 : rect.bottom + 4,
        left: Math.min(Math.max(8, rect.left), maxLeft),
        right: undefined,
        minWidth,
        flipUp,
      });
    }
  }, [align, options?.length]);

  useEffect(() => {
    if (disabled) setOpen(false);
  }, [disabled]);

  useEffect(() => {
    if (!open) return;
    computePos();
    const handleClick = (e) => {
      const target = e.target;
      if (wrapRef.current?.contains(target)) return;
      if (dropdownRef.current?.contains(target)) return;
      setOpen(false);
    };
    const handleKey = (e) => {
      if (e.key === "Escape") setOpen(false);
    };
    const handleScroll = (e) => {
      // 允许在下拉菜单自身内部滚动，仅外部容器滚动时关闭
      if (dropdownRef.current && dropdownRef.current.contains(e.target)) return;
      setOpen(false);
    };
    const handleResize = () => setOpen(false);

    document.addEventListener("mousedown", handleClick);
    document.addEventListener("keydown", handleKey);
    window.addEventListener("scroll", handleScroll, true);
    window.addEventListener("resize", handleResize);
    return () => {
      document.removeEventListener("mousedown", handleClick);
      document.removeEventListener("keydown", handleKey);
      window.removeEventListener("scroll", handleScroll, true);
      window.removeEventListener("resize", handleResize);
    };
  }, [open, computePos]);

  const selected = options.find((o) => o.value === value);
  const displayLabel = selected ? selected.label : (placeholder || "请选择…");

  return (
    <div className={`cs-wrap ${className || ""}`} ref={wrapRef}>
      <button
        id={id}
        ref={triggerRef}
        type="button"
        className={`cs-trigger${!selected ? " cs-placeholder" : ""}${open ? " cs-trigger-open" : ""}`}
        disabled={disabled}
        aria-expanded={open}
        aria-haspopup="listbox"
        onClick={(e) => {
          e.stopPropagation();
          if (!disabled) setOpen((v) => !v);
        }}
      >
        <span className="cs-label">{displayLabel}</span>
        <svg className="cs-arrow" width="10" height="6" viewBox="0 0 10 6" fill="none">
          <path d="M1 1l4 4 4-4" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </button>
      {open && !disabled && menuPos && createPortal(
        <div
          ref={dropdownRef}
          className={`cs-dropdown cs-dropdown-fixed${menuPos.flipUp ? " cs-dropdown-flip" : ""}`}
          role="listbox"
          style={{
            top: `${menuPos.top}px`,
            left: menuPos.left !== undefined ? `${menuPos.left}px` : undefined,
            right: menuPos.right !== undefined ? `${menuPos.right}px` : undefined,
            minWidth: `${menuPos.minWidth}px`,
          }}
        >
          {options.map((opt) => (
            <button
              key={opt.value}
              type="button"
              role="option"
              aria-selected={opt.value === value}
              className={`cs-option${opt.value === value ? " cs-option-active" : ""}`}
              onClick={(e) => {
                e.stopPropagation();
                onChange(opt.value);
                setOpen(false);
              }}
            >
              {opt.label}
            </button>
          ))}
        </div>,
        document.body,
      )}
    </div>
  );
}
