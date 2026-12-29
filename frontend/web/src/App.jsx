import { useState, useEffect, useCallback, useMemo, useRef, useTransition, lazy, Suspense } from "react";
import { ToastProvider } from "./components/Toast.jsx";
import { PageRouteSkeleton } from "./components/Skeleton.tsx";
import TypeChartDropdown from "./components/TypeChartDropdown.tsx";
import BoxHost from "./components/box/BoxHost.tsx";
import { BoxWorkspaceProvider } from "./contexts/BoxWorkspaceContext.tsx";
import HamburgerButton from "./components/layout/HamburgerButton.tsx";
import SideDrawer from "./components/layout/SideDrawer.tsx";
import { useIsNarrow } from "./hooks/useIsNarrow.ts";
import { useDelayedLoading } from "./hooks/useDelayedLoading.ts";
import {
  applyRouteSeoMeta,
  getCurrentLocationState,
  handleSpaLinkClick,
  migrateLegacyUrl,
  subscribeRouteChange,
} from "./utils/router.ts";

const PAGE_LOADERS = {
  pokedex: () => import("./pages/PokedexPage.tsx"),
  items: () => import("./pages/ItemsPage.jsx"),
  moves: () => import("./pages/MovesPage.jsx"),
  abilities: () => import("./pages/AbilitiesPage.jsx"),
  teams: () => import("./pages/TeamsPage.jsx"),
  damage: () => import("./pages/DamagePage.tsx"),
  "field-effects": () => import("./pages/FieldEffectsPage.jsx"),
};

const prefetchedRoutes = new Set();
function prefetchRoute(routeKey) {
  if (!routeKey || prefetchedRoutes.has(routeKey)) return;
  const loader = PAGE_LOADERS[routeKey];
  if (!loader) return;
  prefetchedRoutes.add(routeKey);
  loader().catch(() => {
    prefetchedRoutes.delete(routeKey);
  });
}

const PokedexPage = lazy(PAGE_LOADERS.pokedex);
const ItemsPage = lazy(PAGE_LOADERS.items);
const MovesPage = lazy(PAGE_LOADERS.moves);
const AbilitiesPage = lazy(PAGE_LOADERS.abilities);
const TeamsPage = lazy(PAGE_LOADERS.teams);
const DamagePage = lazy(PAGE_LOADERS.damage);
const FieldEffectsPage = lazy(PAGE_LOADERS["field-effects"]);

/* "资料库" 下拉子项 */
const DATABASE_ITEMS = [
  { key: "pokedex", label: "图鉴", path: "/pokedex", icon: "📖" },
  { key: "moves", label: "招式", path: "/moves", icon: "⚔️" },
  { key: "abilities", label: "特性", path: "/abilities", icon: "✨" },
  { key: "items", label: "道具", path: "/items", icon: "🎒" },
  { key: "field-effects", label: "场地", path: "/field-effects", icon: "🌊" },
];
const DATABASE_KEYS = new Set(DATABASE_ITEMS.map((i) => i.key));

const NAV_ITEMS = [
  { key: "database", label: "资料库", children: DATABASE_ITEMS, icon: "book" },
  { key: "teams", label: "队伍", path: "/teams", icon: "users" },
  { key: "damage", label: "对战", path: "/damage", icon: "swords" },
];

/* Nav icon SVGs (inline, lightweight) */
const NAV_ICONS = {
  book: (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20" /><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z" />
    </svg>
  ),
  users: (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" /><circle cx="9" cy="7" r="4" /><path d="M23 21v-2a4 4 0 0 0-3-3.87" /><path d="M16 3.13a4 4 0 0 1 0 7.75" />
    </svg>
  ),
  swords: (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <polyline points="14.5 17.5 3 6 3 3 6 3 17.5 14.5" /><line x1="13" y1="19" x2="19" y2="13" /><line x1="16" y1="16" x2="20" y2="20" /><line x1="19" y1="21" x2="21" y2="19" /><polyline points="14.5 6.5 18 3 21 3 21 6 17.5 9.5" /><line x1="5" y1="14" x2="9" y2="18" /><line x1="7" y1="17" x2="4" y2="20" /><line x1="3" y1="19" x2="5" y2="21" />
    </svg>
  ),
  chart: (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="3" y="3" width="7" height="7" /><rect x="14" y="3" width="7" height="7" /><rect x="14" y="14" width="7" height="7" /><rect x="3" y="14" width="7" height="7" />
    </svg>
  ),
};

const PAGE_LABELS = {
  pokedex: "图鉴",
  moves: "招式",
  abilities: "特性",
  items: "道具",
  "field-effects": "场地",
  teams: "队伍",
  damage: "对战",
};

