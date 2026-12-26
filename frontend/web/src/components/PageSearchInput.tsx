import { useEffect, useRef, useState } from "react";

interface FilterButtonConfig {
  active?: boolean;
  hasActiveFilters?: boolean;
  onClick: () => void;
  title?: string;
}

interface PageSearchInputProps {
  /** 外部生效的查询值（清空时同步内部输入） */
  value: string;
  /** 防抖后的查询回调 */
  onChange: (value: string) => void;
  placeholder?: string;
  debounceMs?: number;
  className?: string;
  ariaLabel?: string;
  /** 可选：紧贴搜索框右侧的筛选按钮 */
  filterButton?: FilterButtonConfig;
}

/**
 * 资料库通用页内搜索框（含防抖、清空按钮及可选筛选触发按钮）
 */
export default function PageSearchInput({
  value,
  onChange,
  placeholder = "搜索…",
  debounceMs = 250,
  className = "",
  ariaLabel,
  filterButton,
}: PageSearchInputProps) {
  const [draft, setDraft] = useState(value);
  const timerRef = useRef<number | null>(null);
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  // Sync external resets (e.g., clear all or route-driven reset) into the input box.
  useEffect(() => {
    setDraft(value);
  }, [value]);

  useEffect(() => () => {
    if (timerRef.current !== null) window.clearTimeout(timerRef.current);
  }, []);

  const handleInputChange = (next: string) => {
    setDraft(next);
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    if (debounceMs <= 0) {
      onChangeRef.current(next.trim());
      return;
    }
    timerRef.current = window.setTimeout(() => {
      timerRef.current = null;
      onChangeRef.current(next.trim());
    }, debounceMs);
  };

  const handleClear = () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    setDraft("");
    onChangeRef.current("");
  };

  return (
    <div className={`shared-page-search-group ${className}`.trim()}>
      <div className="shared-page-search-box">
        <svg
          className="shared-page-search-icon"
          viewBox="0 0 20 20"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <circle cx="8.5" cy="8.5" r="5.5" />
          <path d="M13 13l4 4" />
        </svg>
        <input
          type="text"
          className="shared-page-search-input"
          value={draft}
          onChange={(e) => handleInputChange(e.target.value)}
          placeholder={placeholder}
          aria-label={ariaLabel || placeholder}
        />
        {draft && (
          <button
            type="button"
            className="shared-page-search-clear"
            onClick={handleClear}
            aria-label="清空搜索"
            title="清空搜索"
          >
            <svg width="9" height="9" viewBox="0 0 10 10" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
              <path d="M2 2l6 6M8 2L2 8" />
            </svg>
          </button>
        )}
      </div>

      {filterButton && (
        <button
          type="button"
          className={`shared-page-filter-btn${filterButton.active ? " is-open" : ""}${filterButton.hasActiveFilters ? " has-active" : ""}`}
          onClick={filterButton.onClick}
          title={filterButton.title || "筛选条件"}
          aria-label={filterButton.title || "筛选条件"}
          aria-expanded={Boolean(filterButton.active)}
        >
          <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            <path d="M1.5 2h13l-5 6.5V13l-3 1.5V8.5L1.5 2z" />
          </svg>
          <span className="shared-page-filter-label">筛选</span>
          {filterButton.hasActiveFilters && <span className="shared-page-filter-dot" />}
        </button>
      )}
    </div>
  );
}
