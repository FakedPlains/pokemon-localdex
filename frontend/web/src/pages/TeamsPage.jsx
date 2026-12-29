import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTeamsStore, useBoxStore } from "../hooks/useBoxStore.ts";
import { useIsNarrow, useCanDockBox } from "../hooks/useIsNarrow.ts";
import { useBoxWorkspace } from "../contexts/BoxWorkspaceContext.tsx";
import { useToast } from "../components/Toast.jsx";
import { unifiedApi } from "../utils/api.js";
import { createDraftMember } from "../utils/helpers.js";
import { navigate } from "../utils/router.ts";
import {
  createTeamMemberSnapshot,
  deleteTeam,
  duplicateTeam,
  getBoxConfig,
  resolveTeamMembers,
  saveTeam,
  syncMemberToBox,
} from "../utils/teamStorage.js";
import { flyPokemonToBox, flyPokemonToTarget } from "../utils/boxFly.ts";
import { hydrateConfigSync, useHydratedConfigs } from "../utils/entityHydration.ts";
import {
  buildConfigWithUsagePreset,
  getCachedChampionsSeasons,
  loadChampionsSeasons,
  saveDamageTransfer,
} from "../utils/usagePreset.ts";
import CustomSelect from "../components/CustomSelect.jsx";
import SideDrawer from "../components/layout/SideDrawer.tsx";
import TeamSidebar from "../components/teams/TeamSidebar.tsx";
import TeamHealthBar from "../components/teams/TeamHealthBar.tsx";
import TeamMemberSlot from "../components/teams/TeamMemberSlot.tsx";
import TeamInlineMemberEditor from "../components/teams/TeamInlineMemberEditor.tsx";
import TeamAnalysisPanel from "../components/teams/TeamAnalysisPanel.tsx";
import TeamImportExportModal from "../components/teams/TeamImportExportModal.tsx";

