import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import { unifiedApi } from "../utils/api.js";
import { createLatestRequestGuard, isAbortError } from "../utils/latestRequest.ts";
import { STAT_KEYS, TYPE_OPTIONS, GENERATION_OPTIONS } from "@pokemon-localdex/store-types/constants";
import { getPokemonPreviewImage, formatGenerationLabel } from "../utils/helpers.js";
import ExternalImage from "./ExternalImage.tsx";
import CustomSelect from "./CustomSelect.jsx";
import Loading from "./Loading.tsx";
import { CompactListSkeleton } from "./Skeleton.tsx";

/**
 * 宝可梦选择列表（横向数值表，按需分页加载）
 *
 * 支持：
 * - 默认按当前赛季 Champions 使用率排行展示（无赛季数据时自动降级为全部图鉴）
 * - 单双打赛制 / 赛季 / 全部图鉴切换 + 属性 / 世代筛选 + 关键词搜索
 * - 行尾「+ 主流」一步添加主流配置，点击行则进入步骤 2 自定义编辑
 */

const PAGE_SIZE = 50;

function formatSeasonShort(s) {
  if (!s) return "";
  const reg = s.regulationCode ? `Reg ${s.regulationCode}` : "";
  return reg ? `S${s.seasonCode} · ${reg}` : `S${s.seasonCode}`;
}