export default function App() {
  const [locationState, setLocationState] = useState(getCurrentLocationState);
  const [activeNavRoute, setActiveNavRoute] = useState(() => locationState.route);
  const [isRoutePending, startRouteTransition] = useTransition();
  const showRouteProgress = useDelayedLoading(isRoutePending, 120);
  const route = locationState.route;
  const initialPokemonIdRef = useRef(locationState.pokemonTarget.id);
  const initialPokemonFormIdRef = useRef(locationState.pokemonTarget.formId);

  const [navMenuOpen, setNavMenuOpen] = useState(false);
  const [dbMenuOpen, setDbMenuOpen] = useState(false);
  const dbDropdownRef = useRef(null);
  const dbTriggerRef = useRef(null);

  // ── Type Chart hover preview + click-to-pin drawer state ──
  const [typeChartHovered, setTypeChartHovered] = useState(false);
  const [typeChartPinned, setTypeChartPinned] = useState(() => locationState.legacyTypeChart);
  const [typeChartTop, setTypeChartTop] = useState(74);
  const typeChartLeaveTimerRef = useRef(null);
  const navRef = useRef(null);

  const isNarrow = useIsNarrow();
  const siteIconUrl = `${import.meta.env.BASE_URL}assets/site-icon.png`;

  const updateTypeChartTop = useCallback(() => {
    const rect = navRef.current?.getBoundingClientRect();
    if (rect) {
      setTypeChartTop(Math.round(rect.bottom + 8));
    }
  }, []);

  const clearTypeChartTimer = useCallback(() => {
    if (typeChartLeaveTimerRef.current !== null) {
      window.clearTimeout(typeChartLeaveTimerRef.current);
      typeChartLeaveTimerRef.current = null;
    }
  }, []);

  const handleTypeChartEnter = useCallback(() => {
    if (isNarrow) return;
    clearTypeChartTimer();
    updateTypeChartTop();
    setTypeChartHovered(true);
  }, [isNarrow, clearTypeChartTimer, updateTypeChartTop]);

  const handleTypeChartLeave = useCallback(() => {
    if (isNarrow) return;
    clearTypeChartTimer();
    typeChartLeaveTimerRef.current = window.setTimeout(() => {
      typeChartLeaveTimerRef.current = null;
      setTypeChartHovered(false);
    }, 160);
  }, [isNarrow, clearTypeChartTimer]);

  const handleTypeChartTogglePin = useCallback(() => {
    clearTypeChartTimer();
    updateTypeChartTop();
    setTypeChartPinned((prev) => {
      if (prev) {
        setTypeChartHovered(false);
        return false;
      }
      return true;
    });
  }, [clearTypeChartTimer, updateTypeChartTop]);

  const handleTypeChartClose = useCallback(() => {
    clearTypeChartTimer();
    setTypeChartPinned(false);
    setTypeChartHovered(false);
  }, [clearTypeChartTimer]);

  useEffect(() => () => clearTypeChartTimer(), [clearTypeChartTimer]);

  useEffect(() => {
    const { legacyTypeChart } = migrateLegacyUrl();
    if (legacyTypeChart) {
      updateTypeChartTop();
      setTypeChartPinned(true);
    }
    const next = getCurrentLocationState();
    initialPokemonIdRef.current = next.pokemonTarget.id;
    initialPokemonFormIdRef.current = next.pokemonTarget.formId;
    setActiveNavRoute(next.route);
    setLocationState(next);
  }, [updateTypeChartTop]);

  useEffect(() => {
    const onRouteChange = () => {
      const { legacyTypeChart } = migrateLegacyUrl();
      if (legacyTypeChart) {
        updateTypeChartTop();
        setTypeChartPinned(true);
      }
      const next = getCurrentLocationState();
      initialPokemonIdRef.current = next.pokemonTarget.id;
      initialPokemonFormIdRef.current = next.pokemonTarget.formId;
      // Highlight target nav item immediately while keeping the current page visible during lazy chunk load.
      setActiveNavRoute(next.route);
      startRouteTransition(() => {
        setLocationState(next);
      });
    };
    return subscribeRouteChange(onRouteChange);
  }, [updateTypeChartTop, startRouteTransition]);

  useEffect(() => {
    applyRouteSeoMeta(locationState.route, {
      isRoot: locationState.isRoot,
      isUnknownPath: locationState.isUnknownPath,
    });
  }, [locationState.route, locationState.isRoot, locationState.isUnknownPath]);

  useEffect(() => {
    setNavMenuOpen(false);
    setDbMenuOpen(false);
  }, [route]);

  useEffect(() => {
    if (!dbMenuOpen) return;
    const handlePointerDown = (e) => {
      if (dbDropdownRef.current && !dbDropdownRef.current.contains(e.target)) {
        setDbMenuOpen(false);
      }
    };
    const handleKeyDown = (e) => {
      if (e.key === "Escape") {
        setDbMenuOpen(false);
        dbTriggerRef.current?.focus();
      }
    };
    document.addEventListener("pointerdown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("pointerdown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [dbMenuOpen]);

  const consumeInitialPokemonId = useCallback(() => {
    initialPokemonIdRef.current = null;
    initialPokemonFormIdRef.current = null;
  }, []);

  const typeChartOpen = typeChartPinned || (!isNarrow && typeChartHovered);

  const pageElement = useMemo(() => {
    const pokemonId = initialPokemonIdRef.current;
    const pokemonFormId = initialPokemonFormIdRef.current;
    switch (route) {
      case "pokedex":
        return (
          <PokedexPage
            initialPokemonId={pokemonId}
            initialFormId={pokemonFormId}
            onInitialPokemonConsumed={consumeInitialPokemonId}
          />
        );
      case "items":
        return <ItemsPage />;
      case "moves":
        return <MovesPage />;
      case "abilities":
        return <AbilitiesPage />;
      case "teams":
        return <TeamsPage />;
      case "damage":
        return <DamagePage />;
      case "field-effects":
        return <FieldEffectsPage />;
      default:
        return (
          <PokedexPage
            initialPokemonId={pokemonId}
            initialFormId={pokemonFormId}
            onInitialPokemonConsumed={consumeInitialPokemonId}
          />
        );
    }
    // initialPokemonId is intentionally read from ref to avoid recreating the page when consumed.
  }, [route, consumeInitialPokemonId]);

  return (
    <ToastProvider>
    <BoxWorkspaceProvider route={route}>
    <div className="app-shell" onClick={handleSpaLinkClick}>
      {showRouteProgress && (
        <div className="top-nav-progress" aria-hidden="true">
          <div className="top-nav-progress-bar" />
        </div>
      )}
      <nav className="top-nav" ref={navRef}>
        {isNarrow && (
          <HamburgerButton
            onClick={() => setNavMenuOpen(true)}
            expanded={navMenuOpen}
            label="打开导航菜单"
          />
        )}

        <a
          className="top-nav-brand"
          href="/pokedex"
          onMouseEnter={() => prefetchRoute("pokedex")}
          onFocus={() => prefetchRoute("pokedex")}
        >
          <img className="top-nav-logo-img" src={siteIconUrl} alt="PokeChampDex" />
          <span className="top-nav-title">PokeChampDex</span>
        </a>

        {isNarrow && <span className="top-nav-page-label">{PAGE_LABELS[activeNavRoute] || "图鉴"}</span>}

        {/* 左侧主导航功能区 */}
        <div className="top-nav-links">
          {NAV_ITEMS.map((item) => {
            if (item.children) {
              const isActive = DATABASE_KEYS.has(activeNavRoute);
              return (
                <div
                  key={item.key}
                  ref={dbDropdownRef}
                  className={`top-nav-dropdown-wrap${dbMenuOpen ? " is-open" : ""}`}
                >
                  <button
                    ref={dbTriggerRef}
                    type="button"
                    className={`top-nav-link top-nav-dropdown-trigger${isActive ? " top-nav-link-active" : ""}`}
                    aria-haspopup="menu"
                    aria-expanded={dbMenuOpen}
                    aria-controls="top-nav-database-menu"
                    onClick={() => setDbMenuOpen((prev) => !prev)}
                  >
                    {item.icon && NAV_ICONS[item.icon]}
                    {item.label}
                    <svg className="top-nav-dropdown-arrow" width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                      <path d="M2.5 4 L5 6.5 L7.5 4" />
                    </svg>
                  </button>
                  <div id="top-nav-database-menu" className="top-nav-dropdown-menu" role="menu">
                    {item.children.map((child) => (
                      <a
                        key={child.key}
                        href={child.path}
                        role="menuitem"
                        className={`top-nav-dropdown-item${activeNavRoute === child.key ? " top-nav-dropdown-item-active" : ""}`}
                        onMouseEnter={() => prefetchRoute(child.key)}
                        onFocus={() => prefetchRoute(child.key)}
                        onClick={() => setDbMenuOpen(false)}
                      >
                        <span className="top-nav-dropdown-item-icon">{child.icon}</span>
                        {child.label}
                      </a>
                    ))}
                  </div>
                </div>
              );
            }
            return (
              <a
                key={item.key}
                href={item.path}
                className={`top-nav-link${activeNavRoute === item.key ? " top-nav-link-active" : ""}`}
                onMouseEnter={() => prefetchRoute(item.key)}
                onFocus={() => prefetchRoute(item.key)}
              >
                {item.icon && NAV_ICONS[item.icon]}
                {item.label}
              </a>
            );
          })}

          {/* 克制表：悬停下拉抽屉预览，点击固定 */}
          <button
            type="button"
            className={`top-nav-link top-nav-typechart-trigger${typeChartPinned ? " is-pinned" : ""}${typeChartOpen ? " is-open" : ""}`}
            aria-expanded={typeChartOpen}
            aria-pressed={typeChartPinned}
            onMouseEnter={handleTypeChartEnter}
            onMouseLeave={handleTypeChartLeave}
            onClick={handleTypeChartTogglePin}
            title={typeChartPinned ? "已固定属性克制表（点击取消固定）" : "悬停查看克制表，点击固定"}
          >
            {NAV_ICONS.chart}
            <span>克制表</span>
            {typeChartPinned && (
              <svg className="top-nav-pin-icon" width="12" height="12" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                <path d="M16 3a1 1 0 0 1 .7 1.7L15 6.4V11l2.7 2.7a1 1 0 0 1-.7 1.7H13v5a1 1 0 1 1-2 0v-5H7a1 1 0 0 1-.7-1.7L9 11V6.4L7.3 4.7A1 1 0 0 1 8 3h8z" />
              </svg>
            )}
          </button>
        </div>

        {/* 右侧工具区（保留 GitHub 与后续主题/语言等全局功能按钮位） */}
        <div className="top-nav-utilities">
          {isNarrow && (
            <button
              type="button"
              className={`top-nav-utility-btn${typeChartOpen ? " is-active" : ""}`}
              onClick={handleTypeChartTogglePin}
              title="属性克制表"
              aria-label="打开属性克制表"
              aria-expanded={typeChartOpen}
            >
              {NAV_ICONS.chart}
            </button>
          )}
          <a
            className="top-nav-github"
            href="https://github.com/FakedPlains/pokemon-localdex"
            target="_blank"
            rel="noopener noreferrer"
            title="GitHub"
            aria-label="GitHub 仓库"
          >
            <svg width="19" height="19" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
              <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0016 8c0-4.42-3.58-8-8-8z" />
            </svg>
          </a>
        </div>
      </nav>

      {/* 属性克制表下拉抽屉 */}
      <TypeChartDropdown
        open={typeChartOpen}
        pinned={typeChartPinned}
        isNarrow={isNarrow}
        topOffset={typeChartTop}
        onMouseEnter={handleTypeChartEnter}
        onMouseLeave={handleTypeChartLeave}
        onTogglePin={handleTypeChartTogglePin}
        onClose={handleTypeChartClose}
      />

      <SideDrawer
        open={isNarrow && navMenuOpen}
        onClose={() => setNavMenuOpen(false)}
        side="left"
        title="导航"
        width="min(320px, 86vw)"
      >
        <div className="mobile-nav-section">
          <div className="mobile-nav-section-title">资料库</div>
          {DATABASE_ITEMS.map((item) => (
            <a
              key={item.key}
              href={item.path}
              className={`mobile-nav-link${activeNavRoute === item.key ? " mobile-nav-link-active" : ""}`}
              onMouseEnter={() => prefetchRoute(item.key)}
              onFocus={() => prefetchRoute(item.key)}
              onTouchStart={() => prefetchRoute(item.key)}
              onClick={() => setNavMenuOpen(false)}
            >
              <span>{item.icon}</span>
              {item.label}
            </a>
          ))}
        </div>
        <div className="mobile-nav-section">
          <div className="mobile-nav-section-title">工具</div>
          {NAV_ITEMS.filter((item) => !item.children).map((item) => (
            <a
              key={item.key}
              href={item.path}
              className={`mobile-nav-link${activeNavRoute === item.key ? " mobile-nav-link-active" : ""}`}
              onMouseEnter={() => prefetchRoute(item.key)}
              onFocus={() => prefetchRoute(item.key)}
              onTouchStart={() => prefetchRoute(item.key)}
              onClick={() => setNavMenuOpen(false)}
            >
              {item.label}
            </a>
          ))}
          <button
            type="button"
            className={`mobile-nav-link mobile-nav-action-btn${typeChartPinned ? " mobile-nav-link-active" : ""}`}
            onClick={() => {
              setNavMenuOpen(false);
              updateTypeChartTop();
              setTypeChartPinned(true);
            }}
          >
            克制表
          </button>
        </div>
        <a
          className="mobile-nav-link"
          href="https://github.com/FakedPlains/pokemon-localdex"
          target="_blank"
          rel="noopener noreferrer"
        >
          GitHub
        </a>
      </SideDrawer>

      <main className="main-panel">
        <Suspense fallback={<PageRouteSkeleton route={activeNavRoute} />}>
          <div key={route} className="route-stage">
            {pageElement}
          </div>
        </Suspense>
      </main>
      <BoxHost />
    </div>
    </BoxWorkspaceProvider>
    </ToastProvider>
  );
}
