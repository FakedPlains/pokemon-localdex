export interface UsageRankChartDomain {
  /** 较小（更靠上）的排名 */
  topRank: number;
  /** 较大（更靠下）的排名 */
  bottomRank: number;
}

export interface UsageRankPoint {
  date: string;
  rank: number;
  /** 逐点赛季与规则元信息（单赛季及跨赛季/规则聚合均由后端填充） */
  seasonId?: number;
  seasonCode?: string;
  regulationCode?: string;
}

export type UsageRankRangeKey = "7d" | "14d" | "30d" | "season";

export interface UsageRankSeasonBand {
  key: string;
  seasonId?: number;
  seasonCode: string;
  regulationCode: string;
  startIndex: number;
  endIndex: number;
  pointCount: number;
  /** True when this band starts a different regulation from the preceding band */
  regulationChanged: boolean;
}

export interface UsageRankLineSegments {
  /** Contiguous index ranges drawn with solid line and area fill */
  solidRanges: Array<{ startIndex: number; endIndex: number }>;
  /** Cross-season absence gaps bridged with a dashed connector */
  gapBridges: Array<{ fromIndex: number; toIndex: number }>;
}

export interface UsageRankSummary {
  bestRank: number;
  bestIndex: number;
  worstRank: number;
  worstIndex: number;
  avgRank: number;
  /** 区间净变化：首日排名 - 末日排名（>0 表示上升） */
  netChange: number;
}

export interface UsageRankIntervalCompare {
  startIndex: number;
  endIndex: number;
  startPoint: UsageRankPoint;
  endPoint: UsageRankPoint;
  /** 从较早日期到较晚日期的排名变化（>0 表示上升） */
  delta: number;
  /** 跨度快照步数（endIndex - startIndex） */
  stepSpan: number;
}

export interface RankTooltipPosition {
  left: number;
  top: number;
  placement: "left" | "right";
}

const RANGE_LIMITS: Record<Exclude<UsageRankRangeKey, "season">, number> = {
  "7d": 7,
  "14d": 14,
  "30d": 30,
};

/**
 * 计算排名趋势图的纵轴范围（排名数字越小越靠上）
 *
 * 直接按历史窗口的 min/max 自适应时，长期稳定在高位（或低位）、每天只变动
 * 1-2 名也会被拉伸成占满绘图区的陡峭折线。这里给纵轴保留一个最小窗口：
 * 至少 10 名，且不少于中位排名的 20%，并额外留 20% 余量，让小幅波动保持平缓。
 */
export function getUsageRankChartDomain(ranks: number[]): UsageRankChartDomain {
  if (ranks.length === 0) {
    return { topRank: 1, bottomRank: 11 };
  }
  const bestRank = Math.min(...ranks);
  const worstRank = Math.max(...ranks);
  const midRank = (bestRank + worstRank) / 2;
  const minSpan = Math.max(10, Math.ceil(midRank * 0.2));
  const span = Math.ceil(Math.max(worstRank - bestRank, minSpan) * 1.2);
  const topRank = Math.max(1, Math.floor(midRank - span / 2));
  return { topRank, bottomRank: topRank + span };
}

/** 按时间窗口裁切排名历史（保持时间升序） */
export function sliceUsageRankHistory<T extends UsageRankPoint>(
  history: T[],
  range: UsageRankRangeKey,
): T[] {
  if (range === "season") return history;
  const limit = RANGE_LIMITS[range];
  if (history.length <= limit) return history;
  return history.slice(-limit);
}

/** 根据指针在图表容器内的水平坐标吸附到最近的数据点下标 */
export function findNearestRankPointIndex(
  offsetX: number,
  padLeft: number,
  plotWidth: number,
  count: number,
): number {
  if (count <= 0) return -1;
  if (count === 1) return 0;
  const ratio = (offsetX - padLeft) / Math.max(plotWidth, 1);
  const clamped = Math.max(0, Math.min(1, ratio));
  return Math.round(clamped * (count - 1));
}

/** 计算指定数据点相对上一统计日的排名变化（>0 表示上升，首日返回 null） */
export function computeRankDayDelta(
  history: UsageRankPoint[],
  index: number,
): number | null {
  if (index <= 0 || index >= history.length) return null;
  return history[index - 1].rank - history[index].rank;
}

/** 计算任意两个统计日之间的区间排名变化（按时间正序 start -> end，>0 表示上升） */
export function computeRankIntervalCompare(
  history: UsageRankPoint[],
  indexA: number,
  indexB: number,
): UsageRankIntervalCompare | null {
  if (
    indexA < 0 ||
    indexB < 0 ||
    indexA >= history.length ||
    indexB >= history.length ||
    indexA === indexB
  ) {
    return null;
  }
  const startIndex = Math.min(indexA, indexB);
  const endIndex = Math.max(indexA, indexB);
  const startPoint = history[startIndex];
  const endPoint = history[endIndex];
  return {
    startIndex,
    endIndex,
    startPoint,
    endPoint,
    delta: startPoint.rank - endPoint.rank,
    stepSpan: endIndex - startIndex,
  };
}