export default function PokemonPickerList({
  search = "",
  onSearchChange,
  onSelect,
  onQuickAddUsage,
  quickAddingKey = null,
  seasons = [],
  seasonsLoading = false,
  defaultSeasonId = "",
  defaultFormat = "double",
  layout = "inline",
}) {
  const [sortKey, setSortKey] = useState(null);
  const [sortDir, setSortDir] = useState("desc");
  const [selectedType, setSelectedType] = useState("");
  const [selectedGen, setSelectedGen] = useState("");
  const [manualMode, setManualMode] = useState(null); // null = follow default ("usage" if season exists)
  const [selectedSeasonId, setSelectedSeasonId] = useState(defaultSeasonId || "");
  const [battleFormat, setBattleFormat] = useState(defaultFormat === "single" ? "single" : "double");

  const [allData, setAllData] = useState([]);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [initialLoading, setInitialLoading] = useState(true);
  const tableWrapRef = useRef(null);
  const requestGuardRef = useRef(null);
  if (!requestGuardRef.current) requestGuardRef.current = createLatestRequestGuard();

  // Sync selectedSeasonId only when parent defaultSeasonId changes or initial seasons arrive,
  // never overwriting a manual season choice by the user.
  useEffect(() => {
    if (defaultSeasonId) {
      setSelectedSeasonId(String(defaultSeasonId));
    }
  }, [defaultSeasonId]);

  useEffect(() => {
    if (seasons.length > 0) {
      setSelectedSeasonId((prev) => prev || String(seasons[0].id));
    }
  }, [seasons]);

  useEffect(() => {
    setBattleFormat(defaultFormat === "single" ? "single" : "double");
  }, [defaultFormat]);

  const effectiveSeasonId = selectedSeasonId || (seasons[0] ? String(seasons[0].id) : "");
  const effectiveMode = manualMode ?? (effectiveSeasonId ? "usage" : "all");
  const isUsageMode = effectiveMode === "usage" && Boolean(effectiveSeasonId);

  const filterStateRef = useRef({
    search,
    selectedType,
    selectedGen,
    isUsageMode,
    effectiveSeasonId,
    battleFormat,
  });
  filterStateRef.current = {
    search,
    selectedType,
    selectedGen,
    isUsageMode,
    effectiveSeasonId,
    battleFormat,
  };

  const loadPage = useCallback(async (currentOffset, filters, reset = false) => {
    const token = requestGuardRef.current.next();
    setLoadingMore(true);
    try {
      const params = new URLSearchParams({
        view: "table",
        limit: String(PAGE_SIZE),
        offset: String(currentOffset),
      });
      if (filters.search.trim()) params.set("q", filters.search.trim());
      if (filters.selectedType) params.set("type", filters.selectedType);
      if (filters.selectedGen) params.set("generation", filters.selectedGen);
      if (filters.isUsageMode && filters.effectiveSeasonId) {
        params.set("seasonId", filters.effectiveSeasonId);
        params.set("format", filters.battleFormat);
        params.set("sort", "usage");
      }
      const r = await unifiedApi(`/pokemon?${params.toString()}`, { signal: token.signal });
      if (!token.isCurrent()) return;
      const list = r.data?.list || [];
      if (reset) {
        setAllData(list);
      } else {
        setAllData((prev) => [...prev, ...list]);
      }
      setHasMore(r.data?.hasMore ?? list.length >= PAGE_SIZE);
      setOffset(currentOffset + list.length);
    } catch (err) {
      if (!token.isCurrent() || isAbortError(err)) return;
      setHasMore(false);
    } finally {
      if (token.isCurrent()) {
        setLoadingMore(false);
        setInitialLoading(false);
      }
    }
  }, []);

  // Wait until seasons bootstrap settles before firing the first query to avoid a double fetch.
  useEffect(() => {
    if (seasonsLoading && !effectiveSeasonId && manualMode === null) {
      setInitialLoading(true);
      return;
    }
    const timer = window.setTimeout(() => {
      setAllData([]);
      setOffset(0);
      setHasMore(true);
      setInitialLoading(true);
      setSortKey(null);
      if (tableWrapRef.current) tableWrapRef.current.scrollTop = 0;
      loadPage(0, {
        search,
        selectedType,
        selectedGen,
        isUsageMode,
        effectiveSeasonId,
        battleFormat,
      }, true);
    }, search.trim() ? 160 : 0);

    return () => {
      window.clearTimeout(timer);
      requestGuardRef.current.invalidate();
    };
  }, [
    search,
    selectedType,
    selectedGen,
    isUsageMode,
    effectiveSeasonId,
    battleFormat,
    seasonsLoading,
    manualMode,
    loadPage,
  ]);

  useEffect(() => {
    const wrap = tableWrapRef.current;
    if (!wrap) return;
    const handleScroll = () => {
      if (loadingMore || !hasMore) return;
      if (wrap.scrollTop + wrap.clientHeight >= wrap.scrollHeight - 80) {
        loadPage(offset, filterStateRef.current, false);
      }
    };
    wrap.addEventListener("scroll", handleScroll, { passive: true });
    return () => wrap.removeEventListener("scroll", handleScroll);
  }, [offset, hasMore, loadingMore, loadPage]);

  const visible = useMemo(() => {
    if (!sortKey) return allData;
    return [...allData].sort((a, b) => {
      const va = sortKey === "bst"
        ? STAT_KEYS.reduce((s, k) => s + (a.baseStats?.[k] || 0), 0)
        : (a.baseStats?.[sortKey] || 0);
      const vb = sortKey === "bst"
        ? STAT_KEYS.reduce((s, k) => s + (b.baseStats?.[k] || 0), 0)
        : (b.baseStats?.[sortKey] || 0);
      return sortDir === "desc" ? vb - va : va - vb;
    });
  }, [allData, sortKey, sortDir]);

  const handleSort = (key) => {
    if (sortKey === key) {
      if (sortDir === "desc") {
        setSortDir("asc");
      } else {
        setSortKey(null);
        setSortDir("desc");
      }
    } else {
      setSortKey(key);
      setSortDir("desc");
    }
  };

  const statCols = [
    { key: "hp", label: "HP" },
    { key: "atk", label: "Atk" },
    { key: "def", label: "Def" },
    { key: "spa", label: "SpA" },
    { key: "spd", label: "SpD" },
    { key: "spe", label: "Spe" },
    { key: "bst", label: "BST" },
  ];

  const sourceOptions = useMemo(() => {
    const opts = [];
    if (seasons.length > 0) {
      for (const s of seasons) {
        opts.push({ value: `season:${s.id}`, label: `使用率 · ${formatSeasonShort(s)}` });
      }
    }
    opts.push({ value: "all", label: "全部图鉴" });
    return opts;
  }, [seasons]);

  const currentSourceValue = isUsageMode ? `season:${effectiveSeasonId}` : "all";

  const typeOptions = useMemo(() => ([
    { value: "", label: "全部属性" },
    ...TYPE_OPTIONS.map((t) => ({ value: t.nameZh, label: t.nameZh })),
  ]), []);

  const genOptions = useMemo(() => ([
    { value: "", label: "全部世代" },
    ...GENERATION_OPTIONS.map((g) => ({ value: String(g), label: formatGenerationLabel(g) })),
  ]), []);

  const showQuickAdd = Boolean(onQuickAddUsage && isUsageMode);

  return (
    <div className={`cfg-picker${layout === "drawer" ? " cfg-picker-drawer" : ""}`}>
      {/* 统一筛选与搜索工具条 */}
      <div className="cfg-picker-bar">
        {onSearchChange && (
          <div className="cfg-picker-search-box">
            <svg className="cfg-picker-search-svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <circle cx="8.5" cy="8.5" r="5.5" /><path d="M13 13l4 4" />
            </svg>
            <input
              className="cfg-picker-search-field"
              placeholder="搜索宝可梦名称 / 编号…"
              value={search}
              onChange={(e) => onSearchChange(e.target.value)}
              autoFocus
            />
            {search && (
              <button
                type="button"
                className="cfg-picker-search-clear"
                onClick={() => onSearchChange("")}
                aria-label="清空搜索"
              >
                <svg width="10" height="10" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                  <path d="M4 4l8 8M12 4l-8 8" />
                </svg>
              </button>
            )}
          </div>
        )}

        <div className="cfg-picker-filters">
          <CustomSelect
            className="cfg-picker-select cfg-picker-select-source"
            value={currentSourceValue}
            options={sourceOptions}
            onChange={(val) => {
              if (val === "all") {
                setManualMode("all");
              } else if (val.startsWith("season:")) {
                setSelectedSeasonId(val.slice("season:".length));
                setManualMode("usage");
              }
            }}
          />

          {isUsageMode && (
            <div className="cfg-picker-format-seg" role="group" aria-label="对战赛制">
              <button
                type="button"
                className={`cfg-picker-seg-btn${battleFormat === "double" ? " is-active" : ""}`}
                onClick={() => setBattleFormat("double")}
              >
                双打
              </button>
              <button
                type="button"
                className={`cfg-picker-seg-btn${battleFormat === "single" ? " is-active" : ""}`}
                onClick={() => setBattleFormat("single")}
              >
                单打
              </button>
            </div>
          )}

          <CustomSelect
            className="cfg-picker-select"
            value={selectedType}
            options={typeOptions}
            onChange={setSelectedType}
          />

          <CustomSelect
            className="cfg-picker-select"
            value={selectedGen}
            options={genOptions}
            onChange={setSelectedGen}
          />
        </div>
      </div>

      {/* 横向数值表格 */}
      <div className="cfg-picker-table-wrap" ref={tableWrapRef}>
        <table className={`cfg-picker-table${isUsageMode ? " is-usage-mode" : ""}`}>
          <thead>
            <tr>
              {isUsageMode && (
                <th
                  className={`cfg-th-rank${!sortKey ? " cfg-th-stat-active" : ""}`}
                  onClick={() => setSortKey(null)}
                  title="点击恢复按使用率排名排序"
                >
                  排名
                </th>
              )}
              <th className="cfg-th-img"></th>
              <th className="cfg-th-name">名称</th>
              <th className="cfg-th-types">属性</th>
              <th className="cfg-th-abilities">特性</th>
              {statCols.map((col) => (
                <th
                  key={col.key}
                  className={`cfg-th-stat${sortKey === col.key ? " cfg-th-stat-active" : ""}`}
                  onClick={() => handleSort(col.key)}
                >
                  {col.label}
                  {sortKey === col.key && <span className="cfg-sort-arrow">{sortDir === "desc" ? "▼" : "▲"}</span>}
                </th>
              ))}
              {showQuickAdd && <th className="cfg-th-action">快捷添加</th>}
            </tr>
          </thead>
          <tbody>
            {visible.map((p, index) => {
              const img = getPokemonPreviewImage(p);
              const bst = STAT_KEYS.reduce((s, k) => s + (p.baseStats?.[k] || 0), 0);
              const rowKey = `${p.id}-${p.formId || "d"}`;
              const isBusy = quickAddingKey === rowKey;
              const showFormBadge = Boolean(
                p.formName &&
                p.formType &&
                p.formType !== "default" &&
                p.formName !== p.nameZh,
              );
              return (
                <tr
                  key={rowKey}
                  className="cfg-picker-row"
                  onClick={() => onSelect(p, { seasonId: isUsageMode ? effectiveSeasonId : "", format: battleFormat })}
                >
                  {isUsageMode && (
                    <td className="cfg-td-rank">
                      {p.usageRank != null ? (
                        <div className="cfg-rank-cell">
                          <span className={`cfg-rank-num${p.usageRank <= 10 ? " is-top" : ""}`}>#{p.usageRank}</span>
                          {p.usageRankChange != null && p.usageRankChange !== 0 && (
                            <span className={`cfg-rank-delta${p.usageRankChange > 0 ? " is-up" : " is-down"}`}>
                              {p.usageRankChange > 0 ? `▲${p.usageRankChange}` : `▼${Math.abs(p.usageRankChange)}`}
                            </span>
                          )}
                        </div>
                      ) : (
                        <span className="cfg-rank-none">—</span>
                      )}
                    </td>
                  )}
                  <td className="cfg-td-img">
                    {img?.url && (
                      <ExternalImage
                        src={img.url}
                        alt={p.nameZh || ""}
                        width={36}
                        height={36}
                        loading={index < 16 ? "eager" : "lazy"}
                        fallbackText=""
                      />
                    )}
                  </td>
                  <td className="cfg-td-name">
                    <span className="cfg-td-name-zh" title={showFormBadge ? `${p.nameZh} · ${p.formName}` : p.nameZh}>
                      {p.nameZh || ""}
                    </span>
                    {showFormBadge ? (
                      <span className="cfg-td-form-tag" title={p.formName}>{p.formName}</span>
                    ) : (
                      <span className="cfg-td-name-en">{p.nameEn || ""}</span>
                    )}
                  </td>
                  <td className="cfg-td-types">
                    {p.primaryType && (
                      <span className={`type-chip type-${p.primaryType}`}>
                        <img className="type-chip-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${p.primaryType}@sm.png`} alt="" />
                        {p.primaryType}
                      </span>
                    )}
                    {p.secondaryType && (
                      <span className={`type-chip type-${p.secondaryType}`}>
                        <img className="type-chip-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${p.secondaryType}@sm.png`} alt="" />
                        {p.secondaryType}
                      </span>
                    )}
                  </td>
                  <td className="cfg-td-abilities">
                    {(p.abilities || []).map((a) => <span key={a} className="cfg-ability-pill">{a}</span>)}
                    {p.hiddenAbility && <span className="cfg-ability-pill cfg-ability-ha">{p.hiddenAbility}</span>}
                  </td>
                  {STAT_KEYS.map((k) => (
                    <td key={k} className="cfg-td-stat">{p.baseStats?.[k] || "—"}</td>
                  ))}
                  <td className="cfg-td-stat cfg-td-bst">{bst}</td>
                  {showQuickAdd && (
                    <td className="cfg-td-action" onClick={(e) => e.stopPropagation()}>
                      <button
                        type="button"
                        className="cfg-quick-add-btn"
                        disabled={Boolean(quickAddingKey)}
                        onClick={(e) => {
                          e.stopPropagation();
                          onQuickAddUsage(p, { seasonId: effectiveSeasonId, format: battleFormat, rowKey });
                        }}
                        title="按当前赛季主流配置直接添加"
                      >
                        {isBusy ? "添加中…" : "+ 主流"}
                      </button>
                    </td>
                  )}
                </tr>
              );
            })}
          </tbody>
        </table>
        {initialLoading && (
          <CompactListSkeleton variant="picker-table" rows={8} />
        )}
        {!initialLoading && allData.length === 0 && (
          <div className="cfg-picker-empty">没有找到匹配的宝可梦</div>
        )}
        {loadingMore && !initialLoading && (
          <Loading variant="text" text="加载更多…" className="cfg-picker-empty" style={{ padding: "8px 0" }} />
        )}
      </div>
    </div>
  );
}
