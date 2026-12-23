import type { PokemonUsageData, PokemonUsageRankHistoryPoint } from "@pokemon-localdex/store-types";
import Loading from "../Loading.tsx";
import { getUsageRankChartDomain } from "../../utils/usageRankChart.ts";

function RankSparkline({ history }: { history: PokemonUsageRankHistoryPoint[] }) {
  if (history.length < 2) return null;

  const width = 220;
  const height = 44;
  const padX = 6;
  const padY = 7;
  const ranks = history.map((p) => p.rank);
  const bestRank = Math.min(...ranks);
  const worstRank = Math.max(...ranks);
  const isFlat = worstRank === bestRank;
  const { topRank, bottomRank } = getUsageRankChartDomain(ranks);
  const rankSpan = bottomRank - topRank;

  const coords = history.map((point, idx) => {
    const x = padX + (idx / (history.length - 1)) * (width - padX * 2);
    const y = isFlat
      ? height / 2
      : padY + ((point.rank - topRank) / rankSpan) * (height - padY * 2);
    return { ...point, x, y };
  });

  const linePath = coords.map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
  const areaPath = `${linePath} L${coords[coords.length - 1].x.toFixed(1)},${(height - 2).toFixed(1)} L${coords[0].x.toFixed(1)},${(height - 2).toFixed(1)} Z`;

  return (
    <div className="dex-rank-spark">
      <svg className="dex-rank-spark-svg" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none">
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