/** 计算当前可见区间内的最高、最低、平均排名与首尾净变化（极值并列时取较近日期） */
export function getUsageRankSummary(history: UsageRankPoint[]): UsageRankSummary | null {
  if (history.length === 0) return null;
  let bestRank = history[0].rank;
  let bestIndex = 0;
  let worstRank = history[0].rank;
  let worstIndex = 0;
  let sum = 0;

  for (let i = 0; i < history.length; i++) {
    const r = history[i].rank;
    sum += r;
    if (r <= bestRank) {
      bestRank = r;
      bestIndex = i;
    }
    if (r >= worstRank) {
      worstRank = r;
      worstIndex = i;
    }
  }

  return {
    bestRank,
    bestIndex,
    worstRank,
    worstIndex,
    avgRank: Math.round((sum / history.length) * 10) / 10,
    netChange: history[0].rank - history[history.length - 1].rank,
  };
}

/** 计算悬浮提示框的防溢出坐标（优先右侧，空间不足时自动翻转至左侧） */
export function computeRankTooltipPosition(
  pointX: number,
  pointY: number,
  containerWidth: number,
  containerHeight: number,
  tooltipWidth: number,
  tooltipHeight: number,
): RankTooltipPosition {
  const edgePad = 6;
  const gap = 12;
  const rightCandidate = pointX + gap;
  const leftCandidate = pointX - gap - tooltipWidth;

  let placement: "left" | "right" = "right";
  let rawLeft = rightCandidate;
  if (rightCandidate + tooltipWidth > containerWidth - edgePad && leftCandidate >= edgePad) {
    placement = "left";
    rawLeft = leftCandidate;
  } else if (rightCandidate + tooltipWidth > containerWidth - edgePad) {
    // 两侧都紧时选择空间更大的一侧
    const spaceRight = containerWidth - pointX;
    const spaceLeft = pointX;
    if (spaceLeft > spaceRight) {
      placement = "left";
      rawLeft = leftCandidate;
    }
  }

  const maxLeft = Math.max(edgePad, containerWidth - tooltipWidth - edgePad);
  const left = Math.max(edgePad, Math.min(rawLeft, maxLeft));

  const maxTop = Math.max(edgePad, containerHeight - tooltipHeight - edgePad);
  const top = Math.max(edgePad, Math.min(pointY - tooltipHeight / 2, maxTop));

  return { left: Math.round(left), top: Math.round(top), placement };
}

function getPointSeasonKey(point: UsageRankPoint): string {
  if (point.seasonId != null && point.seasonId > 0) return `id:${point.seasonId}`;
  if (point.seasonCode) return `code:${point.seasonCode}`;
  return "";
}

function parseIsoCalendarDay(dateStr: string): number | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(dateStr);
  if (!m) return null;
  const ms = Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  return Math.floor(ms / 86_400_000);
}

/**
 * Group chronologically ordered rank points into contiguous per-season bands so the SVG chart
 * can draw alternating season backgrounds, rollover dividers, and regulation-change markers.
 */
export function buildUsageRankSeasonBands(history: UsageRankPoint[]): UsageRankSeasonBand[] {
  if (history.length === 0) return [];
  const bands: UsageRankSeasonBand[] = [];

  for (let i = 0; i < history.length; i++) {
    const pt = history[i];
    const key = getPointSeasonKey(pt);
    if (!key) continue;

    const prev = bands[bands.length - 1];
    if (prev && prev.key === key && prev.endIndex === i - 1) {
      prev.endIndex = i;
      prev.pointCount += 1;
      continue;
    }

    const regCode = pt.regulationCode || "";
    const regulationChanged = Boolean(
      prev && prev.regulationCode && regCode && prev.regulationCode !== regCode,
    );
    bands.push({
      key,
      seasonId: pt.seasonId,
      seasonCode: pt.seasonCode || (pt.seasonId != null ? `S${pt.seasonId}` : ""),
      regulationCode: regCode,
      startIndex: i,
      endIndex: i,
      pointCount: 1,
      regulationChanged,
    });
  }

  return bands;
}

/**
 * Split a rank series into solid contiguous ranges and dashed cross-season gap bridges.
 * When a Pokemon is absent across a season/regulation boundary (calendar gap > maxContinuousGapDays),
 * bridging with a dashed line prevents implying continuous presence during excluded seasons.
 */
export function splitUsageRankSegments(
  history: UsageRankPoint[],
  maxContinuousGapDays = 2,
): UsageRankLineSegments {
  if (history.length === 0) {
    return { solidRanges: [], gapBridges: [] };
  }

  const solidRanges: Array<{ startIndex: number; endIndex: number }> = [];
  const gapBridges: Array<{ fromIndex: number; toIndex: number }> = [];
  let rangeStart = 0;

  for (let i = 1; i < history.length; i++) {
    const prev = history[i - 1];
    const curr = history[i];
    const prevKey = getPointSeasonKey(prev);
    const currKey = getPointSeasonKey(curr);
    const isSeasonSwitch = Boolean(prevKey && currKey && prevKey !== currKey);

    if (isSeasonSwitch) {
      const prevDay = parseIsoCalendarDay(prev.date);
      const currDay = parseIsoCalendarDay(curr.date);
      if (prevDay != null && currDay != null && currDay - prevDay > maxContinuousGapDays) {
        solidRanges.push({ startIndex: rangeStart, endIndex: i - 1 });
        gapBridges.push({ fromIndex: i - 1, toIndex: i });
        rangeStart = i;
      }
    }
  }

  solidRanges.push({ startIndex: rangeStart, endIndex: history.length - 1 });
  return { solidRanges, gapBridges };
}
