import type { CSSProperties, ReactNode } from "react";
import { useDelayedLoading } from "../hooks/useDelayedLoading.ts";

interface SkeletonBlockProps {
  width?: number | string;
  height?: number | string;
  radius?: number | string;
  circle?: boolean;
  className?: string;
  style?: CSSProperties;
}

function toCssSize(value: number | string | undefined): string | undefined {
  if (value === undefined) return undefined;
  return typeof value === "number" ? `${value}px` : value;
}

/**
 * Atomic skeleton placeholder block with glassmorphism shimmer.
 */
export function SkeletonBlock({
  width,
  height,
  radius,
  circle = false,
  className = "",
  style,
}: SkeletonBlockProps) {
  const mergedStyle: CSSProperties = {
    width: toCssSize(width),
    height: toCssSize(height),
    borderRadius: circle ? "50%" : toCssSize(radius),
    ...style,
  };
  return <span className={`sk-block ${className}`.trim()} style={mergedStyle} aria-hidden="true" />;
}

interface SkeletonShellProps {
  label: string;
  delayMs?: number;
  className?: string;
  style?: CSSProperties;
  children: ReactNode;
}

/**
 * Reserves exact layout space immediately while delaying visual shimmer fade-in
 * so cache hits (< delayMs) never flash skeleton blocks.
 */
function SkeletonShell({
  label,
  delayMs = 80,
  className = "",
  style,
  children,
}: SkeletonShellProps) {
  const visible = useDelayedLoading(true, delayMs);
  return (
    <div
      className={`sk-shell${visible ? " is-visible" : ""} ${className}`.trim()}
      style={style}
      role="status"
      aria-busy="true"
    >
      <span className="sk-sr-only">{label}</span>
      {children}
    </div>
  );
}

/* ── 1. Pokedex List Skeleton (Card Grid / Table View) ── */
interface PokedexListSkeletonProps {
  viewMode?: "card" | "list";
  count?: number;
  delayMs?: number;
}

export function PokedexListSkeleton({
  viewMode = "card",
  count = 18,
  delayMs = 80,
}: PokedexListSkeletonProps) {
  if (viewMode === "list") {
    const rows = Math.min(count, 12);
    return (
      <SkeletonShell label="正在加载宝可梦列表…" delayMs={delayMs} className="sk-dex-table-wrap">
        <div className="panel sk-dex-table">
          <div className="sk-dex-table-head">
            <SkeletonBlock width={36} height={12} />
            <SkeletonBlock width={96} height={12} />
            <SkeletonBlock width={72} height={12} />
            <SkeletonBlock width={120} height={12} />
          </div>
          {Array.from({ length: rows }).map((_, i) => (
            <div key={i} className="sk-dex-table-row">
              <SkeletonBlock width={38} height={14} />
              <div className="sk-dex-table-name">
                <SkeletonBlock width={38} height={38} radius={10} />
                <div className="sk-col-stack">
                  <SkeletonBlock width={72 + (i % 3) * 16} height={14} />
                  <SkeletonBlock width={54 + (i % 2) * 18} height={11} />
                </div>
              </div>
              <div className="sk-pill-row">
                <SkeletonBlock width={46} height={20} radius={999} />
                {i % 2 === 0 && <SkeletonBlock width={46} height={20} radius={999} />}
              </div>
              <div className="sk-dex-table-stats">
                {Array.from({ length: 7 }).map((__, s) => (
                  <SkeletonBlock key={s} width={28} height={14} />
                ))}
              </div>
            </div>
          ))}
        </div>
      </SkeletonShell>
    );
  }

  return (
    <SkeletonShell label="正在加载宝可梦图鉴…" delayMs={delayMs}>
      <div className="dex-list sk-dex-list">
        {Array.from({ length: count }).map((_, i) => (
          <div key={i} className="sk-dex-card">
            <div className="sk-dex-card-top">
              <SkeletonBlock width={42} height={13} radius={999} />
            </div>
            <SkeletonBlock width={84} height={84} radius={18} className="sk-dex-card-img" />
            <SkeletonBlock width={76 + (i % 3) * 14} height={15} />
            <SkeletonBlock width={58 + (i % 2) * 18} height={11} />
            <div className="sk-pill-row">
              <SkeletonBlock width={44} height={20} radius={999} />
              {i % 3 !== 2 && <SkeletonBlock width={44} height={20} radius={999} />}
            </div>
          </div>
        ))}
      </div>
    </SkeletonShell>
  );
}

