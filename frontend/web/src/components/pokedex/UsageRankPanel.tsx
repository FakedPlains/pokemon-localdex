import { useLayoutEffect, useRef, useState } from "react";
import type { PokemonUsageData, PokemonUsageRankHistoryPoint } from "@pokemon-localdex/store-types";
import Loading from "../Loading.tsx";
import { getUsageRankChartDomain } from "../../utils/usageRankChart.ts";

interface SparkSize {
  width: number;
  height: number;
}

const SPARK_SIZE_FALLBACK: SparkSize = { width: 220, height: 44 };
/** 图表实际宽度达到该值后展示坐标轴刻度，窄卡片仍保持纯 sparkline */
const SPARK_AXIS_MIN_WIDTH = 320;

function formatSparkDate(date: string): string {
  return date.length >= 10 ? date.slice(5, 10) : date;
}

function buildTickIndices(total: number, plotWidth: number): number[] {
  if (total <= 1) return [0];
  const maxTicks = Math.max(2, Math.floor(plotWidth / 78));
  const count = Math.min(total, maxTicks);
  const indices = new Set<number>();
  for (let i = 0; i < count; i++) {
    indices.add(Math.round((i * (total - 1)) / (count - 1)));
  }
  return [...indices].sort((a, b) => a - b);
}

function RankSparkline({ history }: { history: PokemonUsageRankHistoryPoint[] }) {
  const svgRef = useRef<SVGSVGElement>(null);
  const [size, setSize] = useState<SparkSize>(SPARK_SIZE_FALLBACK);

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

  if (history.length < 2) return null;

  const { width, height } = size;
  const ranks = history.map((p) => p.rank);
  const bestRank = Math.min(...ranks);
  const worstRank = Math.max(...ranks);
  const isFlat = worstRank === bestRank;
  const { topRank, bottomRank } = getUsageRankChartDomain(ranks);
  const rankSpan = Math.max(bottomRank - topRank, 1);
  // 宽屏下把图表撑满剩余空间，同时补充坐标轴刻度，避免只得到一条被拉长的细线
  const showAxes = width >= SPARK_AXIS_MIN_WIDTH;
  const padLeft = showAxes ? 34 : 6;
  const padRight = showAxes ? 10 : 6;
  const padTop = showAxes ? 9 : 7;
  const padBottom = showAxes ? 20 : 7;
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

  const linePath = coords.map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
  const areaPath = `${linePath} L${coords[coords.length - 1].x.toFixed(1)},${baseY.toFixed(1)} L${coords[0].x.toFixed(1)},${baseY.toFixed(1)} Z`;

  const gridMarks: { rank: number; y: number }[] = [];
  if (showAxes) {
    if (isFlat) {
      gridMarks.push({ rank: bestRank, y: padTop + plotHeight / 2 });
    } else {
      gridMarks.push(
        { rank: topRank, y: padTop },
        { rank: Math.round((topRank + bottomRank) / 2), y: padTop + plotHeight / 2 },
        { rank: bottomRank, y: padTop + plotHeight },
      );
    }
  }
  const tickIndices = showAxes ? buildTickIndices(coords.length, plotWidth) : [];

  return (
    <div className="dex-rank-spark">
      <svg
        ref={svgRef}
        className="dex-rank-spark-svg"
        role="img"
        aria-label={`近 ${history.length} 日排名趋势，最新第 ${history[history.length - 1].rank} 名`}
      >
        {gridMarks.map((mark) => (
          <g key={`grid-${mark.rank}`} className="dex-rank-spark-grid">
            <line x1={padLeft} x2={width - padRight} y1={mark.y} y2={mark.y} />
            <text x={padLeft - 7} y={mark.y + 3.5} textAnchor="end">
              #{mark.rank}
            </text>
          </g>
        ))}
        <path className="dex-rank-spark-area" d={areaPath} />
        <path className="dex-rank-spark-line" d={linePath} />
        {coords.map((pt, idx) => (
          <circle
            key={pt.date}
            className={idx === coords.length - 1 ? "dex-rank-spark-dot is-latest" : "dex-rank-spark-dot"}
            cx={pt.x}
            cy={pt.y}
            r={idx === coords.length - 1 ? 3 : 1.8}
          >
            <title>{`${pt.date}  #${pt.rank}`}</title>
          </circle>
        ))}
        {tickIndices.map((idx) => (
          <text
            key={`tick-${coords[idx].date}`}
            className="dex-rank-spark-tick"
            x={coords[idx].x}
            y={height - 4}
            textAnchor={idx === 0 ? "start" : idx === coords.length - 1 ? "end" : "middle"}
          >
            {formatSparkDate(coords[idx].date)}
          </text>
        ))}
      </svg>
      <div className="dex-rank-spark-meta">
        <span>近 {history.length} 日</span>
        <span>高 #{bestRank} · 低 #{worstRank}</span>
      </div>
    </div>
  );
}

interface UsageRankPanelProps {
  usage: PokemonUsageData | null;
  loading: boolean;
  error: string | null;
  isFallback?: boolean;
}

export default function UsageRankPanel({ usage, loading, error, isFallback = false }: UsageRankPanelProps) {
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

  return (
    <div className="dex-hero-rank">
      <div className="dex-hero-rank-top">
        <div className="dex-hero-rank-main">
          <span className="dex-hero-rank-num">#{usage.rank}</span>
          {usage.rankChange != null && (
            <span
              className={`dex-hero-rank-delta ${
                usage.rankChange > 0
                  ? "is-up"
                  : usage.rankChange < 0
                    ? "is-down"
                    : "is-flat"
              }`}
              title={
                usage.previousRank != null
                  ? `上一统计日排名 #${usage.previousRank}`
                  : "较上一统计日变化"
              }
            >
              {usage.rankChange > 0
                ? `↑${usage.rankChange}`
                : usage.rankChange < 0
                  ? `↓${Math.abs(usage.rankChange)}`
                  : "持平"}
            </span>
          )}
        </div>
        <span className="dex-hero-rank-season">
          {usage.seasonCode} · {usage.regulationCode} · {usage.format === "double" ? "双打" : "单打"}
        </span>
        {isFallback && (
          <span
            className="dex-hero-rank-fallback"
            title="当前形态在此赛季无独立使用率，已回退展示默认形态数据"
          >
            默认形态使用率
          </span>
        )}
      </div>
      {usage.rankHistory && usage.rankHistory.length >= 2 && (
        <RankSparkline history={usage.rankHistory} />
      )}
    </div>
  );
}
