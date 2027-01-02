import { useMemo, useState } from "react";
import type { ChampionsSeasonSummary } from "@pokemon-localdex/store-types";
import { GENERATION_OPTIONS, TYPE_OPTIONS } from "@pokemon-localdex/store-types/constants";
import CustomSelect from "../CustomSelect.jsx";
import PageSearchInput from "../PageSearchInput.tsx";
import ViewToggle from "../ViewToggle.jsx";
import { formatGenerationLabel } from "../../utils/helpers.ts";

interface SeasonOption {
  value: string;
  label: string;
}

export type PokedexSortBy = "dex" | "usage" | "speed";
export type PokedexSortOrder = "asc" | "desc";

interface PokedexToolbarProps {
  searchQuery: string;
  onSearchChange: (value: string) => void;
  generation: string;
  onGenerationChange: (value: string) => void;
  selectedTypes: string[];
  onToggleType: (typeName: string) => void;
  onClearTypes: () => void;
  onResetAllFilters: () => void;
  championsSeasonId: string;
  onChampionsSeasonChange: (value: string) => void;
  championsSeasonOptions: SeasonOption[];
  seasonsLoading: boolean;
  championsSeasons: ChampionsSeasonSummary[];
  selectedSeason: ChampionsSeasonSummary | undefined;
  battleFormat: "double" | "single";
  onBattleFormatChange: (format: "double" | "single") => void;
  sortBy: PokedexSortBy;
  sortOrder: PokedexSortOrder;
  onSortByChange: (sortBy: PokedexSortBy) => void;
  onToggleSortOrder: () => void;
  isUsageRanking: boolean;
  isRefreshingList: boolean;
  hasSelection: boolean;
  displayListLength: number;
  effectiveViewMode: "card" | "list";
  onViewModeChange: (mode: "card" | "list") => void;
}