/* ── 2. Usage Rank Skeleton (Card / Compact Chart / Modal Chart) ── */
interface UsageRankSkeletonProps {
  variant?: "card" | "chart-compact" | "chart-modal";
  delayMs?: number;
}

function RankWaveBars({ bars = 12 }: { bars?: number }) {
  const heights = [36, 52, 46, 68, 60, 74, 66, 80, 72, 62, 76, 84, 70, 78, 64, 82];
  return (
    <div className="sk-rank-wave" aria-hidden="true">
      {Array.from({ length: bars }).map((_, i) => (
        <span
          key={i}
          className="sk-block sk-rank-wave-bar"
          style={{ height: `${heights[i % heights.length]}%` }}
        />
      ))}
    </div>
  );
}

export function UsageRankSkeleton({
  variant = "card",
  delayMs = 80,
}: UsageRankSkeletonProps) {
  if (variant === "chart-compact") {
    return (
      <SkeletonShell label="正在载入历史趋势…" delayMs={delayMs} className="dex-rank-empty-chart sk-rank-chart-box">
        <RankWaveBars bars={12} />
      </SkeletonShell>
    );
  }

  if (variant === "chart-modal") {
    return (
      <SkeletonShell label="正在载入排名趋势…" delayMs={delayMs} className="dex-rank-empty-chart is-modal sk-rank-chart-box is-modal">
        <RankWaveBars bars={16} />
      </SkeletonShell>
    );
  }

  return (
    <SkeletonShell label="正在加载排名趋势…" delayMs={delayMs} className="dex-hero-rank sk-hero-rank">
      <div className="dex-hero-rank-top">
        <div className="dex-hero-rank-main">
          <SkeletonBlock width={58} height={28} radius={8} />
          <SkeletonBlock width={38} height={18} radius={999} />
        </div>
        <div className="dex-hero-rank-actions">
          <SkeletonBlock width={96} height={14} />
          <SkeletonBlock width={24} height={24} radius={7} />
        </div>
      </div>

      <div className="dex-rank-spark">
        <div className="dex-rank-spark-stage sk-rank-chart-box">
          <RankWaveBars bars={12} />
        </div>
        <div className="dex-rank-spark-meta">
          <SkeletonBlock width={128} height={22} radius={8} />
          <SkeletonBlock width={76} height={16} radius={6} />
        </div>
      </div>
    </SkeletonShell>
  );
}

/* ── 3. Side Moves & Evolution Skeletons ── */
export function SideMovesSkeleton({ rows = 9, delayMs = 80 }: { rows?: number; delayMs?: number }) {
  return (
    <SkeletonShell label="正在加载招式表…" delayMs={delayMs} className="sk-side-moves">
      <div className="sk-side-moves-head">
        <SkeletonBlock width={40} height={11} />
        <SkeletonBlock width={28} height={11} />
        <SkeletonBlock width={42} height={11} />
      </div>
      <div className="sk-side-moves-list">
        {Array.from({ length: rows }).map((_, i) => (
          <div key={i} className="sk-side-move-row">
            <div className="sk-side-move-main">
              <SkeletonBlock width={18} height={18} circle />
              <SkeletonBlock width={18} height={18} circle />
              <SkeletonBlock width={68 + (i % 4) * 16} height={14} />
            </div>
            <SkeletonBlock width={26} height={13} />
            <SkeletonBlock width={42} height={13} />
          </div>
        ))}
      </div>
    </SkeletonShell>
  );
}

export function EvolutionSkeleton({ delayMs = 80 }: { delayMs?: number }) {
  return (
    <SkeletonShell label="正在加载进化链…" delayMs={delayMs} className="tab-evolution sk-evolution">
      <div className="sk-evo-row">
        {[0, 1, 2].map((idx) => (
          <div key={idx} className="sk-evo-group">
            {idx > 0 && <SkeletonBlock width={28} height={10} radius={999} />}
            <div className="sk-evo-node">
              <SkeletonBlock width={54} height={54} radius={14} />
              <SkeletonBlock width={52} height={12} />
            </div>
          </div>
        ))}
      </div>
    </SkeletonShell>
  );
}

