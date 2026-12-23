export interface UsageRankChartDomain {
    /** 较小（更靠上）的排名 */
    topRank: number;
    /** 较大（更靠下）的排名 */
    bottomRank: number
}

/**
 * 计算排名趋势图的纵轴范围（排名数字越小越靠上）
 *
 * 直接按历史窗口的 min/max 自适应时，长期稳定在高位（或低位）、每天只变动
 * 1-2 名也会被拉伸成占满绘图区的陡峭折线。这里给纵轴保留一个最小窗口：
 * 至少 10 名，且不少于中位排名的 20%，并额外留 20% 余量，让小幅波动保持平缓。
 */
export function getUsageRankChartDomain(ranks: number[]): UsageRankChartDomain {
    if (ranks.length == 0) {
        return { topRank: 1, bottomRank: 11 };
    }
    const bestRank = Math.min(...ranks);
    const worstRank = Math.max(...ranks);
    const midRank = (bestRank + worstRank) / 2;
    const minSpan = Math.max(10, Math.ceil(midRank * 0.2));
    const span = Math.ceil(Math.max(worstRank - bestRank, minSpan) * 1.2);
    const topRank = Math.max(1, Math.floor(midRank - span / 2));
    return { topRank, bottomRank: topRank + span }
}