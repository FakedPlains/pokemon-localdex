import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties } from "react";
import type {
  PokemonUsageData,
  PokemonUsageRankHistoryData,
  PokemonUsageRankSeasonSegment,
  UsageRankHistoryScope,
} from "@pokemon-localdex/store-types";
import Loading from "../Loading.tsx";
import Modal from "../Modal.tsx";
import { unifiedApi } from "../../utils/api.ts";
import { createLatestRequestGuard, isAbortError } from "../../utils/latestRequest.ts";
import {
  buildUsageRankSeasonBands,
  computeRankDayDelta,
  computeRankIntervalCompare,
  computeRankTooltipPosition,
  findNearestRankPointIndex,
  getUsageRankChartDomain,
  getUsageRankSummary,
  sliceUsageRankHistory,
  splitUsageRankSegments,
  type UsageRankPoint,
  type UsageRankRangeKey,
} from "../../utils/usageRankChart.ts";

interface SparkSize {
  width: number;
  height: number;
}

const COMPACT_SIZE_FALLBACK: SparkSize = { width: 280, height: 76 };
const EXPANDED_SIZE_FALLBACK: SparkSize = { width: 720, height: 268 };
/** 紧凑模式下图表实际宽度达到该值后展示坐标轴刻度 */
const SPARK_AXIS_MIN_WIDTH = 320;
const FULL_SEASON_DAYS = 365;
const MULTI_SEASON_DAYS = 1095;

/** 按 (pokemonId, formId, scope, target, format) 缓存已拉取的历史排名响应 */
const historyResponseCache = new Map<string, PokemonUsageRankHistoryData | null>();

function buildHistoryCacheKey(
  pokemonId: number,
  formId: number | null | undefined,
  scope: UsageRankHistoryScope,
  seasonId: number,
  regulationCode: string,
  format: string,
): string {
  const scopeTarget =
    scope === "season" ? String(seasonId) : scope === "regulation" ? regulationCode : "all";
  return `${pokemonId}:${formId ?? "d"}:${scope}:${scopeTarget}:${format}`;
}

function formatSparkDate(date: string): string {
  return date.length >= 10 ? date.slice(5, 10) : date;
}

function formatDeltaText(delta: number): string {
  if (delta > 0) return `↑${delta}`;
  if (delta < 0) return `↓${Math.abs(delta)}`;
  return "持平";
}

function deltaToneClass(delta: number): string {
  if (delta > 0) return "is-up";
  if (delta < 0) return "is-down";
  return "is-flat";
}

function buildTickIndices(total: number, plotWidth: number, expanded: boolean): number[] {
  if (total <= 1) return [0];
  const minStep = expanded ? 84 : 74;
  const maxTicks = Math.max(2, Math.floor(plotWidth / minStep));
  const count = Math.min(total, maxTicks);
  const indices = new Set<number>();
  for (let i = 0; i < count; i++) {
    indices.add(Math.round((i * (total - 1)) / (count - 1)));
  }
  return [...indices].sort((a, b) => a - b);
}

function buildGridMarks(
  topRank: number,
  bottomRank: number,
  bestRank: number,
  isFlat: boolean,
  padTop: number,
  plotHeight: number,
  expanded: boolean,
): { rank: number; y: number }[] {
  if (isFlat) {
    return [{ rank: bestRank, y: padTop + plotHeight / 2 }];
  }
  const span = Math.max(bottomRank - topRank, 1);
  const steps = expanded ? 4 : 2;
  const seen = new Set<number>();
  const marks: { rank: number; y: number }[] = [];
  for (let i = 0; i <= steps; i++) {
    const rank = Math.round(topRank + (span * i) / steps);
    if (seen.has(rank)) continue;
    seen.add(rank);
    const y = padTop + ((rank - topRank) / span) * plotHeight;
    marks.push({ rank, y });
  }
  return marks;
}

interface RankTrendChartProps {
  history: UsageRankPoint[];
  variant: "compact" | "expanded";
  pinnedIndex: number | null;
  onPinnedIndexChange: (index: number | null) => void;
  externalHighlightIndex?: number | null;
  highlightSeasonId?: number | null;
}