/* ── 4. Pokedex Detail Bento Workbench Skeleton ── */
export function PokedexDetailSkeleton({
  hasSeason = false,
  delayMs = 80,
}: {
  hasSeason?: boolean;
  delayMs?: number;
}) {
  return (
    <SkeletonShell label="正在加载宝可梦详情…" delayMs={delayMs} className="drawer-content dex-bento sk-bento-detail">
      <div className={`dex-bento-columns${hasSeason ? " has-rank" : ""}`}>
        <section className="dex-bento-card dex-bento-hero">
          <div className="sk-detail-img-wrap">
            <SkeletonBlock width={136} height={136} radius={20} />
          </div>
          <div className="sk-detail-intro">
            <div className="sk-pill-row">
              <SkeletonBlock width={52} height={16} radius={6} />
              <SkeletonBlock width={116} height={24} radius={8} />
              <SkeletonBlock width={72} height={15} radius={6} />
            </div>
            <div className="sk-pill-row">
              <SkeletonBlock width={58} height={24} radius={999} />
              <SkeletonBlock width={58} height={24} radius={999} />
              <SkeletonBlock width={96} height={22} radius={999} />
            </div>
            <div className="sk-pill-row">
              <SkeletonBlock width={32} height={16} />
              <SkeletonBlock width={76} height={26} radius={999} />
              <SkeletonBlock width={86} height={26} radius={999} />
            </div>
            <div className="sk-pill-row">
              <SkeletonBlock width={32} height={16} />
              <SkeletonBlock width={68} height={24} radius={999} />
              <SkeletonBlock width={84} height={24} radius={999} />
            </div>
          </div>
        </section>

        {hasSeason && (
          <section className="dex-bento-card dex-bento-rank">
            <UsageRankSkeleton variant="card" delayMs={0} />
          </section>
        )}

        <div className="dex-bento-left-body">
          <section className="dex-bento-card dex-bento-stats sk-stats-card">
            <div className="sk-card-head">
              <SkeletonBlock width={76} height={18} />
              <SkeletonBlock width={118} height={26} radius={999} />
            </div>
            <div className="sk-stat-bars">
              {[68, 84, 58, 76, 64, 92].map((pct, i) => (
                <div key={i} className="sk-stat-row">
                  <SkeletonBlock width={34} height={13} />
                  <SkeletonBlock width={32} height={14} />
                  <div className="sk-stat-track">
                    <SkeletonBlock width={`${pct}%`} height={10} radius={999} />
                  </div>
                  <SkeletonBlock width={46} height={14} />
                </div>
              ))}
            </div>
            <div className="sk-pill-row" style={{ marginTop: 14 }}>
              <SkeletonBlock width={92} height={32} radius={10} />
              <SkeletonBlock width={92} height={32} radius={10} />
              <SkeletonBlock width={92} height={32} radius={10} />
            </div>
          </section>

          <section className="dex-bento-card dex-bento-coverage sk-coverage-card">
            <SkeletonBlock width={88} height={16} />
            <div className="sk-pill-row">
              {Array.from({ length: 6 }).map((_, i) => (
                <SkeletonBlock key={i} width={54} height={22} radius={999} />
              ))}
            </div>
            <div className="sk-pill-row">
              {Array.from({ length: 5 }).map((_, i) => (
                <SkeletonBlock key={i} width={54} height={22} radius={999} />
              ))}
            </div>
          </section>
        </div>

        <section className="dex-bento-card dex-bento-moves">
          <div className="dex-side-moves">
            <div className="sk-card-head">
              <SkeletonBlock width={68} height={18} />
              <SkeletonBlock width={82} height={20} radius={999} />
            </div>
            <div className="sk-pill-row" style={{ marginBottom: 10 }}>
              <SkeletonBlock width="100%" height={32} radius={10} />
            </div>
            <SideMovesSkeleton rows={8} delayMs={0} />
          </div>
        </section>
      </div>

      <section className="dex-bento-card dex-bento-evolution">
        <div className="dex-evolution-section">
          <SkeletonBlock width={62} height={16} style={{ marginBottom: 10 }} />
          <EvolutionSkeleton delayMs={0} />
        </div>
      </section>
    </SkeletonShell>
  );
}

