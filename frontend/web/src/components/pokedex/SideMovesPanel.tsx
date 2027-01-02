import { useEffect, useMemo, useRef, useState } from "react";
import { LEARN_METHOD_LABELS } from "@pokemon-localdex/store-types/constants";
import type { LearnsetMeta, LearnsetRecord, PokemonUsageMove } from "@pokemon-localdex/store-types";
import { describeLearnsetEntry, parseGenerationSelection } from "../../utils/helpers.ts";
import { getCachedApiData, unifiedApi, type ListData } from "../../utils/api.ts";
import { useDelayedLoading } from "../../hooks/useDelayedLoading.ts";
import {
  dedupeLearnsetByMove,
  formatUsagePercent,
  mergeLearnsetWithUsage,
  sortLearnsetByUsage,
  type LearnsetMoveWithUsage,
} from "../../utils/usageLearnset.ts";
import TypeChip from "../TypeChip.tsx";
import CategoryChip from "../CategoryChip.tsx";
import CustomSelect from "../CustomSelect.jsx";
import { SideMovesSkeleton } from "../Skeleton.tsx";

export interface SideMoveEquipPayload {
  id?: number | null;
  nameZh: string;
  type?: string;
}

interface SideMovesPanelProps {
  pokemonId: number;
  formId?: number | null;
  detailGeneration: string;
  onDetailGenerationChange: (gen: string) => void;
  usageMoves?: PokemonUsageMove[] | null;
  sortByUsage: boolean;
  championsSeasonSelected: boolean;
  equippedMoveNames?: string[];
  onToggleEquipMove?: (move: SideMoveEquipPayload) => void;
}