export default function PokedexToolbar({
  searchQuery,
  onSearchChange,
  generation,
  onGenerationChange,
  selectedTypes,
  onToggleType,
  onClearTypes,
  onResetAllFilters,
  championsSeasonId,
  onChampionsSeasonChange,
  championsSeasonOptions,
  seasonsLoading,
  championsSeasons,
  selectedSeason,
  battleFormat,
  onBattleFormatChange,
  sortBy,
  sortOrder,
  onSortByChange,
  onToggleSortOrder,
  isUsageRanking,
  isRefreshingList,
  hasSelection,
  displayListLength,
  effectiveViewMode,
  onViewModeChange,
}: PokedexToolbarProps) {
  const [typeTrayOpen, setTypeTrayOpen] = useState(false);
  const hasSeason = Boolean(championsSeasonId);
  const hasActiveFilters = Boolean(searchQuery || generation || selectedTypes.length > 0);

  const generationOptions = useMemo(() => ([
    { value: "", label: "全部世代" },
    ...GENERATION_OPTIONS.map((g) => ({ value: String(g), label: formatGenerationLabel(g) })),
  ]), []);

  const sortOptions = useMemo(() => {
    const opts = [{ value: "dex", label: "按图鉴编号" }];
    if (hasSeason || isUsageRanking) {
      opts.push({ value: "usage", label: "按使用率" });
    }
    opts.push({ value: "speed", label: "按速度" });
    return opts;
  }, [hasSeason, isUsageRanking]);

  const sortOrderLabel = sortOrder === "asc" ? "正序" : "倒序";

  return (
    <div className="dex-control-panel">
      <div className="dex-list-toolbar">
        {/* 左侧：页内搜索 + 内联筛选（世代 / 赛季 / 属性） */}
        <div className="dex-filter-cluster">
          <PageSearchInput
            className="dex-toolbar-search"
            value={searchQuery}
            onChange={onSearchChange}
            placeholder="搜索宝可梦名称 / 编号…"
          />

          <CustomSelect
            className="dex-filter-select"
            value={generation}
            options={generationOptions}
            onChange={onGenerationChange}
          />

          <CustomSelect
            id="dex-season-select"
            className={`dex-filter-select dex-season-select${hasSeason ? " is-active" : ""}`}
            value={championsSeasonId}
            options={championsSeasonOptions}
            onChange={onChampionsSeasonChange}
            disabled={seasonsLoading || championsSeasons.length === 0}
          />

          <button
            type="button"
            className={`dex-type-toggle-btn${typeTrayOpen ? " is-open" : ""}${selectedTypes.length > 0 ? " has-types" : ""}`}
            aria-expanded={typeTrayOpen}
            onClick={() => setTypeTrayOpen((v) => !v)}
          >
            <span>属性</span>
            {selectedTypes.length > 0 && (
              <span className="dex-type-count-pill">{selectedTypes.length}</span>
            )}
            <svg className="dex-type-chevron" width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M3 4.5L6 7.5L9 4.5" />
            </svg>
          </button>

          {!typeTrayOpen && selectedTypes.length > 0 && (
            <div className="dex-selected-type-tags">
              {selectedTypes.map((t) => (
                <button
                  key={t}
                  type="button"
                  className="dex-selected-type-tag"
                  onClick={() => onToggleType(t)}
                  title={`移除「${t}」属性筛选`}
                >
                  <span>{t}</span>
                  <svg width="8" height="8" viewBox="0 0 10 10" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                    <path d="M2 2l6 6M8 2L2 8" />
                  </svg>
                </button>
              ))}
            </div>
          )}

          {hasActiveFilters && (
            <button
              type="button"
              className="dex-reset-filter-btn"
              onClick={onResetAllFilters}
            >
              清空
            </button>
          )}
        </div>

        {/* 右侧：排序（图鉴编号 / 使用率 + 双单打 / 速度 + 正倒序）与视图切换 */}
        <div className="dex-sort-cluster">
          <div className="dex-sort-group">
            <CustomSelect
              className="dex-sort-select"
              value={sortBy}
              options={sortOptions}
              align="right"
              onChange={(val) => onSortByChange(val as PokedexSortBy)}
            />
            {isUsageRanking && (
              <div className="dex-format-seg" role="group" aria-label="对战赛制">
                <button
                  type="button"
                  className={`dex-format-seg-btn${battleFormat === "double" ? " is-active" : ""}`}
                  aria-pressed={battleFormat === "double"}
                  onClick={() => onBattleFormatChange("double")}
                >
                  双打
                </button>
                <button
                  type="button"
                  className={`dex-format-seg-btn${battleFormat === "single" ? " is-active" : ""}`}
                  aria-pressed={battleFormat === "single"}
                  onClick={() => onBattleFormatChange("single")}
                >
                  单打
                </button>
              </div>
            )}
            <button
              type="button"
              className="dex-order-btn"
              onClick={onToggleSortOrder}
              title={`当前${sortOrderLabel}，点击切换为${sortOrder === "asc" ? "倒序" : "正序"}`}
              aria-label={`切换排序方向（当前${sortOrderLabel}）`}
            >
              <svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                {sortOrder === "asc" ? (
                  <path d="M8 13V3M4.5 6.5L8 3l3.5 3.5" />
                ) : (
                  <path d="M8 3v10M4.5 9.5L8 13l3.5-3.5" />
                )}
              </svg>
              <span>{sortOrderLabel}</span>
            </button>
          </div>

          {!hasSelection && displayListLength > 0 && (
            <div className="dex-view-toggle">
              <ViewToggle mode={effectiveViewMode} onChange={onViewModeChange} />
            </div>
          )}
        </div>
      </div>

      {/* 内联展开的 18 属性筛选条（融合在页面内，非弹出遮罩框） */}
      {typeTrayOpen && (
        <div className="dex-type-tray" role="group" aria-label="属性多选筛选">
          <div className="dex-type-tray-chips">
            {TYPE_OPTIONS.map((type) => {
              const isActive = selectedTypes.includes(type.nameZh);
              return (
                <button
                  key={type.id}
                  type="button"
                  data-type={type.nameZh}
                  aria-pressed={isActive}
                  className={`dex-filter-chip dex-filter-chip-type${isActive ? " dex-filter-chip-type-active" : ""}`}
                  onClick={() => onToggleType(type.nameZh)}
                >
                  <img
                    className="dex-filter-type-icon"
                    src={`${import.meta.env.BASE_URL}assets/type-icons/type-${type.nameZh}@sm.png`}
                    alt=""
                  />
                  <span>{type.nameZh}</span>
                </button>
              );
            })}
          </div>
          {selectedTypes.length > 0 && (
            <button type="button" className="dex-type-tray-clear" onClick={onClearTypes}>
              清空属性
            </button>
          )}
        </div>
      )}

      {selectedSeason && (
        <div className="dex-season-note">
          <strong>{selectedSeason.regulationName || selectedSeason.regulationCode}</strong>
          {selectedSeason.periodText && <span>{selectedSeason.periodText}</span>}
          <span>
            {isRefreshingList
              ? "正在更新排行…"
              : isUsageRanking
                ? `使用率排行（${battleFormat === "double" ? "双打" : "单打"}）· 已加载 ${displayListLength} 项`
                : `赛季可用池 · 已加载 ${displayListLength} 只`}
          </span>
        </div>
      )}
    </div>
  );
}