/* ── 5. Catalog List Skeletons (Moves / Abilities / Items / Field Effects) ── */
export type CatalogSkeletonVariant = "moves" | "abilities" | "items" | "field-effects";

export function CatalogListSkeleton({
  variant,
  rows = 12,
  delayMs = 80,
}: {
  variant: CatalogSkeletonVariant;
  rows?: number;
  delayMs?: number;
}) {
  const labels: Record<CatalogSkeletonVariant, string> = {
    moves: "正在加载招式列表…",
    abilities: "正在加载特性列表…",
    items: "正在加载道具列表…",
    "field-effects": "正在加载场地效果列表…",
  };

  return (
    <SkeletonShell label={labels[variant]} delayMs={delayMs}>
      <div className="sk-catalog-list">
        {Array.from({ length: rows }).map((_, i) => {
          if (variant === "moves") {
            return (
              <div key={i} className="sk-catalog-row sk-mv-row">
                <SkeletonBlock width={30} height={13} />
                <div className="sk-col-stack">
                  <SkeletonBlock width={86 + (i % 4) * 20} height={15} />
                  <SkeletonBlock width={64 + (i % 3) * 18} height={11} />
                </div>
                <SkeletonBlock width={66} height={22} radius={999} />
                <SkeletonBlock width={58} height={22} radius={999} />
                <SkeletonBlock width={28} height={14} />
                <SkeletonBlock width={28} height={14} />
                <SkeletonBlock width={24} height={14} />
                <SkeletonBlock width={14} height={14} radius={4} />
              </div>
            );
          }
          if (variant === "items") {
            return (
              <div key={i} className="sk-catalog-row sk-it-row">
                <SkeletonBlock width={34} height={34} radius={9} />
                <div className="sk-col-stack">
                  <SkeletonBlock width={84 + (i % 3) * 22} height={15} />
                  <SkeletonBlock width={62 + (i % 3) * 16} height={11} />
                </div>
                <SkeletonBlock width={66} height={22} radius={999} />
                <SkeletonBlock width={`${56 + (i % 4) * 10}%`} height={14} />
                <SkeletonBlock width={14} height={14} radius={4} />
              </div>
            );
          }
          if (variant === "field-effects") {
            return (
              <div key={i} className="sk-catalog-row sk-fe-row">
                <SkeletonBlock width={58} height={22} radius={999} />
                <div className="sk-col-stack">
                  <SkeletonBlock width={76 + (i % 3) * 20} height={15} />
                  <SkeletonBlock width={58 + (i % 2) * 22} height={11} />
                </div>
                <SkeletonBlock width={`${58 + (i % 4) * 9}%`} height={14} />
                <SkeletonBlock width={52} height={20} radius={999} />
                <SkeletonBlock width={14} height={14} radius={4} />
              </div>
            );
          }
          return (
            <div key={i} className="sk-catalog-row sk-ab-row">
              <SkeletonBlock width={30} height={13} />
              <div className="sk-col-stack">
                <SkeletonBlock width={78 + (i % 4) * 18} height={15} />
                <SkeletonBlock width={60 + (i % 3) * 16} height={11} />
              </div>
              <SkeletonBlock width={`${60 + (i % 4) * 9}%`} height={14} />
              <SkeletonBlock width={14} height={14} radius={4} />
            </div>
          );
        })}
      </div>
    </SkeletonShell>
  );
}

/* ── 6. Catalog Row Expanded Detail & Pokemon Grid Skeletons ── */
export function CatalogDetailSkeleton({
  variant = "default",
  delayMs = 80,
}: {
  variant?: "default" | "move";
  delayMs?: number;
}) {
  return (
    <SkeletonShell label="正在加载条目详情…" delayMs={delayMs} className="sk-catalog-detail">
      <div className="sk-pill-row">
        <SkeletonBlock width={78} height={22} radius={999} />
        <SkeletonBlock width={94} height={22} radius={999} />
        <SkeletonBlock width={64} height={22} radius={999} />
      </div>
      {variant === "move" && (
        <div className="sk-move-detail-stats">
          {Array.from({ length: 5 }).map((_, i) => (
            <div key={i} className="sk-move-detail-stat">
              <SkeletonBlock width={34} height={11} />
              <SkeletonBlock width={52} height={20} radius={6} />
            </div>
          ))}
        </div>
      )}
      <div className="sk-text-lines">
        <SkeletonBlock width={68} height={12} />
        <SkeletonBlock width="94%" height={14} />
        <SkeletonBlock width="78%" height={14} />
      </div>
    </SkeletonShell>
  );
}