export default function SideMovesPanel({
  pokemonId,
  formId,
  detailGeneration,
  onDetailGenerationChange,
  usageMoves,
  sortByUsage,
  championsSeasonSelected,
  equippedMoveNames = [],
  onToggleEquipMove,
}: SideMovesPanelProps) {
  const [meta, setMeta] = useState<LearnsetMeta | null>(null);
  const [moves, setMoves] = useState<LearnsetRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [methodFilter, setMethodFilter] = useState("");
  const [search, setSearch] = useState("");
  const [expandedKey, setExpandedKey] = useState<string | null>(null);
  const [fallback, setFallback] = useState(false);
  const [version, setVersion] = useState<string | null>(null);

  // 切换宝可梦时重置局部筛选与展开状态
  useEffect(() => {
    setMethodFilter("");
    setSearch("");
    setExpandedKey(null);
    setVersion(null);
  }, [pokemonId, formId]);

  useEffect(() => {
    const metaPath = `/pokemon/${pokemonId}/learnset/meta`;
    const cachedMeta = getCachedApiData<LearnsetMeta | null>(metaPath);
    if (cachedMeta !== undefined) {
      setMeta(cachedMeta || { generations: [], forms: [], versionsByGen: {} });
      return;
    }
    let cancelled = false;
    setMeta(null);
    unifiedApi<LearnsetMeta | null>(metaPath).then((r) => {
      if (!cancelled) setMeta(r.data || { generations: [], forms: [], versionsByGen: {} });
    }).catch(() => {
      if (!cancelled) setMeta({ generations: [], forms: [], versionsByGen: {} });
    });
    return () => { cancelled = true; };
  }, [pokemonId]);

  const genOptions = useMemo(() => meta?.generations || [], [meta?.generations]);

  // 仅在首次进入赛季或切换宝可梦且 detailGeneration 为空时自动默认到 Champions(99)，不再锁死用户的手动切换
  const autoGenKeyRef = useRef<string>("");
  useEffect(() => {
    if (!championsSeasonSelected || genOptions.length === 0) return;
    const key = `${pokemonId}:${championsSeasonSelected}`;
    if (autoGenKeyRef.current === key) return;
    autoGenKeyRef.current = key;
    if (!detailGeneration && genOptions.includes(99)) {
      onDetailGenerationChange("99");
    }
  }, [pokemonId, championsSeasonSelected, genOptions, detailGeneration, onDetailGenerationChange]);

  const activeGen = useMemo(() => {
    const { generation: requested } = parseGenerationSelection(detailGeneration);
    if (requested && genOptions.includes(requested)) return requested;
    if (championsSeasonSelected && genOptions.includes(99)) return 99;
    const normal = genOptions.filter((g) => g !== 99);
    if (normal.length > 0) return normal[normal.length - 1];
    return genOptions[genOptions.length - 1] ?? null;
  }, [detailGeneration, genOptions, championsSeasonSelected]);

  const versions = activeGen ? (meta?.versionsByGen?.[activeGen] || []) : [];
  const selectedVersion = version && versions.some((v) => v.code === version)
    ? version
    : (versions[0]?.code ?? null);

  const resolvedFormId = useMemo(() => {
    const ids = (meta?.forms || []).map((f) => f.formId);
    if (formId && ids.includes(formId)) return formId;
    const fallbackForm = (meta?.forms || []).find((f) => f.isDefault);
    return fallbackForm?.formId ?? ids[0] ?? formId ?? null;
  }, [meta, formId]);

  useEffect(() => {
    if (!activeGen || resolvedFormId == null) {
      return;
    }
    const params = new URLSearchParams({
      generation: String(activeGen),
      formId: String(resolvedFormId),
    });
    if (selectedVersion) params.set("version", selectedVersion);
    const learnsetPath = `/pokemon/${pokemonId}/learnset?${params.toString()}`;
    const cachedLearnset = getCachedApiData<(ListData<LearnsetRecord> & { usesDefaultLearnset?: boolean }) | null>(learnsetPath);
    if (cachedLearnset !== undefined) {
      setMoves(cachedLearnset?.list || []);
      setFallback(Boolean(cachedLearnset?.usesDefaultLearnset));
      setLoading(false);
      return;
    }
    let cancelled = false;
    setLoading(true);
    unifiedApi<(ListData<LearnsetRecord> & { usesDefaultLearnset?: boolean }) | null>(learnsetPath)
      .then((r) => {
        const body = r.data;
        if (cancelled) return;
        setMoves(body?.list || []);
        setFallback(Boolean(body?.usesDefaultLearnset));
        setLoading(false);
      })
      .catch(() => {
        if (!cancelled) {
          setMoves([]);
          setLoading(false);
        }
      });
    return () => { cancelled = true; };
  }, [pokemonId, activeGen, resolvedFormId, selectedVersion]);

  // 合并使用率前先对 learnset 做同一数据源处理，保证 methodCounts 与 visibleMoves 口径一致
  const baseRows = useMemo<LearnsetMoveWithUsage[]>(() => {
    if (sortByUsage) {
      return sortLearnsetByUsage(mergeLearnsetWithUsage(dedupeLearnsetByMove(moves), usageMoves));
    }
    return moves;
  }, [moves, sortByUsage, usageMoves]);

  const methodCounts = useMemo(() => {
    const counts: Record<string, number> = {};
    for (const move of baseRows) {
      counts[move.learnMethod] = (counts[move.learnMethod] || 0) + 1;
    }
    return counts;
  }, [baseRows]);

  const visibleMoves = useMemo(() => {
    let rows = baseRows;
    if (methodFilter) rows = rows.filter((row) => row.learnMethod === methodFilter);
    const q = search.trim();
    if (q) rows = rows.filter((row) => (row.moveNameZh || "").includes(q));
    return rows;
  }, [baseRows, methodFilter, search]);

  const equippedSet = useMemo(() => new Set(equippedMoveNames), [equippedMoveNames]);

  const genSelectOptions = genOptions.map((gen) => ({
    value: String(gen),
    label: gen === 99 ? "Champions" : `第 ${gen} 世代`,
  }));

  const canEquip = Boolean(onToggleEquipMove);
  const isInitialMovesLoading = (loading || meta === null) && moves.length === 0;
  const isRefreshingMoves = loading && moves.length > 0;
  const showRefreshingPill = useDelayedLoading(isRefreshingMoves, 140);

  return (
    <div className="dex-side-moves">
      <div className="dex-bento-card-head">
        <div className="dex-bento-card-title-group">
          <h4 className="ov-heading">招式表</h4>
          <span className="dex-bento-badge">
            {sortByUsage ? "按使用率排序" : `${baseRows.length} 招`}
          </span>
        </div>
        {canEquip && (
          <span className="dex-bento-hint">点 + 装配到算伤/配装（{equippedMoveNames.length}/4）</span>
        )}
      </div>

      <div className="dex-side-moves-toolbar">
        <input
          className="mv-search-input"
          type="text"
          placeholder="搜索招式…"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        {genSelectOptions.length > 0 && (
          <CustomSelect
            value={activeGen != null ? String(activeGen) : ""}
            options={genSelectOptions}
            placeholder="世代"
            onChange={(val: string) => onDetailGenerationChange(val)}
            className="mv-gen-select"
          />
        )}
        {versions.length > 1 && (
          <CustomSelect
            value={selectedVersion || ""}
            options={versions.map((v) => ({ value: v.code, label: v.name }))}
            placeholder="版本"
            onChange={(val: string) => setVersion(val)}
            className="mv-version-select"
          />
        )}
      </div>

      {Object.keys(methodCounts).length > 1 && (
        <div className="mv-method-strip">
          <button
            type="button"
            className={`mv-method-pill ${!methodFilter ? "mv-method-pill-active" : ""}`}
            onClick={() => setMethodFilter("")}
          >
            全部 ({baseRows.length})
          </button>
          {Object.entries(methodCounts).map(([method, count]) => (
            <button
              key={method}
              type="button"
              className={`mv-method-pill ${methodFilter === method ? "mv-method-pill-active" : ""}`}
              onClick={() => setMethodFilter(methodFilter === method ? "" : method)}
            >
              {LEARN_METHOD_LABELS[method] || method} ({count})
            </button>
          ))}
        </div>
      )}

      {fallback && (
        <p className="muted dex-side-moves-fallback">当前形态无独立招式数据，显示的是默认形态的招式表。</p>
      )}

      {isInitialMovesLoading ? (
        <SideMovesSkeleton delayMs={180} />
      ) : visibleMoves.length === 0 ? (
        <p className="muted dex-side-moves-empty">没有匹配的招式。</p>
      ) : (
        <div className={`dex-side-moves-body shared-refresh-wrap${isRefreshingMoves ? " is-refreshing" : ""}`}>
          {showRefreshingPill && (
            <div className="shared-refresh-pill" role="status" aria-live="polite">
              <span className="pulse-dot" />
              <span>更新招式…</span>
            </div>
          )}
          <div className="dex-side-moves-body-inner shared-refresh-body">
          <div className={`dex-side-move-head${canEquip ? " has-equip" : ""}`}>
            <span>招式</span>
            <span>威力</span>
            <span>{sortByUsage ? "使用率" : "习得"}</span>
            {canEquip && <span />}
          </div>
          <ul className="dex-side-move-list">
            {visibleMoves.map((entry, idx) => {
              const key = `${entry.moveId || entry.moveNameZh}-${entry.learnMethod}-${idx}`;
              const open = expandedKey === key;
              const isEquipped = equippedSet.has(entry.moveNameZh);
              const isTopUsage = sortByUsage && (entry.usageRank || 99) <= 4;
              return (
                <li
                  key={key}
                  className={`dex-side-move-item${isTopUsage ? " is-top" : ""}${isEquipped ? " is-equipped" : ""}${open ? " is-open" : ""}`}
                >
                  <div
                    className={`dex-side-move-row${canEquip ? " has-equip" : ""}`}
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
                    <span className="dex-side-move-main">
                      <TypeChip type={entry.moveType || ""} iconOnly />
                      <CategoryChip category={entry.moveCategory || ""} iconOnly />
                      <span className="dex-side-move-name" title={entry.moveDescription || entry.moveNameZh}>
                        {entry.moveNameZh}
                      </span>
                    </span>
                    <span className="dex-side-move-power">{entry.movePower ?? "—"}</span>
                    {sortByUsage ? (
                      <span className={`dex-side-move-usage${entry.usage ? "" : " is-none"}`}>
                        {formatUsagePercent(entry.usage)}
                      </span>
                    ) : (
                      <span className="dex-side-move-method">{describeLearnsetEntry(entry) || "—"}</span>
                    )}
                    {canEquip && (
                      <button
                        type="button"
                        className={`dex-side-move-equip${isEquipped ? " is-active" : ""}`}
                        title={isEquipped ? "从当前配装移除" : "加入当前配装（最多 4 招）"}
                        onClick={(e) => {
                          e.stopPropagation();
                          onToggleEquipMove?.({
                            id: entry.moveId,
                            nameZh: entry.moveNameZh,
                            type: entry.moveType || undefined,
                          });
                        }}
                      >
                        {isEquipped ? "✓" : "+"}
                      </button>
                    )}
                  </div>
                  {open && (
                    <div className="dex-side-move-detail">
                      <div className="dex-side-move-detail-meta">
                        <span>{entry.moveCategory || "—"}</span>
                        <span>{describeLearnsetEntry(entry) || "—"}</span>
                        <span>命中 {entry.moveAccuracy != null ? `${entry.moveAccuracy}%` : "—"}</span>
                        <span>PP {entry.movePP ?? "—"}</span>
                        <a
                          className="dex-side-move-detail-link"
                          href={entry.moveId ? `/moves?expand=${entry.moveId}` : "/moves"}
                          onClick={(e) => e.stopPropagation()}
                        >
                          招式图鉴 ↗
                        </a>
                      </div>
                      {entry.moveDescription && <p>{entry.moveDescription}</p>}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
          </div>
        </div>
      )}
    </div>
  );
}
