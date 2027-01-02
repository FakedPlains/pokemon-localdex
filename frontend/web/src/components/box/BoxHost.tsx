import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import { useBoxStore, type BoxConfigItem } from "../../hooks/useBoxStore";
import { useCanDockBox } from "../../hooks/useIsNarrow";
import { useBoxWorkspace } from "../../contexts/BoxWorkspaceContext";
import { createTeamMemberSnapshot, getBox, saveTeam } from "../../utils/teamStorage.js";
import { BOX_CHANGED_EVENT } from "../../utils/boxFly.ts";
import { useToast } from "../Toast.jsx";
import BoxFab from "./BoxFab";
import BoxFlyLayer from "./BoxFlyLayer";

// Lazy-load heavy box surfaces so cold homepage loads only pay for the lightweight FAB & fly layer.
const BoxDrawer = lazy(() => import("./BoxDrawer"));
const BoxManagerModal = lazy(() => import("./BoxManagerModal"));
const MemberEditorDrawer = lazy(() => import("../teams/MemberEditorDrawer"));
const TeamPickerModal = lazy(() => import("../pokedex/TeamPickerModal.jsx"));

export default function BoxHost() {
  const toast = useToast();
  const canDockBox = useCanDockBox();
  const {
    route,
    drawerOpen,
    pickSlot,
    resistTypeFilter,
    managerOpen,
    editorTarget,
    teamBridge,
    toggleBoxDrawer,
    closeBoxDrawer,
    setPickSlot,
    setResistTypeFilter,
    openBoxManager,
    closeBoxManager,
    openBoxEditor,
    closeEditor,
  } = useBoxWorkspace();
  // Defer box entity hydration until a box surface is actually opened so cold-start
  // homepage loads do not fire an upfront POST /api/resolve-names behind the FAB badge.
  const { box, count, loading } = useBoxStore({ enabled: drawerOpen || managerOpen });

  const [bouncing, setBouncing] = useState(false);
  const [highlightId, setHighlightId] = useState<string | null>(null);
  const [pickingTeamFor, setPickingTeamFor] = useState<BoxConfigItem | null>(null);
  // One-way mount latches: keep heavy drawers unmounted until first open, then keep
  // mounted afterward so AnimatePresence exit transitions finish cleanly.
  const [drawerMounted, setDrawerMounted] = useState(drawerOpen);
  const [managerMounted, setManagerMounted] = useState(managerOpen);
  const [editorMounted, setEditorMounted] = useState(() => Boolean(editorTarget));

  useEffect(() => {
    if (drawerOpen) setDrawerMounted(true);
  }, [drawerOpen]);

  useEffect(() => {
    if (managerOpen) setManagerMounted(true);
  }, [managerOpen]);

  useEffect(() => {
    if (editorTarget) setEditorMounted(true);
  }, [editorTarget]);

  const handleFlyArrive = useCallback((toSelector: string) => {
    if (toSelector === ".box-fab") {
      setBouncing(true);
      window.setTimeout(() => setBouncing(false), 420);
      return;
    }
    const el = document.querySelector(toSelector);
    if (el) {
      el.classList.remove("team-slot-arrive-pulse");
      // 强制回流以重播动画
      void (el as HTMLElement).offsetWidth;
      el.classList.add("team-slot-arrive-pulse");
      window.setTimeout(() => el.classList.remove("team-slot-arrive-pulse"), 650);
    }
  }, []);

  useEffect(() => {
    const onChanged = () => {
      const boxList = getBox();
      const latest = boxList[boxList.length - 1];
      if (latest?.configId) setHighlightId(String(latest.configId));
    };
    window.addEventListener(BOX_CHANGED_EVENT, onChanged);
    return () => window.removeEventListener(BOX_CHANGED_EVENT, onChanged);
  }, []);

  useEffect(() => {
    if (!highlightId) return;
    const timer = window.setTimeout(() => setHighlightId(null), 1800);
    return () => window.clearTimeout(timer);
  }, [highlightId]);

  // 路由切离队伍页时自动收起停靠态抽屉，避免遮挡其他页面
  useEffect(() => {
    if (route !== "teams" && drawerOpen) {
      closeBoxDrawer();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [route]);

  const handlePickTeamConfirm = useCallback((team: { teamId: string; name?: string; members?: Array<{ pokemonId?: string | number }> }) => {
    if (!pickingTeamFor) return;
    const members = [...(team.members || [])];
    if (members.length >= 6) {
      toast.error("该队伍已有 6 只宝可梦，无法继续添加。");
      return;
    }
    if (members.some((m) => String(m.pokemonId) === String(pickingTeamFor.pokemonId))) {
      toast.error(`「${team.name || "该队伍"}」中已存在「${pickingTeamFor.nameZh || pickingTeamFor.pokemonId}」。`);
      return;
    }
    const snapshot = createTeamMemberSnapshot(pickingTeamFor, members.length + 1);
    if (!snapshot) return;
    saveTeam({ ...team, members: [...members, snapshot] });
    setPickingTeamFor(null);
    toast.success(`已将「${pickingTeamFor.configName || pickingTeamFor.nameZh}」加入「${team.name || "未命名队伍"}」`);
  }, [pickingTeamFor, toast]);

  // 仅在宽屏（≥ 1180px）队伍页启用无遮罩三栏停靠模式；中窄屏自动退回遮罩抽屉避免挤压卡片
  const drawerMode: "overlay" | "docked" = route === "teams" && canDockBox && Boolean(teamBridge)
    ? "docked"
    : "overlay";

  return (
    <>
      <BoxFab count={count} bouncing={bouncing} active={drawerOpen} onClick={toggleBoxDrawer} />
      {drawerMounted && (
        <Suspense fallback={null}>
          <BoxDrawer
            open={drawerOpen}
            mode={drawerMode}
            onClose={closeBoxDrawer}
            box={box}
            loading={loading}
            highlightId={highlightId}
            teamBridge={teamBridge}
            pickSlot={pickSlot}
            onClearPickSlot={() => setPickSlot(null)}
            resistTypeFilter={resistTypeFilter}
            onResistTypeFilterChange={setResistTypeFilter}
            onOpenManager={openBoxManager}
            onNewConfig={() => openBoxEditor(null, true)}
            onEditConfig={(cfg) => openBoxEditor(cfg, false)}
            onPickTeamForConfig={(cfg) => setPickingTeamFor(cfg)}
          />
        </Suspense>
      )}
      {managerMounted && (
        <Suspense fallback={null}>
          <BoxManagerModal
            open={managerOpen}
            onClose={closeBoxManager}
            box={box}
            onNewConfig={() => openBoxEditor(null, true)}
            onEditConfig={(cfg) => openBoxEditor(cfg, false)}
            onAddToTeam={teamBridge ? (cfg) => {
              teamBridge.onAddFromBox(cfg, pickSlot);
            } : (cfg) => setPickingTeamFor(cfg)}
          />
        </Suspense>
      )}
      {editorMounted && (
        <Suspense fallback={null}>
          <MemberEditorDrawer target={editorTarget} onClose={closeEditor} />
        </Suspense>
      )}
      {pickingTeamFor && (
        <Suspense fallback={null}>
          <TeamPickerModal
            onSelect={handlePickTeamConfirm}
            onClose={() => setPickingTeamFor(null)}
          />
        </Suspense>
      )}
      <BoxFlyLayer onArrive={handleFlyArrive} />
    </>
  );
}