export function PokemonGridSkeleton({ count = 10, delayMs = 80 }: { count?: number; delayMs?: number }) {
  return (
    <SkeletonShell label="正在加载宝可梦列表…" delayMs={delayMs}>
      <div className="shared-pokemon-grid">
        {Array.from({ length: count }).map((_, i) => (
          <div key={i} className="shared-pokemon-card sk-pokemon-card">
            <SkeletonBlock width={48} height={48} radius={12} />
            <SkeletonBlock width={38} height={11} />
            <SkeletonBlock width={54 + (i % 3) * 10} height={13} />
            <div className="sk-pill-row">
              <SkeletonBlock width={16} height={16} circle />
              {i % 2 === 0 && <SkeletonBlock width={16} height={16} circle />}
            </div>
          </div>
        ))}
      </div>
    </SkeletonShell>
  );
}

/* ── 7. Compact List / Picker / Dropdown Skeletons ── */
export function CompactListSkeleton({
  variant = "simple",
  rows = 7,
  delayMs = 80,
}: {
  variant?: "simple" | "picker-table" | "moves-dropdown";
  rows?: number;
  delayMs?: number;
}) {
  if (variant === "picker-table") {
    return (
      <SkeletonShell label="正在加载宝可梦选项…" delayMs={delayMs} className="sk-picker-rows">
        {Array.from({ length: rows }).map((_, i) => (
          <div key={i} className="sk-picker-row">
            <SkeletonBlock width={34} height={34} radius={8} />
            <div className="sk-col-stack" style={{ flex: "1 1 110px" }}>
              <SkeletonBlock width={72 + (i % 3) * 16} height={14} />
              <SkeletonBlock width={54} height={11} />
            </div>
            <div className="sk-pill-row">
              <SkeletonBlock width={40} height={18} radius={999} />
              <SkeletonBlock width={40} height={18} radius={999} />
            </div>
            <div className="sk-picker-stats">
              {Array.from({ length: 7 }).map((__, s) => (
                <SkeletonBlock key={s} width={24} height={13} />
              ))}
            </div>
          </div>
        ))}
      </SkeletonShell>
    );
  }

  if (variant === "moves-dropdown") {
    return (
      <SkeletonShell label="正在加载招式选项…" delayMs={delayMs} className="sk-dropdown-rows">
        {Array.from({ length: rows }).map((_, i) => (
          <div key={i} className="sk-dropdown-row">
            <SkeletonBlock width={18} height={18} circle />
            <SkeletonBlock width={76 + (i % 3) * 18} height={13} />
            <SkeletonBlock width={46} height={13} style={{ marginLeft: "auto" }} />
          </div>
        ))}
      </SkeletonShell>
    );
  }

  return (
    <SkeletonShell label="正在加载宝可梦列表…" delayMs={delayMs} className="sk-simple-rows">
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="sk-simple-row">
          <SkeletonBlock width={32} height={32} radius={8} />
          <div className="sk-col-stack" style={{ flex: 1 }}>
            <SkeletonBlock width={74 + (i % 3) * 16} height={13} />
            <SkeletonBlock width={48 + (i % 2) * 18} height={10} />
          </div>
          <div className="sk-pill-row">
            <SkeletonBlock width={20} height={20} circle />
            {i % 2 === 0 && <SkeletonBlock width={20} height={20} circle />}
          </div>
        </div>
      ))}
    </SkeletonShell>
  );
}