function RankTrendChart({
  history,
  variant,
  pinnedIndex,
  onPinnedIndexChange,
  externalHighlightIndex = null,
  highlightSeasonId = null,
}: RankTrendChartProps) {
  const expanded = variant === "expanded";
  const stageRef = useRef<HTMLDivElement>(null);
  const svgRef = useRef<SVGSVGElement>(null);
  const tooltipRef = useRef<HTMLDivElement>(null);
  const dragOriginRef = useRef<{ x: number; y: number } | null>(null);
  const gradientId = useId();

  const [size, setSize] = useState<SparkSize>(expanded ? EXPANDED_SIZE_FALLBACK : COMPACT_SIZE_FALLBACK);
  const [hoverIndex, setHoverIndex] = useState<number | null>(null);
  const [tooltipSize, setTooltipSize] = useState<{ width: number; height: number }>({ width: 152, height: 64 });

  // 当历史窗口或维度切换时清空残留的悬停索引
  useEffect(() => {
    setHoverIndex(null);
  }, [history]);

  useLayoutEffect(() => {
    const svg = svgRef.current;
    if (!svg) return;

    const syncSize = () => {
      const rect = svg.getBoundingClientRect();
      const width = Math.round(rect.width);
      const height = Math.round(rect.height);
      if (width <= 0 || height <= 0) return;
      setSize((prev) => (prev.width === width && prev.height === height ? prev : { width, height }));
    };

    syncSize();
    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", syncSize);
      return () => window.removeEventListener("resize", syncSize);
    }
    const observer = new ResizeObserver(syncSize);
    observer.observe(svg);
    return () => observer.disconnect();
  }, []);

  const seasonBands = useMemo(() => buildUsageRankSeasonBands(history), [history]);
  const lineSegments = useMemo(() => splitUsageRankSegments(history), [history]);
  const showSeasonBands = seasonBands.length > 1;

  const validPinnedIndex =
    pinnedIndex != null && pinnedIndex >= 0 && pinnedIndex < history.length ? pinnedIndex : null;
  const validExternalIndex =
    externalHighlightIndex != null &&
    externalHighlightIndex >= 0 &&
    externalHighlightIndex < history.length
      ? externalHighlightIndex
      : null;
  const activeIndex = hoverIndex ?? validExternalIndex;

  useLayoutEffect(() => {
    const el = tooltipRef.current;
    if (!el || activeIndex == null) return;
    const rect = el.getBoundingClientRect();
    const w = Math.round(rect.width);
    const h = Math.round(rect.height);
    if (w > 0 && h > 0) {
      setTooltipSize((prev) => (prev.width === w && prev.height === h ? prev : { width: w, height: h }));
    }
  }, [activeIndex, validPinnedIndex, history]);

  if (history.length < 2) return null;

  const { width, height } = size;
  const ranks = history.map((p) => p.rank);
  const bestRank = Math.min(...ranks);
  const worstRank = Math.max(...ranks);
  const isFlat = worstRank === bestRank;
  const { topRank, bottomRank } = getUsageRankChartDomain(ranks);
  const rankSpan = Math.max(bottomRank - topRank, 1);

  const showAxes = expanded || width >= SPARK_AXIS_MIN_WIDTH;
  const padLeft = expanded ? 44 : showAxes ? 36 : 8;
  const padRight = expanded ? 18 : showAxes ? 10 : 8;
  const padTop = expanded ? (showSeasonBands ? 24 : 16) : showAxes ? (showSeasonBands ? 16 : 10) : 8;
  const padBottom = expanded ? 26 : showAxes ? 20 : 8;
  const plotWidth = Math.max(width - padLeft - padRight, 1);
  const plotHeight = Math.max(height - padTop - padBottom, 1);
  const baseY = padTop + plotHeight;

  const coords = history.map((point, idx) => {
    const x = padLeft + (idx / (history.length - 1)) * plotWidth;
    const y = isFlat
      ? padTop + plotHeight / 2
      : padTop + ((point.rank - topRank) / rankSpan) * plotHeight;
    return { ...point, x, y };
  });

  // Compute screen-space X spans for each contiguous season band so dividers sit cleanly
  // at midpoints between adjacent seasons rather than directly overlapping data markers.
  const renderedBands = showSeasonBands
    ? seasonBands.map((band, bi) => {
        const prevBand = bi > 0 ? seasonBands[bi - 1] : null;
        const nextBand = bi < seasonBands.length - 1 ? seasonBands[bi + 1] : null;
        const x1 = prevBand
          ? (coords[prevBand.endIndex].x + coords[band.startIndex].x) / 2
          : padLeft;
        const x2 = nextBand
          ? (coords[band.endIndex].x + coords[nextBand.startIndex].x) / 2
          : width - padRight;
        return {
          ...band,
          x1,
          x2,
          bandWidth: Math.max(x2 - x1, 0),
          isAlt: bi % 2 === 1,
          isHighlighted: highlightSeasonId != null && band.seasonId === highlightSeasonId,
        };
      })
    : [];

  const solidPaths = lineSegments.solidRanges.map((seg) => {
    const slice = coords.slice(seg.startIndex, seg.endIndex + 1);
    if (slice.length < 2) return null;
    const linePath = slice
      .map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`)
      .join(" ");
    const areaPath = `${linePath} L${slice[slice.length - 1].x.toFixed(1)},${baseY.toFixed(1)} L${slice[0].x.toFixed(1)},${baseY.toFixed(1)} Z`;
    return { key: `${seg.startIndex}-${seg.endIndex}`, linePath, areaPath };
  }).filter((p): p is { key: string; linePath: string; areaPath: string } => p !== null);

  const gridMarks = showAxes
    ? buildGridMarks(topRank, bottomRank, bestRank, isFlat, padTop, plotHeight, expanded)
    : [];
  const tickIndices = showAxes ? buildTickIndices(coords.length, plotWidth, expanded) : [];

  const densePoints = (!expanded && coords.length > 35) || (expanded && coords.length > 90);

  const resolveIndexFromClientX = (clientX: number): number => {
    const svg = svgRef.current;
    if (!svg) return -1;
    const rect = svg.getBoundingClientRect();
    return findNearestRankPointIndex(clientX - rect.left, padLeft, plotWidth, coords.length);
  };

  const handlePointerMove = (e: React.PointerEvent<SVGSVGElement>) => {
    const idx = resolveIndexFromClientX(e.clientX);
    if (idx >= 0) setHoverIndex(idx);
  };

  const handlePointerDown = (e: React.PointerEvent<SVGSVGElement>) => {
    dragOriginRef.current = { x: e.clientX, y: e.clientY };
    const idx = resolveIndexFromClientX(e.clientX);
    if (idx >= 0) setHoverIndex(idx);
  };

  const handlePointerUp = (e: React.PointerEvent<SVGSVGElement>) => {
    const origin = dragOriginRef.current;
    dragOriginRef.current = null;
    if (!origin) return;
    const moved = Math.hypot(e.clientX - origin.x, e.clientY - origin.y);
    if (moved <= 6) {
      const idx = resolveIndexFromClientX(e.clientX);
      if (idx >= 0) {
        onPinnedIndexChange(validPinnedIndex === idx ? null : idx);
      }
    }
  };

  const handlePointerLeave = () => {
    dragOriginRef.current = null;
    setHoverIndex(null);
  };

  const handleKeyDown = (e: React.KeyboardEvent<SVGSVGElement>) => {
    if (e.key === "ArrowLeft") {
      e.preventDefault();
      setHoverIndex((prev) => {
        const cur = prev ?? validPinnedIndex ?? coords.length - 1;
        return Math.max(0, cur - 1);
      });
    } else if (e.key === "ArrowRight") {
      e.preventDefault();
      setHoverIndex((prev) => {
        const cur = prev ?? validPinnedIndex ?? 0;
        return Math.min(coords.length - 1, cur + 1);
      });
    } else if (e.key === "Enter" || e.key === " ") {
      if (activeIndex != null) {
        e.preventDefault();
        onPinnedIndexChange(validPinnedIndex === activeIndex ? null : activeIndex);
      }
    } else if (e.key === "Escape") {
      if (hoverIndex != null || validPinnedIndex != null) {
        e.preventDefault();
        setHoverIndex(null);
        onPinnedIndexChange(null);
      }
    }
  };

  const activePoint = activeIndex != null ? coords[activeIndex] : null;
  const pinnedPoint = validPinnedIndex != null ? coords[validPinnedIndex] : null;
  const activeDayDelta = activeIndex != null ? computeRankDayDelta(history, activeIndex) : null;
  const compareInfo =
    validPinnedIndex != null && activeIndex != null && validPinnedIndex !== activeIndex
      ? computeRankIntervalCompare(history, validPinnedIndex, activeIndex)
      : null;

  const comparePath = compareInfo
    ? coords
        .slice(compareInfo.startIndex, compareInfo.endIndex + 1)
        .map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`)
        .join(" ")
    : "";

  const tooltipPos = activePoint
    ? computeRankTooltipPosition(
        activePoint.x,
        activePoint.y,
        width,
        height,
        tooltipSize.width,
        tooltipSize.height,
      )
    : null;

  const crossSeasonCompare = Boolean(
    compareInfo &&
      compareInfo.startPoint.seasonCode &&
      compareInfo.endPoint.seasonCode &&
      compareInfo.startPoint.seasonCode !== compareInfo.endPoint.seasonCode,
  );

  return (
    <div
      ref={stageRef}
      className={`dex-rank-spark-stage${expanded ? " is-expanded" : ""}`}
    >
      <svg
        ref={svgRef}
        className={`dex-rank-spark-svg${expanded ? " is-expanded" : ""}`}
        role="img"
        tabIndex={0}
        aria-label={`共 ${history.length} 个统计日排名趋势，最新第 ${history[history.length - 1].rank} 名，使用左右方向键查看每日排名，回车锁定对比`}
        onPointerMove={handlePointerMove}
        onPointerDown={handlePointerDown}
        onPointerUp={handlePointerUp}
        onPointerLeave={handlePointerLeave}
        onPointerCancel={handlePointerLeave}
        onBlur={() => setHoverIndex(null)}
        onKeyDown={handleKeyDown}
      >
        <defs>
          <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor="var(--dex-theme)" stopOpacity="0.22" />
            <stop offset="100%" stopColor="var(--dex-theme)" stopOpacity="0.02" />
          </linearGradient>
        </defs>

        {/* 跨赛季交替底色带与赛季/规则切换边界 */}
        {renderedBands.map((band, bi) => {
          const labelText =
            expanded && band.regulationChanged && band.regulationCode && band.bandWidth >= 70
              ? `${band.seasonCode}·${band.regulationCode}`
              : band.seasonCode;
          const showLabel = (expanded && band.bandWidth >= 30) || (showAxes && band.bandWidth >= 46);
          return (
            <g key={`band-${band.key}-${bi}`}>
              {(band.isAlt || band.isHighlighted) && (
                <rect
                  className={`dex-rank-spark-season-band${band.isAlt ? " is-alt" : ""}${band.isHighlighted ? " is-highlighted" : ""}`}
                  x={band.x1}
                  y={padTop}
                  width={band.bandWidth}
                  height={plotHeight}
                />
              )}
              {bi > 0 && (
                <line
                  className={`dex-rank-spark-season-divider${band.regulationChanged ? " is-reg-change" : ""}`}
                  x1={band.x1}
                  x2={band.x1}
                  y1={padTop}
                  y2={baseY}
                />
              )}
              {showLabel && (
                <text
                  className={`dex-rank-spark-season-label${band.regulationChanged ? " is-reg-change" : ""}${band.isHighlighted ? " is-highlighted" : ""}`}
                  x={(band.x1 + band.x2) / 2}
                  y={padTop - (expanded ? 7 : 4)}
                  textAnchor="middle"
                >
                  {labelText}
                </text>
              )}
            </g>
          );
        })}

        {gridMarks.map((mark) => (
          <g key={`grid-${mark.rank}`} className="dex-rank-spark-grid">
            <line x1={padLeft} x2={width - padRight} y1={mark.y} y2={mark.y} />
            <text x={padLeft - 7} y={mark.y + 3.5} textAnchor="end">
              #{mark.rank}
            </text>
          </g>
        ))}

        {/* 跨日区间对比高亮带 */}
        {compareInfo && (
          <rect
            className="dex-rank-spark-compare-band"
            x={coords[compareInfo.startIndex].x}
            y={padTop}
            width={Math.max(coords[compareInfo.endIndex].x - coords[compareInfo.startIndex].x, 1)}
            height={plotHeight}
          />
        )}

        {/* 连续区间实线与面积填充 */}
        {solidPaths.map((seg) => (
          <g key={seg.key}>
            <path className="dex-rank-spark-area" d={seg.areaPath} fill={`url(#${gradientId})`} />
            <path className="dex-rank-spark-line" d={seg.linePath} />
          </g>
        ))}

        {/* 跨赛季缺席空窗虚线桥接 */}
        {lineSegments.gapBridges.map((gap) => (
          <line
            key={`gap-${gap.fromIndex}-${gap.toIndex}`}
            className="dex-rank-spark-gap-line"
            x1={coords[gap.fromIndex].x}
            y1={coords[gap.fromIndex].y}
            x2={coords[gap.toIndex].x}
            y2={coords[gap.toIndex].y}
          />
        ))}

        {comparePath && <path className="dex-rank-spark-compare-line" d={comparePath} />}

        {/* 基准日垂直参考线 */}
        {pinnedPoint && (
          <line
            className="dex-rank-spark-guide is-pinned"
            x1={pinnedPoint.x}
            x2={pinnedPoint.x}
            y1={padTop}
            y2={baseY}
          />
        )}

        {/* 当前悬停日垂直准星 */}
        {activePoint && (
          <line
            className="dex-rank-spark-guide is-active"
            x1={activePoint.x}
            x2={activePoint.x}
            y1={padTop}
            y2={baseY}
          />
        )}

        {/* 数据点 */}
        {coords.map((pt, idx) => {
          const isLatest = idx === coords.length - 1;
          const isActive = idx === activeIndex;
          const isPinned = idx === validPinnedIndex;
          const isSingleton =
            lineSegments.solidRanges.some((r) => r.startIndex === idx && r.endIndex === idx);
          if (densePoints && !isLatest && !isActive && !isPinned && !isSingleton) return null;
          const r = isActive
            ? (expanded ? 5 : 4.2)
            : isPinned
              ? (expanded ? 4.5 : 3.8)
              : isLatest || isSingleton
                ? (expanded ? 3.6 : 3)
                : expanded
                  ? 2.4
                  : 1.8;
          return (
            <g key={`${pt.date}-${idx}`}>
              {(isActive || isPinned) && (
                <circle
                  className={`dex-rank-spark-halo${isActive ? " is-active" : " is-pinned"}`}
                  cx={pt.x}
                  cy={pt.y}
                  r={r + 3.5}
                />
              )}
              <circle
                className={[
                  "dex-rank-spark-dot",
                  isLatest ? "is-latest" : "",
                  isPinned ? "is-pinned" : "",
                  isActive ? "is-active" : "",
                ]
                  .filter(Boolean)
                  .join(" ")}
                cx={pt.x}
                cy={pt.y}
                r={r}
              />
            </g>
          );
        })}

        {/* X 轴日期刻度 */}
        {tickIndices.map((idx) => (
          <text
            key={`tick-${coords[idx].date}-${idx}`}
            className="dex-rank-spark-tick"
            x={coords[idx].x}
            y={height - (expanded ? 6 : 4)}
            textAnchor={idx === 0 ? "start" : idx === coords.length - 1 ? "end" : "middle"}
          >
            {formatSparkDate(coords[idx].date)}
          </text>
        ))}
      </svg>

      {/* 玻璃态悬浮提示框 */}
      {activePoint && tooltipPos && (
        <div
          ref={tooltipRef}
          className={`dex-rank-tooltip is-${tooltipPos.placement}`}
          style={{ left: `${tooltipPos.left}px`, top: `${tooltipPos.top}px` }}
          role="status"
          aria-live="polite"
        >
          <div className="dex-rank-tooltip-head">
            <span className="dex-rank-tooltip-date">{activePoint.date}</span>
            {activePoint.seasonCode && (showSeasonBands || expanded) && (
              <span className="dex-rank-tooltip-tag">
                {activePoint.seasonCode}
                {activePoint.regulationCode ? `·${activePoint.regulationCode}` : ""}
              </span>
            )}
            {validPinnedIndex === activeIndex && (
              <span className="dex-rank-tooltip-pin">基准</span>
            )}
          </div>
          <div className="dex-rank-tooltip-main">
            <strong className="dex-rank-tooltip-rank">#{activePoint.rank}</strong>
            {activeDayDelta != null && (
              <span className={`dex-hero-rank-delta ${deltaToneClass(activeDayDelta)}`}>
                {formatDeltaText(activeDayDelta)}
              </span>
            )}
          </div>
          {compareInfo && (
            <div className="dex-rank-tooltip-compare">
              <span>
                {crossSeasonCompare ? `${compareInfo.startPoint.seasonCode} ` : ""}
                {formatSparkDate(compareInfo.startPoint.date)} #{compareInfo.startPoint.rank}
                {" → "}
                {crossSeasonCompare ? `${compareInfo.endPoint.seasonCode} ` : ""}
                {formatSparkDate(compareInfo.endPoint.date)} #{compareInfo.endPoint.rank}
              </span>
              <em className={deltaToneClass(compareInfo.delta)}>
                {formatDeltaText(compareInfo.delta)}
              </em>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

interface UsageRankPanelProps {
  usage: PokemonUsageData | null;
  loading: boolean;
  error: string | null;
  isFallback?: boolean;
  pokemonId?: number;
  pokemonName?: string;
  effectiveFormId?: number | null;
  themeStyle?: CSSProperties;
}

const RANGE_OPTIONS: { key: UsageRankRangeKey; label: string; compactLabel?: string; minDays?: number; modalOnly?: boolean }[] = [
  { key: "7d", label: "7日", minDays: 8 },
  { key: "14d", label: "14日", minDays: 15, modalOnly: true },
  { key: "30d", label: "30日" },
  { key: "season", label: "全赛季", compactLabel: "全季" },
];

export default function UsageRankPanel({
  usage,
  loading,
  error,
  isFallback = false,
  pokemonId,
  pokemonName,
  effectiveFormId = null,
  themeStyle,
}: UsageRankPanelProps) {
  const [scope, setScope] = useState<UsageRankHistoryScope>("season");
  const [range, setRange] = useState<UsageRankRangeKey>("30d");
  const [pinnedIndex, setPinnedIndex] = useState<number | null>(null);
  const [extremeHighlight, setExtremeHighlight] = useState<number | null>(null);
  const [highlightSeasonId, setHighlightSeasonId] = useState<number | null>(null);
  const [pinnedSeasonId, setPinnedSeasonId] = useState<number | null>(null);
  const [modalOpen, setModalOpen] = useState(false);

  const [fetchedData, setFetchedData] = useState<PokemonUsageRankHistoryData | null>(null);
  const [fetchedKey, setFetchedKey] = useState("");
  const [historyLoading, setHistoryLoading] = useState(false);
  const [historyError, setHistoryError] = useState<string | null>(null);
  const requestGuardRef = useRef(createLatestRequestGuard());

  useEffect(() => {
    const guard = requestGuardRef.current;
    return () => guard.invalidate();
  }, []);

  const usageIdentityKey =
    pokemonId && usage
      ? `${pokemonId}:${effectiveFormId ?? "d"}:${usage.seasonId}:${usage.format}`
      : "";

  const activeCacheKey =
    pokemonId && usage
      ? buildHistoryCacheKey(
          pokemonId,
          effectiveFormId,
          scope,
          usage.seasonId,
          usage.regulationCode || "",
          usage.format || "double",
        )
      : "";

  // 切换宝可梦/形态/赛季/赛制时重置维度、时间窗与局部交互状态
  useEffect(() => {
    requestGuardRef.current.invalidate();
    setScope("season");
    setRange("30d");
    setPinnedIndex(null);
    setExtremeHighlight(null);
    setHighlightSeasonId(null);
    setPinnedSeasonId(null);
    setModalOpen(false);
    setHistoryError(null);
    setHistoryLoading(false);
  }, [usageIdentityKey]);

  // 切换维度或时间窗口时清空基准点与高亮
  useEffect(() => {
    setPinnedIndex(null);
    setExtremeHighlight(null);
    setHighlightSeasonId(null);
    setPinnedSeasonId(null);
  }, [scope, range]);

  const loadHistoryForScope = useCallback(() => {
    if (!pokemonId || !usage || !activeCacheKey) return;

    if (historyResponseCache.has(activeCacheKey)) {
      setFetchedData(historyResponseCache.get(activeCacheKey) ?? null);
      setFetchedKey(activeCacheKey);
      setHistoryLoading(false);
      setHistoryError(null);
      return;
    }

    const token = requestGuardRef.current.next();
    setHistoryLoading(true);
    setHistoryError(null);

    const params = new URLSearchParams({
      scope,
      format: usage.format || "double",
      days: String(scope === "season" ? FULL_SEASON_DAYS : MULTI_SEASON_DAYS),
    });
    if (scope === "season") {
      params.set("seasonId", String(usage.seasonId));
    } else if (scope === "regulation") {
      if (usage.regulationCode) params.set("regulationCode", usage.regulationCode);
      if (usage.seasonId) params.set("seasonId", String(usage.seasonId));
    }
    if (effectiveFormId) {
      params.set("formId", String(effectiveFormId));
    }

    unifiedApi<PokemonUsageRankHistoryData | null>(`/pokemon/${pokemonId}/usage/history?${params.toString()}`, {
      signal: token.signal,
    })
      .then((resp) => {
        if (!token.isCurrent()) return;
        const payload = resp.data ?? null;
        historyResponseCache.set(activeCacheKey, payload);
        setFetchedData(payload);
        setFetchedKey(activeCacheKey);
        setHistoryLoading(false);
      })
      .catch((err: unknown) => {
        if (!token.isCurrent() || isAbortError(err)) return;
        setHistoryLoading(false);
        setHistoryError(
          scope === "season"
            ? "全赛季历史加载失败，已展示近期数据"
            : "跨赛季历史加载失败，请稍后重试",
        );
      });

    return () => {
      if (token.isCurrent()) {
        requestGuardRef.current.invalidate();
      }
    };
  }, [pokemonId, usage, activeCacheKey, scope, effectiveFormId]);

  // 切换到跨赛季/同规则维度，或在单赛季模式下切到“全赛季”/打开大图弹窗时按需拉取
  useEffect(() => {
    const needsFetch = scope !== "season" || range === "season" || modalOpen;
    if (!needsFetch) {
      if (activeCacheKey && historyResponseCache.has(activeCacheKey)) {
        setFetchedData(historyResponseCache.get(activeCacheKey) ?? null);
        setFetchedKey(activeCacheKey);
      }
      setHistoryLoading(false);
      setHistoryError(null);
      return;
    }
    return loadHistoryForScope();
  }, [scope, range, modalOpen, activeCacheKey, loadHistoryForScope]);

  const activeFetched = fetchedKey === activeCacheKey ? fetchedData : null;
  // Preserve previous scope's history while switching between season/regulation/all for the same pokemon
  // so the sparkline chart dims smoothly instead of collapsing to the empty placeholder height.
  const staleFetchedForSamePokemon =
    historyLoading &&
    !activeFetched &&
    fetchedData &&
    usageIdentityKey &&
    fetchedKey.startsWith(`${pokemonId}:${effectiveFormId ?? "d"}:`)
      ? fetchedData
      : null;

  const baseHistory = useMemo<UsageRankPoint[]>(() => {
    if (activeFetched?.history && activeFetched.history.length > 0) {
      return activeFetched.history;
    }
    if (staleFetchedForSamePokemon?.history && staleFetchedForSamePokemon.history.length > 0) {
      return staleFetchedForSamePokemon.history;
    }
    if (usage?.rankHistory && (scope === "season" || historyLoading)) {
      return usage.rankHistory.map((pt) => ({
        ...pt,
        seasonId: pt.seasonId ?? usage.seasonId,
        seasonCode: pt.seasonCode ?? usage.seasonCode,
        regulationCode: pt.regulationCode ?? usage.regulationCode,
      }));
    }
    return [];
  }, [activeFetched, staleFetchedForSamePokemon, scope, usage, historyLoading]);

  const visibleHistory = useMemo(() => {
    if (scope !== "season") return baseHistory;
    return sliceUsageRankHistory(baseHistory, range);
  }, [baseHistory, scope, range]);

  const seasonSegments = useMemo<PokemonUsageRankSeasonSegment[]>(() => {
    if (activeFetched?.seasons && activeFetched.seasons.length > 0) {
      return activeFetched.seasons;
    }
    if (staleFetchedForSamePokemon?.seasons && staleFetchedForSamePokemon.seasons.length > 0) {
      return staleFetchedForSamePokemon.seasons;
    }
    return [];
  }, [activeFetched, staleFetchedForSamePokemon]);

  const summary = useMemo(() => getUsageRankSummary(visibleHistory), [visibleHistory]);

  if (loading) {
    return (
      <div className="dex-hero-rank dex-hero-rank-loading">
        <Loading variant="inline" text="加载排名…" />
      </div>
    );
  }

  if (error || !usage) {
    return (
      <div className="dex-hero-rank dex-hero-rank-empty">
        <span>{error || "当前赛季暂无排名"}</span>
      </div>
    );
  }

  const hasChart = visibleHistory.length >= 2;
  const formatLabel = usage.format === "double" ? "双打" : "单打";
  const seasonTag = `${usage.seasonCode} · ${usage.regulationCode} · ${formatLabel}`;
  const scopeTag =
    scope === "all"
      ? `全部赛季 · ${formatLabel}`
      : scope === "regulation"
        ? `同规则 ${usage.regulationCode} · ${formatLabel}`
        : seasonTag;
  const pinnedPoint =
    pinnedIndex != null && pinnedIndex >= 0 && pinnedIndex < visibleHistory.length
      ? visibleHistory[pinnedIndex]
      : null;
  const effectiveHighlightSeasonId = highlightSeasonId ?? pinnedSeasonId;

  const scopeOptions: { key: UsageRankHistoryScope; label: string; compactLabel: string }[] = [
    { key: "season", label: "当前赛季", compactLabel: "本季" },
    ...(usage.regulationCode
      ? [{ key: "regulation" as const, label: `同规则 ${usage.regulationCode}`, compactLabel: "同规则" }]
      : []),
    { key: "all", label: "全部赛季", compactLabel: "跨季" },
  ];

  const renderScopeTabs = (compact: boolean) => (
    <div className="dex-rank-scope-tabs" role="tablist" aria-label="排名趋势统计维度">
      {scopeOptions.map((opt) => {
        const active = scope === opt.key;
        return (
          <button
            key={opt.key}
            type="button"
            role="tab"
            aria-selected={active}
            className={`dex-rank-scope-btn${active ? " is-active" : ""}`}
            onClick={() => setScope(opt.key)}
          >
            {compact ? opt.compactLabel : opt.label}
          </button>
        );
      })}
    </div>
  );

  const renderRangeTabs = (compact: boolean) => {
    if (scope !== "season") return null;
    return (
      <div className="dex-rank-range-tabs" role="tablist" aria-label="排名趋势时间范围">
        {RANGE_OPTIONS.map((opt) => {
          if (compact && opt.modalOnly) return null;
          const disabled =
            opt.key !== "season" &&
            opt.minDays != null &&
            baseHistory.length < opt.minDays;
          if (disabled) return null;
          const active = range === opt.key;
          const label =
            opt.key === "30d" && baseHistory.length < 30
              ? `近 ${baseHistory.length} 日`
              : compact && opt.compactLabel
                ? opt.compactLabel
                : opt.label;
          return (
            <button
              key={opt.key}
              type="button"
              role="tab"
              aria-selected={active}
              className={`dex-rank-range-btn${active ? " is-active" : ""}`}
              onClick={() => setRange(opt.key)}
            >
              {label}
            </button>
          );
        })}
      </div>
    );
  };

  const singleSeasonTruth = scope === "season" && seasonSegments.length === 1 ? seasonSegments[0] : null;
  const showMultiSeasonStrip = seasonSegments.length > 1 || (scope !== "season" && seasonSegments.length > 0);

  return (
    <div className="dex-hero-rank">
      <div className="dex-hero-rank-top">
        <div className="dex-hero-rank-main">
          <span className="dex-hero-rank-num">#{usage.rank}</span>
          {usage.rankChange != null && (
            <span
              className={`dex-hero-rank-delta ${deltaToneClass(usage.rankChange)}`}
              title={
                usage.previousRank != null
                  ? `上一统计日排名 #${usage.previousRank}`
                  : "较上一统计日变化"
              }
            >
              {formatDeltaText(usage.rankChange)}
            </span>
          )}
        </div>
        <div className="dex-hero-rank-actions">
          <span className="dex-hero-rank-season">{scopeTag}</span>
          <button
            type="button"
            className="dex-rank-expand-btn"
            onClick={() => setModalOpen(true)}
            title="展开大图查看详细排名趋势与跨赛季对比"
            aria-label="展开大图查看详细排名趋势与跨赛季对比"
          >
            <svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
              <polyline points="10,2 14,2 14,6" />
              <line x1="9" y1="7" x2="14" y2="2" />
              <polyline points="6,14 2,14 2,10" />
              <line x1="7" y1="9" x2="2" y2="14" />
            </svg>
          </button>
        </div>
        {isFallback && (
          <span
            className="dex-hero-rank-fallback"
            title="当前形态在此赛季无独立使用率，已回退展示默认形态数据"
          >
            默认形态使用率
          </span>
        )}
      </div>

      <div className={`dex-rank-spark${historyLoading && hasChart ? " is-refreshing" : ""}`}>
        {hasChart ? (
          <RankTrendChart
            history={visibleHistory}
            variant="compact"
            pinnedIndex={pinnedIndex}
            onPinnedIndexChange={setPinnedIndex}
            externalHighlightIndex={extremeHighlight}
            highlightSeasonId={effectiveHighlightSeasonId}
          />
        ) : historyLoading ? (
          <div className="dex-rank-empty-chart">
            <Loading variant="inline" text="载入历史趋势…" />
          </div>
        ) : (
          <div className="dex-rank-empty-chart">
            <span>
              {historyError ||
                (visibleHistory.length === 1
                  ? "当前范围仅 1 个统计日，可切换同规则或跨季查看"
                  : "当前范围暂无足够历史排名数据")}
            </span>
          </div>
        )}

        {/* Single-row footer keeps sparkline tall and card height invariant across 本季 / 同规则 / 跨季 (fine range tabs live in the expanded modal). */}
        <div className="dex-rank-spark-meta">
          <div className="dex-rank-spark-meta-left">
            {renderScopeTabs(true)}
            {historyLoading && hasChart && (
              <span className="dex-rank-loading-hint">载入中…</span>
            )}
          </div>
          <div className="dex-rank-spark-extremes">
            {summary && hasChart ? (
              <>
                <button
                  type="button"
                  className={`dex-rank-extreme-btn${pinnedIndex === summary.bestIndex ? " is-active" : ""}`}
                  onMouseEnter={() => setExtremeHighlight(summary.bestIndex)}
                  onMouseLeave={() => setExtremeHighlight(null)}
                  onFocus={() => setExtremeHighlight(summary.bestIndex)}
                  onBlur={() => setExtremeHighlight(null)}
                  onClick={() =>
                    setPinnedIndex((prev) => (prev === summary.bestIndex ? null : summary.bestIndex))
                  }
                  title={`区间最高排名（${visibleHistory[summary.bestIndex]?.date}），点击锁定对比`}
                >
                  高 #{summary.bestRank}
                </button>
                <span className="dex-rank-extreme-sep">·</span>
                <button
                  type="button"
                  className={`dex-rank-extreme-btn${pinnedIndex === summary.worstIndex ? " is-active" : ""}`}
                  onMouseEnter={() => setExtremeHighlight(summary.worstIndex)}
                  onMouseLeave={() => setExtremeHighlight(null)}
                  onFocus={() => setExtremeHighlight(summary.worstIndex)}
                  onBlur={() => setExtremeHighlight(null)}
                  onClick={() =>
                    setPinnedIndex((prev) => (prev === summary.worstIndex ? null : summary.worstIndex))
                  }
                  title={`区间最低排名（${visibleHistory[summary.worstIndex]?.date}），点击锁定对比`}
                >
                  低 #{summary.worstRank}
                </button>
                {pinnedPoint && (
                  <button
                    type="button"
                    className="dex-rank-unpin-btn"
                    onClick={() => setPinnedIndex(null)}
                    title={`取消对比基准日（${pinnedPoint.date} #${pinnedPoint.rank}）`}
                  >
                    基准 {formatSparkDate(pinnedPoint.date)} ×
                  </button>
                )}
              </>
            ) : (
              <span className="dex-rank-meta-placeholder" aria-hidden="true" />
            )}
          </div>
        </div>
      </div>

      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={`${pokemonName ? `${pokemonName} · ` : ""}排名趋势`}
        maxWidth="880px"
        headerExtra={
          <div className="dex-rank-modal-header-extra" style={themeStyle}>
            <div className="dex-rank-modal-controls">
              {renderScopeTabs(false)}
              {renderRangeTabs(false)}
            </div>
            <span className="dex-rank-modal-season-pill">{scopeTag}</span>
          </div>
        }
      >
        <div className="dex-rank-modal-body" style={themeStyle}>
          {summary && visibleHistory.length > 0 && (
            <div className="dex-rank-modal-stats">
              <div className="dex-rank-stat-card">
                <span className="dex-rank-stat-label">最新排名</span>
                <div className="dex-rank-stat-val-row">
                  <strong>#{activeFetched?.currentRank ?? usage.rank}</strong>
                  {(activeFetched?.rankChange ?? usage.rankChange) != null && (
                    <span
                      className={`dex-hero-rank-delta ${deltaToneClass((activeFetched?.rankChange ?? usage.rankChange) as number)}`}
                    >
                      {formatDeltaText((activeFetched?.rankChange ?? usage.rankChange) as number)}
                    </span>
                  )}
                </div>
                <span className="dex-rank-stat-sub">
                  {visibleHistory[visibleHistory.length - 1]?.date}
                  {scope !== "season" && visibleHistory[visibleHistory.length - 1]?.seasonCode
                    ? ` · ${visibleHistory[visibleHistory.length - 1].seasonCode}`
                    : ""}
                </span>
              </div>
              <button
                type="button"
                className={`dex-rank-stat-card is-clickable${pinnedIndex === summary.bestIndex ? " is-active" : ""}`}
                onMouseEnter={() => setExtremeHighlight(summary.bestIndex)}
                onMouseLeave={() => setExtremeHighlight(null)}
                onClick={() =>
                  setPinnedIndex((prev) => (prev === summary.bestIndex ? null : summary.bestIndex))
                }
              >
                <span className="dex-rank-stat-label">区间最高</span>
                <div className="dex-rank-stat-val-row">
                  <strong>#{summary.bestRank}</strong>
                </div>
                <span className="dex-rank-stat-sub">
                  {visibleHistory[summary.bestIndex]?.date}
                  {scope !== "season" && visibleHistory[summary.bestIndex]?.seasonCode
                    ? ` · ${visibleHistory[summary.bestIndex].seasonCode}`
                    : ""}
                </span>
              </button>
              <button
                type="button"
                className={`dex-rank-stat-card is-clickable${pinnedIndex === summary.worstIndex ? " is-active" : ""}`}
                onMouseEnter={() => setExtremeHighlight(summary.worstIndex)}
                onMouseLeave={() => setExtremeHighlight(null)}
                onClick={() =>
                  setPinnedIndex((prev) => (prev === summary.worstIndex ? null : summary.worstIndex))
                }
              >
                <span className="dex-rank-stat-label">区间最低</span>
                <div className="dex-rank-stat-val-row">
                  <strong>#{summary.worstRank}</strong>
                </div>
                <span className="dex-rank-stat-sub">
                  {visibleHistory[summary.worstIndex]?.date}
                  {scope !== "season" && visibleHistory[summary.worstIndex]?.seasonCode
                    ? ` · ${visibleHistory[summary.worstIndex].seasonCode}`
                    : ""}
                </span>
              </button>
              <div className="dex-rank-stat-card">
                <span className="dex-rank-stat-label">区间均值 · 净变化</span>
                <div className="dex-rank-stat-val-row">
                  <strong>#{summary.avgRank}</strong>
                  <span className={`dex-hero-rank-delta ${deltaToneClass(summary.netChange)}`}>
                    {formatDeltaText(summary.netChange)}
                  </span>
                </div>
                <span className="dex-rank-stat-sub">
                  共 {visibleHistory.length} 个统计日
                  {seasonSegments.length > 1 ? ` · ${seasonSegments.length} 赛季` : ""}
                </span>
              </div>
            </div>
          )}

          <div className="dex-rank-modal-hint-bar">
            <span>
              移动鼠标或滑动查看每日排名，点击任意日期可锁定为基准点对比区间变化
            </span>
            {historyLoading && <span className="dex-rank-loading-hint">正在载入历史数据…</span>}
            {historyError && <span className="dex-rank-error-hint">{historyError}</span>}
            {pinnedPoint && (
              <button
                type="button"
                className="dex-rank-unpin-btn"
                onClick={() => setPinnedIndex(null)}
              >
                已锁定基准：{pinnedPoint.date}
                {pinnedPoint.seasonCode && scope !== "season" ? ` (${pinnedPoint.seasonCode})` : ""}
                （#{pinnedPoint.rank}）× 清除
              </button>
            )}
          </div>

          <div className={`dex-rank-modal-chart-wrap${historyLoading && hasChart ? " is-refreshing" : ""}`}>
            {hasChart ? (
              <RankTrendChart
                history={visibleHistory}
                variant="expanded"
                pinnedIndex={pinnedIndex}
                onPinnedIndexChange={setPinnedIndex}
                externalHighlightIndex={extremeHighlight}
                highlightSeasonId={effectiveHighlightSeasonId}
              />
            ) : historyLoading ? (
              <div className="dex-rank-empty-chart is-modal">
                <Loading variant="inline" text="正在载入排名趋势…" />
              </div>
            ) : (
              <div className="dex-rank-empty-chart is-modal">
                <span>
                  {historyError ||
                    `当前维度仅有 ${visibleHistory.length} 个统计日，暂不足以绘制连续折线`}
                </span>
              </div>
            )}
          </div>

          {showMultiSeasonStrip && (
            <div
              className={`dex-rank-season-strip${historyLoading && !activeFetched ? " is-refreshing" : ""}`}
              aria-label="各赛季真实汇总"
            >
              <div className="dex-rank-season-strip-head">
                <span>各赛季完整表现（悬停或点击高亮对应区间）</span>
                {pinnedSeasonId != null && (
                  <button
                    type="button"
                    className="dex-rank-unpin-btn"
                    onClick={() => setPinnedSeasonId(null)}
                  >
                    取消赛季高亮 ×
                  </button>
                )}
              </div>
              <div className="dex-rank-season-cards">
                {seasonSegments.map((seg) => {
                  const active = pinnedSeasonId === seg.seasonId;
                  return (
                    <button
                      key={seg.seasonId}
                      type="button"
                      className={`dex-rank-season-card${active ? " is-active" : ""}`}
                      onMouseEnter={() => setHighlightSeasonId(seg.seasonId)}
                      onMouseLeave={() => setHighlightSeasonId(null)}
                      onFocus={() => setHighlightSeasonId(seg.seasonId)}
                      onBlur={() => setHighlightSeasonId(null)}
                      onClick={() =>
                        setPinnedSeasonId((prev) => (prev === seg.seasonId ? null : seg.seasonId))
                      }
                    >
                      <div className="dex-rank-season-card-head">
                        <strong>{seg.seasonCode}</strong>
                        <span className="dex-rank-season-card-reg">{seg.regulationCode}</span>
                        <span className="dex-rank-season-card-days">{seg.pointCount} 天</span>
                      </div>
                      <div className="dex-rank-season-card-metrics">
                        <span>高 <b>#{seg.bestRank}</b></span>
                        <span>低 <b>#{seg.worstRank}</b></span>
                        <span>末 <b>#{seg.latestRank}</b></span>
                      </div>
                      {seg.startDate && seg.endDate && (
                        <div className="dex-rank-season-card-dates">
                          {seg.startDate} ～ {seg.endDate}
                        </div>
                      )}
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          <div className="dex-rank-modal-footer">
            <span>
              {visibleHistory.length > 0
                ? `折线窗口：${visibleHistory[0].date} ～ ${visibleHistory[visibleHistory.length - 1].date}`
                : "暂无折线窗口数据"}
              {singleSeasonTruth && singleSeasonTruth.pointCount > visibleHistory.length
                ? ` · 全赛季真实极值：高 #${singleSeasonTruth.bestRank} / 低 #${singleSeasonTruth.worstRank}（共 ${singleSeasonTruth.pointCount} 天）`
                : seasonSegments.length > 1
                  ? ` · 涵盖 ${seasonSegments.length} 个赛季（${seasonSegments[0].seasonCode} ～ ${seasonSegments[seasonSegments.length - 1].seasonCode}）`
                  : `（${usage.seasonCode} · ${usage.regulationCode}）`}
            </span>
            {isFallback && <span>当前形态无独立使用率，已回退展示默认形态</span>}
          </div>
        </div>
      </Modal>
    </div>
  );
}