export default function TeamsPage() {
  const toast = useToast();
  const isNarrow = useIsNarrow();
  const canDockBox = useCanDockBox();
  const { teams } = useTeamsStore();
  const { box } = useBoxStore();
  const {
    drawerOpen,
    openBoxDrawer,
    toggleBoxDrawer,
    registerTeamBridge,
  } = useBoxWorkspace();

  const [activeTeamId, setActiveTeamId] = useState(() => teams[0]?.teamId || "");
  const [mobileListOpen, setMobileListOpen] = useState(false);
  const [analysisOpen, setAnalysisOpen] = useState(false);
  const [analysisTab, setAnalysisTab] = useState("defense");
  const [highlightedSlot, setHighlightedSlot] = useState(null);
  const [inlineEditor, setInlineEditor] = useState(null); // { slot, isNew, memberId?, sourceConfigId?, draft }
  const [ioModalOpen, setIoModalOpen] = useState(false);
  const [ioModalMode, setIoModalMode] = useState("import");
  const [ioModalTeamId, setIoModalTeamId] = useState("");

  // Champions 赛季列表与规则（用于健康条实时合规校验与新建成员使用率榜单）
  const [seasons, setSeasons] = useState(() => getCachedChampionsSeasons() || []);
  const [seasonsLoading, setSeasonsLoading] = useState(() => getCachedChampionsSeasons() === null);
  const [quickAddingInlineKey, setQuickAddingInlineKey] = useState(null);
  const [seasonRulesCache, setSeasonRulesCache] = useState({});

  useEffect(() => {
    const cached = getCachedChampionsSeasons();
    if (cached !== null) {
      setSeasons(cached);
      setSeasonsLoading(false);
      return;
    }
    let cancelled = false;
    setSeasonsLoading(true);
    loadChampionsSeasons()
      .then((list) => {
        if (!cancelled) {
          setSeasons(list);
          setSeasonsLoading(false);
        }
      })
      .catch(() => {
        if (!cancelled) setSeasonsLoading(false);
      });
    return () => { cancelled = true; };
  }, []);

  // 自动保持 activeTeamId 有效
  useEffect(() => {
    if (teams.length === 0) {
      if (activeTeamId) setActiveTeamId("");
      return;
    }
    if (!activeTeamId || !teams.some((t) => t.teamId === activeTeamId)) {
      setActiveTeamId(teams[0].teamId);
    }
  }, [teams, activeTeamId]);

  // 汇总全部队伍成员做单次批量水合（覆盖左侧栏缩略图 + 当前队伍 + 联防分析）
  const allTeamMembersFlat = useMemo(() => {
    const flat = [];
    for (const t of teams) {
      const resolved = resolveTeamMembers(t);
      for (const m of resolved) {
        flat.push({ ...m, __teamId: t.teamId });
      }
    }
    return flat;
  }, [teams]);

  const { items: allHydratedMembers } = useHydratedConfigs(allTeamMembersFlat);

  const hydratedMembersByTeam = useMemo(() => {
    const map = new Map();
    for (const m of allHydratedMembers) {
      const tid = m.__teamId;
      if (!tid) continue;
      const arr = map.get(tid) || [];
      arr.push(m);
      map.set(tid, arr);
    }
    return map;
  }, [allHydratedMembers]);

  const activeTeam = useMemo(
    () => teams.find((t) => t.teamId === activeTeamId) || null,
    [teams, activeTeamId],
  );

  const activeMembers = useMemo(
    () => (activeTeam ? (hydratedMembersByTeam.get(activeTeam.teamId) || []) : []),
    [activeTeam, hydratedMembersByTeam],
  );

  const activeSeasonId = activeTeam?.seasonId ? String(activeTeam.seasonId) : "";

  useEffect(() => {
    if (!activeSeasonId || seasonRulesCache[activeSeasonId]) return;
    let cancelled = false;
    unifiedApi(`/champions/seasons/${activeSeasonId}/rules`)
      .then((r) => {
        if (!cancelled && r?.data) {
          setSeasonRulesCache((prev) => ({ ...prev, [activeSeasonId]: r.data }));
        }
      })
      .catch(() => {});
    return () => { cancelled = true; };
  }, [activeSeasonId, seasonRulesCache]);

  const activeSeasonRules = activeSeasonId ? (seasonRulesCache[activeSeasonId] || null) : null;

  // 固定 6 槽视图（按 slot 1..6 映射）
  const sixSlots = useMemo(() => {
    const arr = [null, null, null, null, null, null];
    for (let i = 0; i < activeMembers.length && i < 6; i++) {
      const m = activeMembers[i];
      const idx = Math.max(0, Math.min(5, (Number(m.slot) || (i + 1)) - 1));
      if (!arr[idx]) {
        arr[idx] = m;
      } else {
        const firstEmpty = arr.findIndex((x) => !x);
        if (firstEmpty >= 0) arr[firstEmpty] = m;
      }
    }
    return arr;
  }, [activeMembers]);

  // 切换队伍时关闭当前内联编辑器
  useEffect(() => {
    setInlineEditor(null);
  }, [activeTeamId]);

  const seasonSelectOptions = useMemo(
    () => [
      { value: "", label: "通用排位规则" },
      ...seasons.map((s) => ({
        value: String(s.id),
        label: `${s.seasonCode} · ${s.regulationCode}`,
      })),
    ],
    [seasons],
  );

  // 内联编辑草稿时实时合并到健康条预览成员中，选人/配招即见联防变化
  const healthBarMembers = useMemo(() => {
    if (!inlineEditor?.draft?.pokemonId) return activeMembers;
    const previewDraft = hydrateConfigSync(inlineEditor.draft);
    const nextSlots = [...sixSlots];
    const idx = Math.max(0, Math.min(5, inlineEditor.slot - 1));
    nextSlots[idx] = { ...previewDraft, slot: inlineEditor.slot };
    return nextSlots.filter(Boolean);
  }, [activeMembers, inlineEditor, sixSlots]);

  // 队伍名称本地输入态（失焦或节流写入，避免频繁重渲染）
  const [nameInput, setNameInput] = useState("");
  const lastTeamIdRef = useRef("");
  useEffect(() => {
    if (activeTeam?.teamId !== lastTeamIdRef.current) {
      lastTeamIdRef.current = activeTeam?.teamId || "";
      setNameInput(activeTeam?.name || "");
    } else if (activeTeam && activeTeam.name !== nameInput && document.activeElement?.getAttribute("data-team-name-input") !== "1") {
      setNameInput(activeTeam.name || "");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeTeam?.teamId, activeTeam?.name]);

  const persistTeamPatch = useCallback((team, patch) => {
    if (!team) return null;
    return saveTeam({ ...team, ...patch });
  }, []);

  const flashSlot = useCallback((slot) => {
    setHighlightedSlot(slot);
    window.setTimeout(() => setHighlightedSlot((prev) => (prev === slot ? null : prev)), 1200);
  }, []);

  // ── 队伍级操作 ──
  const handleCreateTeam = useCallback(() => {
    const idx = teams.length + 1;
    const created = saveTeam({
      teamId: "",
      name: `新队伍 ${idx}`,
      format: "doubles",
      members: [],
    });
    setActiveTeamId(created.teamId);
    setMobileListOpen(false);
    toast.success(`已创建「${created.name}」`);
  }, [teams.length, toast]);

  const handleDuplicateTeam = useCallback((teamId) => {
    const copy = duplicateTeam(teamId);
    if (copy) {
      setActiveTeamId(copy.teamId);
      toast.success(`已复制队伍「${copy.name}」`);
    }
  }, [toast]);

  const handleDeleteTeam = useCallback((teamId) => {
    const target = teams.find((t) => t.teamId === teamId);
    if (!target) return;
    deleteTeam(teamId);
    toast.info(`已删除队伍「${target.name || "未命名队伍"}」`, {
      duration: 5000,
      actionLabel: "撤销",
      onAction: () => {
        const restored = saveTeam(target);
        setActiveTeamId(restored.teamId);
      },
    });
  }, [teams, toast]);

  // ── 成员级操作（即时自动保存 + 策略 1 独立快照）──
  const handleAddFromBox = useCallback((boxConfig, targetSlot = null, sourceEl = null) => {
    if (!activeTeam || !boxConfig?.pokemonId) return false;
    const currentSlots = [...sixSlots];

    let slotIndex = targetSlot ? Math.max(0, Math.min(5, targetSlot - 1)) : currentSlots.findIndex((s) => !s);
    if (slotIndex < 0) {
      toast.error("当前队伍已满 6 只，请先移除成员或选择具体槽位进行替换。");
      return false;
    }

    const replacing = currentSlots[slotIndex];
    const duplicate = currentSlots.find(
      (m, idx) => idx !== slotIndex && m && String(m.pokemonId) === String(boxConfig.pokemonId),
    );
    if (duplicate) {
      toast.error(`队伍中已存在「${boxConfig.nameZh || boxConfig.pokemonId}」，不能重复添加。`);
      return false;
    }

    const snapshot = createTeamMemberSnapshot(boxConfig, slotIndex + 1);
    if (!snapshot) return false;
    currentSlots[slotIndex] = snapshot;

    const nextMembers = currentSlots
      .map((m, idx) => (m ? { ...m, slot: idx + 1 } : null))
      .filter(Boolean);

    persistTeamPatch(activeTeam, { members: nextMembers });

    const finalSlot = nextMembers.findIndex((m) => m.memberId === snapshot.memberId) + 1 || (slotIndex + 1);
    if (sourceEl) {
      flyPokemonToTarget({
        imageUrl: boxConfig.isShiny && boxConfig.shinyImageUrl ? boxConfig.shinyImageUrl : (boxConfig.imageUrl || ""),
        fromEl: sourceEl,
        toSelector: `[data-team-slot="${finalSlot}"]`,
      });
    }
    flashSlot(finalSlot);
    if (replacing) {
      toast.success(`已将位置 #${finalSlot} 替换为「${boxConfig.configName || boxConfig.nameZh}」`);
    }
    return true;
  }, [activeTeam, sixSlots, persistTeamPatch, toast, flashSlot]);

  const handleDropBoxConfig = useCallback((slot, boxConfigId) => {
    const found = box.find((c) => String(c.configId) === String(boxConfigId));
    if (!found) return;
    handleAddFromBox(found, slot, null);
  }, [box, handleAddFromBox]);

  const handleReorderSlots = useCallback((fromSlot, toSlot) => {
    if (!activeTeam || fromSlot === toSlot) return;
    const current = [...sixSlots];
    const fromIdx = fromSlot - 1;
    const toIdx = toSlot - 1;
    if (!current[fromIdx]) return;

    const temp = current[toIdx];
    current[toIdx] = current[fromIdx];
    current[fromIdx] = temp;

    const compactMembers = current
      .map((m) => m)
      .filter(Boolean)
      .map((m, i) => ({ ...m, slot: i + 1 }));

    persistTeamPatch(activeTeam, { members: compactMembers });
    flashSlot(toSlot);
  }, [activeTeam, sixSlots, persistTeamPatch, flashSlot]);

  const handleRemoveMember = useCallback((slot) => {
    if (!activeTeam) return;
    const prevMembers = resolveTeamMembers(activeTeam);
    const removed = sixSlots[slot - 1];
    if (!removed) return;

    const remaining = sixSlots
      .filter((m, idx) => idx !== slot - 1 && Boolean(m))
      .map((m, idx) => ({ ...m, slot: idx + 1 }));

    persistTeamPatch(activeTeam, { members: remaining });
    toast.info(`已将「${removed.configName || removed.nameZh || "成员"}」移出队伍`, {
      duration: 5000,
      actionLabel: "撤销",
      onAction: () => {
        saveTeam({ ...activeTeam, members: prevMembers });
      },
    });
  }, [activeTeam, sixSlots, persistTeamPatch, toast]);

  const handleCreateOrEditMember = useCallback((slot, existingMember) => {
    if (!activeTeam) return;
    const isNew = !existingMember;
    const initial = existingMember
      ? hydrateConfigSync(existingMember)
      : { ...createDraftMember(), statMode: activeTeam.seasonId ? "champions" : "classic" };
    setAnalysisOpen(false);
    setInlineEditor({
      slot,
      isNew,
      memberId: existingMember?.memberId,
      sourceConfigId: existingMember?.sourceConfigId,
      draft: initial,
    });
  }, [activeTeam]);

  const handleInlineDraftChange = useCallback((updater) => {
    setInlineEditor((prev) => {
      if (!prev) return prev;
      const nextDraft = typeof updater === "function" ? updater(prev.draft) : updater;
      return { ...prev, draft: nextDraft };
    });
  }, []);

  const handleSaveInlineMember = useCallback(() => {
    if (!activeTeam || !inlineEditor) return;
    const updatedDraft = inlineEditor.draft;
    if (!updatedDraft?.pokemonId) {
      toast.error("请先选择一只宝可梦。");
      return;
    }
    const current = [...sixSlots];
    const slotIdx = Math.max(0, Math.min(5, inlineEditor.slot - 1));
    const duplicate = current.find(
      (m, idx) => idx !== slotIdx && m && String(m.pokemonId) === String(updatedDraft.pokemonId),
    );
    if (duplicate) {
      toast.error(`队伍中已存在「${updatedDraft.nameZh || updatedDraft.pokemonId}」，不能重复添加。`);
      return;
    }
    current[slotIdx] = {
      ...updatedDraft,
      slot: inlineEditor.slot,
      memberId: inlineEditor.memberId || updatedDraft.memberId,
      sourceConfigId: updatedDraft.sourceConfigId ?? inlineEditor.sourceConfigId,
    };
    const nextMembers = current.filter(Boolean).map((m, i) => ({ ...m, slot: i + 1 }));
    persistTeamPatch(activeTeam, { members: nextMembers });
    const savedSlot = inlineEditor.slot;
    const wasNew = inlineEditor.isNew;
    setInlineEditor(null);
    flashSlot(savedSlot);
    toast.success(wasNew ? "已添加至队伍" : "已保存成员配置");
  }, [activeTeam, inlineEditor, sixSlots, persistTeamPatch, flashSlot, toast]);

  const handleQuickAddInlineUsage = useCallback(async (pokemon, ctx) => {
    if (!activeTeam || !inlineEditor || quickAddingInlineKey) return;
    const current = [...sixSlots];
    const slotIdx = Math.max(0, Math.min(5, inlineEditor.slot - 1));
    const duplicate = current.find(
      (m, idx) => idx !== slotIdx && m && String(m.pokemonId) === String(pokemon.id),
    );
    if (duplicate) {
      toast.error(`队伍中已存在「${pokemon.nameZh || pokemon.id}」，不能重复添加。`);
      return;
    }

    setQuickAddingInlineKey(ctx.rowKey);
    try {
      const { config, usage } = await buildConfigWithUsagePreset({
        pokemon,
        seasonId: ctx.seasonId,
        format: ctx.format,
        baseDraft: inlineEditor.draft,
        isChampions: Boolean(activeTeam.seasonId || ctx.seasonId),
      });
      current[slotIdx] = {
        ...config,
        slot: inlineEditor.slot,
        memberId: inlineEditor.memberId || config.memberId,
      };
      const nextMembers = current.filter(Boolean).map((m, i) => ({ ...m, slot: i + 1 }));
      persistTeamPatch(activeTeam, { members: nextMembers });
      const savedSlot = inlineEditor.slot;
      setInlineEditor(null);
      flashSlot(savedSlot);
      const label = config.nameZh || pokemon.nameZh || String(pokemon.id);
      toast.success(usage ? `已按主流配置添加「${label}」至位置 #${savedSlot}` : `已添加「${label}」至位置 #${savedSlot}`);
    } catch {
      toast.error("读取主流配置失败，请重试或点击该行手动配置。");
    } finally {
      setQuickAddingInlineKey(null);
    }
  }, [activeTeam, inlineEditor, quickAddingInlineKey, sixSlots, persistTeamPatch, flashSlot, toast]);

  const handleSyncInlineDraftToBox = useCallback((draft, createNew, fromEl) => {
    if (!draft?.pokemonId) {
      toast.error("请先选择一只宝可梦。");
      return;
    }
    const res = syncMemberToBox(draft, { createNew });
    if (!res) return;
    flyPokemonToBox({
      imageUrl: draft.isShiny && draft.shinyImageUrl ? draft.shinyImageUrl : (draft.imageUrl || ""),
      fromEl,
    });
    if (res.mode === "created") {
      setInlineEditor((prev) => (prev ? {
        ...prev,
        sourceConfigId: res.config.configId,
        draft: { ...prev.draft, sourceConfigId: res.config.configId },
      } : prev));
      toast.success("已另存为新的盒子配置");
    } else {
      toast.success("已同步更新回来源盒子配置");
    }
  }, [toast]);

  const handleSyncMemberToBox = useCallback((member, createNew, fromEl) => {
    const res = syncMemberToBox(member, { createNew });
    if (!res) return;
    flyPokemonToBox({
      imageUrl: member.isShiny && member.shinyImageUrl ? member.shinyImageUrl : (member.imageUrl || ""),
      fromEl,
    });
    if (res.mode === "created" && activeTeam && member.memberId) {
      // 绑定新生成的 sourceConfigId，方便后续同步
      const updatedMembers = activeMembers.map((m) =>
        m.memberId === member.memberId ? { ...m, sourceConfigId: res.config.configId } : m,
      );
      persistTeamPatch(activeTeam, { members: updatedMembers });
    }
    toast.success(res.mode === "updated" ? "已同步更新回来源盒子配置" : "已保存到宝可梦盒子");
  }, [activeTeam, activeMembers, persistTeamPatch, toast]);

  const handleSendToDamage = useCallback((member, side) => {
    saveDamageTransfer({
      side,
      generation: member.statMode === "champions" ? "0" : "9",
      battleMode: activeTeam?.format === "singles" ? "singles" : "doubles",
      member,
    });
    navigate("/damage");
  }, [activeTeam?.format]);

  // 向全局 BoxWorkspaceContext 注册当前队伍桥接
  useEffect(() => {
    if (!activeTeam) {
      registerTeamBridge(null);
      return;
    }
    registerTeamBridge({
      teamId: activeTeam.teamId,
      teamName: activeTeam.name || "未命名队伍",
      format: activeTeam.format || "singles",
      members: activeMembers,
      onAddFromBox: handleAddFromBox,
      onHighlightSlot: flashSlot,
    });
  }, [activeTeam, activeMembers, handleAddFromBox, flashSlot, registerTeamBridge]);

  useEffect(() => () => registerTeamBridge(null), [registerTeamBridge]);

  const handleToggleAnalysis = useCallback((tab) => {
    if (tab) {
      if (analysisOpen && analysisTab === tab) {
        setAnalysisOpen(false);
      } else {
        setAnalysisTab(tab);
        setAnalysisOpen(true);
      }
    } else {
      setAnalysisOpen((v) => !v);
    }
  }, [analysisOpen, analysisTab]);

  const handleClickWeaknessType = useCallback((typeName) => {
    openBoxDrawer({ resistType: typeName });
    toast.info(`已在盒子中筛选抵抗 / 免疫「${typeName}」的宝可梦`);
  }, [openBoxDrawer, toast]);

  const sidebarNode = (
    <TeamSidebar
      teams={teams}
      hydratedMembersByTeam={hydratedMembersByTeam}
      activeTeamId={activeTeamId}
      onSelectTeam={(tid) => {
        setActiveTeamId(tid);
        setMobileListOpen(false);
      }}
      onCreateTeam={handleCreateTeam}
      onDuplicateTeam={handleDuplicateTeam}
      onExportTeam={(tid) => {
        setIoModalMode("export");
        setIoModalTeamId(tid);
        setIoModalOpen(true);
      }}
      onDeleteTeam={handleDeleteTeam}
      onOpenImport={() => {
        setIoModalMode("import");
        setIoModalTeamId("");
        setIoModalOpen(true);
      }}
      onOpenBackup={() => {
        setIoModalMode("backup");
        setIoModalTeamId(activeTeamId);
        setIoModalOpen(true);
      }}
    />
  );

  const isDockedDesktop = canDockBox && drawerOpen && Boolean(activeTeam);

  return (
    <section className={`teams-workbench-shell${isDockedDesktop ? " is-box-docked" : ""}`}>
      {/* 桌面端左侧队伍栏 */}
      {!isNarrow && sidebarNode}

      {/* 移动端顶部队伍切换条 + 左侧抽屉 */}
      {isNarrow && (
        <>
          <div className="team-mobile-topbar">
            <button
              type="button"
              className="team-mobile-list-btn"
              onClick={() => setMobileListOpen(true)}
            >
              <span>☰ 队伍列表（{teams.length}）</span>
            </button>
            <div className="team-mobile-top-actions">
              <button type="button" className="team-sb-new-btn" onClick={handleCreateTeam}>+ 新建</button>
              <button
                type="button"
                className="team-sb-icon-btn"
                onClick={() => { setIoModalMode("import"); setIoModalTeamId(""); setIoModalOpen(true); }}
              >
                导入
              </button>
            </div>
          </div>
          <SideDrawer
            open={mobileListOpen}
            onClose={() => setMobileListOpen(false)}
            side="left"
            title="我的队伍"
            width="min(320px, 88vw)"
          >
            {sidebarNode}
          </SideDrawer>
        </>
      )}

      {/* 中央 Bento 队伍工作区 */}
      <div className="team-workspace panel">
        {!activeTeam ? (
          <div className="team-empty-stage">
            <div className="team-empty-emblem" aria-hidden="true">
              <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
                <rect x="3" y="5" width="6" height="6" rx="2" fill="currentColor" opacity="0.22" />
                <rect x="11" y="5" width="6" height="6" rx="2" fill="currentColor" opacity="0.22" />
                <rect x="19" y="5" width="6" height="6" rx="2" fill="currentColor" opacity="0.22" />
                <rect x="3" y="15" width="6" height="6" rx="2" fill="currentColor" opacity="0.22" />
                <rect x="11" y="15" width="6" height="6" rx="2" fill="currentColor" opacity="0.22" />
                <rect x="19" y="15" width="6" height="6" rx="2" fill="var(--accent)" />
              </svg>
            </div>
            <h3>开始构筑你的第一支对战队伍</h3>
            <p>队伍成员以独立快照保存，可与右下角宝可梦盒子拖拽联动、实时查看属性联防与速度线。</p>
            <div className="team-empty-stage-actions">
              <button
                type="button"
                className="team-empty-btn team-empty-btn-primary"
                onClick={handleCreateTeam}
              >
                <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round">
                  <path d="M8 3v10M3 8h10" />
                </svg>
                <span>新建空白队伍</span>
              </button>
              <button
                type="button"
                className="team-empty-btn team-empty-btn-secondary"
                onClick={() => { setIoModalMode("import"); setIoModalTeamId(""); setIoModalOpen(true); }}
              >
                <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M8 2.5v7.5M5 7l3 3 3-3M3 12.5h10" />
                </svg>
                <span>Showdown / Pokepaste 导入</span>
              </button>
              <button
                type="button"
                className="team-empty-btn team-empty-btn-soft"
                onClick={() => openBoxDrawer()}
              >
                <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
                  <rect x="2" y="4.5" width="12" height="9" rx="1.5" />
                  <path d="M2 7.5h12M6 4.5V3a.5.5 0 0 1 .5-.5h3a.5.5 0 0 1 .5.5v1.5" />
                </svg>
                <span>打开宝可梦盒子</span>
                <span className="team-empty-btn-count">{box.length}</span>
              </button>
            </div>
          </div>
        ) : (
          <>
            {/* 单行工作区顶栏 */}
            <header className="tw-topbar">
              <div className="tw-topbar-left">
                <input
                  data-team-name-input="1"
                  className="tw-name-input"
                  value={nameInput}
                  placeholder="未命名队伍"
                  onChange={(e) => {
                    const v = e.target.value;
                    setNameInput(v);
                    persistTeamPatch(activeTeam, { name: v });
                  }}
                />
                <div className="tw-format-seg" role="group" aria-label="对战格式">
                  <button
                    type="button"
                    className={activeTeam.format === "singles" ? "is-active" : ""}
                    onClick={() => persistTeamPatch(activeTeam, { format: "singles" })}
                  >
                    单打
                  </button>
                  <button
                    type="button"
                    className={activeTeam.format === "doubles" ? "is-active" : ""}
                    onClick={() => persistTeamPatch(activeTeam, { format: "doubles" })}
                  >
                    双打
                  </button>
                </div>
                {seasons.length > 0 && (
                  <CustomSelect
                    className="tw-season-select"
                    value={activeSeasonId}
                    options={seasonSelectOptions}
                    onChange={(val) => {
                      const num = val ? Number(val) : null;
                      persistTeamPatch(activeTeam, { seasonId: num });
                    }}
                  />
                )}
              </div>

              <div className="tw-topbar-right">
                <span className="tw-autosave-tag" title="所有修改已自动保存至本地">已自动保存</span>
                <button
                  type="button"
                  className={`tw-box-toggle-btn${drawerOpen ? " is-open" : ""}`}
                  onClick={toggleBoxDrawer}
                >
                  {drawerOpen ? "收起盒子池" : `盒子池 (${box.length})`}
                </button>
                <button
                  type="button"
                  className="tw-sec-btn"
                  onClick={() => {
                    setIoModalMode("export");
                    setIoModalTeamId(activeTeam.teamId);
                    setIoModalOpen(true);
                  }}
                >
                  导出 / 长图
                </button>
              </div>
            </header>

            {/* 实时健康摘要条（内联编辑时实时预览联防与速度变化） */}
            <TeamHealthBar
              members={healthBarMembers}
              seasonRules={activeSeasonRules}
              analysisOpen={analysisOpen}
              activeSubTab={analysisTab}
              onToggleAnalysis={handleToggleAnalysis}
              onClickWeaknessType={handleClickWeaknessType}
            />

            {/* 固定 6 槽位对战阵列 */}
            <div className="tw-roster-grid">
              {sixSlots.map((member, idx) => {
                const slot = idx + 1;
                const hasLinked = Boolean(member?.sourceConfigId && getBoxConfig(member.sourceConfigId));
                return (
                  <TeamMemberSlot
                    key={slot}
                    slot={slot}
                    member={member}
                    highlighted={highlightedSlot === slot}
                    editing={inlineEditor?.slot === slot}
                    hasLinkedBoxSource={hasLinked}
                    onPickFromBox={(s) => openBoxDrawer({ pickSlot: s })}
                    onCreateMember={(s) => handleCreateOrEditMember(s, null)}
                    onEditMember={(s, m) => handleCreateOrEditMember(s, m)}
                    onRemoveMember={handleRemoveMember}
                    onSyncToBox={handleSyncMemberToBox}
                    onSendToDamage={handleSendToDamage}
                    onDropBoxConfig={handleDropBoxConfig}
                    onReorderSlots={handleReorderSlots}
                  />
                );
              })}
            </div>

            {/* 6 槽下方内联成员新建/编辑器（全程保持上方 6 槽与健康条可见） */}
            {inlineEditor && (
              <TeamInlineMemberEditor
                slot={inlineEditor.slot}
                teamName={activeTeam.name || "未命名队伍"}
                isNew={inlineEditor.isNew}
                draft={inlineEditor.draft}
                hasLinkedBoxSource={Boolean(
                  (inlineEditor.draft?.sourceConfigId || inlineEditor.sourceConfigId) &&
                  getBoxConfig(inlineEditor.draft?.sourceConfigId || inlineEditor.sourceConfigId),
                )}
                seasons={seasons}
                seasonsLoading={seasonsLoading}
                defaultSeasonId={activeSeasonId || (seasons[0] ? String(seasons[0].id) : "")}
                defaultFormat={activeTeam.format === "singles" ? "single" : "double"}
                quickAddingKey={quickAddingInlineKey}
                onQuickAddUsage={handleQuickAddInlineUsage}
                onChange={handleInlineDraftChange}
                onSave={handleSaveInlineMember}
                onCancel={() => setInlineEditor(null)}
                onSyncToBox={handleSyncInlineDraftToBox}
              />
            )}

            {/* 可展开完整联防 / 打击 / 速度轴 / 合规面板 */}
            {analysisOpen && (
              <div className="tw-analysis-drawer shared-tab-pane">
                <TeamAnalysisPanel
                  members={activeMembers}
                  teamName={activeTeam.name || "未命名队伍"}
                  format={activeTeam.format}
                  initialSubTab={analysisTab}
                  externalSeasonId={activeSeasonId}
                  onClickWeaknessType={handleClickWeaknessType}
                  compact
                />
              </div>
            )}
          </>
        )}
      </div>

      {/* Showdown 导入/导出 & 备份弹窗 */}
      <TeamImportExportModal
        open={ioModalOpen}
        initialMode={ioModalMode}
        initialTeamId={ioModalTeamId}
        onClose={() => setIoModalOpen(false)}
        onDataChanged={() => {}}
      />
    </section>
  );
}