/* ── 8. Route-Level Suspense Skeleton (App.jsx) ── */
export function PageRouteSkeleton({ route = "pokedex", delayMs = 100 }: { route?: string; delayMs?: number }) {
  if (route === "teams") {
    return (
      <SkeletonShell label="正在加载队伍工作台…" delayMs={delayMs} className="sk-route-teams">
        <div className="panel sk-teams-sidebar">
          <SkeletonBlock width={96} height={18} />
          <SkeletonBlock width="100%" height={36} radius={10} />
          {Array.from({ length: 4 }).map((_, i) => (
            <SkeletonBlock key={i} width="100%" height={56} radius={12} />
          ))}
        </div>
        <div className="panel sk-teams-main">
          <div className="sk-card-head">
            <SkeletonBlock width={160} height={24} />
            <div className="sk-pill-row">
              <SkeletonBlock width={86} height={32} radius={10} />
              <SkeletonBlock width={86} height={32} radius={10} />
            </div>
          </div>
          <div className="sk-pill-row">
            {Array.from({ length: 4 }).map((_, i) => (
              <SkeletonBlock key={i} width={96} height={28} radius={999} />
            ))}
          </div>
          <div className="sk-teams-slots">
            {Array.from({ length: 6 }).map((_, i) => (
              <div key={i} className="sk-team-slot-card">
                <div className="sk-pill-row">
                  <SkeletonBlock width={48} height={48} radius={12} />
                  <div className="sk-col-stack" style={{ flex: 1 }}>
                    <SkeletonBlock width={88} height={15} />
                    <SkeletonBlock width={64} height={12} />
                  </div>
                </div>
                <div className="sk-team-slot-moves">
                  {Array.from({ length: 4 }).map((__, m) => (
                    <SkeletonBlock key={m} width="100%" height={24} radius={8} />
                  ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      </SkeletonShell>
    );
  }

  if (route === "damage") {
    return (
      <SkeletonShell label="正在加载伤害计算器…" delayMs={delayMs} className="sk-route-damage">
        <div className="panel sk-damage-topbar">
          <SkeletonBlock width={132} height={22} />
          <div className="sk-pill-row">
            <SkeletonBlock width={90} height={30} radius={999} />
            <SkeletonBlock width={90} height={30} radius={999} />
            <SkeletonBlock width={72} height={30} radius={999} />
          </div>
        </div>
        <div className="sk-damage-cols">
          <div className="panel sk-damage-col">
            <SkeletonBlock width={96} height={18} />
            <SkeletonBlock width="100%" height={34} radius={10} />
            <CompactListSkeleton variant="simple" rows={6} delayMs={0} />
          </div>
          <div className="panel sk-damage-col">
            <SkeletonBlock width={112} height={18} />
            <SkeletonBlock width="100%" height={116} radius={14} />
            <SkeletonBlock width="100%" height={148} radius={14} />
          </div>
          <div className="panel sk-damage-col">
            <SkeletonBlock width={96} height={18} />
            <SkeletonBlock width="100%" height={34} radius={10} />
            <CompactListSkeleton variant="simple" rows={6} delayMs={0} />
          </div>
        </div>
      </SkeletonShell>
    );
  }

  if (route === "moves" || route === "abilities" || route === "items" || route === "field-effects") {
    return (
      <SkeletonShell label="正在加载资料库页面…" delayMs={delayMs} className="sk-route-catalog">
        <div className="catalog-hero sk-catalog-hero">
          <div className="sk-card-head">
            <div className="sk-pill-row">
              <SkeletonBlock width={104} height={24} />
              <SkeletonBlock width={62} height={22} radius={999} />
            </div>
            <SkeletonBlock width={220} height={14} />
          </div>
          <div className="sk-pill-row">
            <SkeletonBlock width={260} height={36} radius={999} />
            <SkeletonBlock width={104} height={34} radius={999} />
            <SkeletonBlock width={104} height={34} radius={999} />
          </div>
        </div>
        <CatalogListSkeleton variant={route} rows={10} delayMs={0} />
      </SkeletonShell>
    );
  }

  return (
    <SkeletonShell label="正在加载图鉴页面…" delayMs={delayMs} className="sk-route-pokedex">
      <div className="panel sk-dex-toolbar">
        <div className="sk-pill-row" style={{ flexWrap: "wrap" }}>
          <SkeletonBlock width={240} height={36} radius={999} />
          <SkeletonBlock width={118} height={34} radius={999} />
          <SkeletonBlock width={118} height={34} radius={999} />
          <SkeletonBlock width={96} height={34} radius={999} />
        </div>
      </div>
      <PokedexListSkeleton viewMode="card" count={18} delayMs={0} />
    </SkeletonShell>
  );
}
