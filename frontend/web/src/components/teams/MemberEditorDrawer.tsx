import { useCallback, useEffect, useRef, useState } from "react";
import type { ChampionsSeasonSummary } from "@pokemon-localdex/store-types";
import SideDrawer from "../layout/SideDrawer";
import PokemonConfigInlineEditor from "./PokemonConfigInlineEditor.jsx";
import { useToast } from "../Toast.jsx";
import { getBoxConfig, saveBoxConfig, syncMemberToBox } from "../../utils/teamStorage.js";
import { flyPokemonToBox } from "../../utils/boxFly.ts";
import { hydrateConfigSync, type StoredLikeConfig } from "../../utils/entityHydration.ts";
import {
  buildConfigWithUsagePreset,
  getCachedChampionsSeasons,
  loadChampionsSeasons,
} from "../../utils/usagePreset.ts";
import type { EditorTarget } from "../../contexts/BoxWorkspaceContext";

interface MemberEditorDrawerProps {
  target: EditorTarget | null;
  onClose: () => void;
}

export default function MemberEditorDrawer({ target, onClose }: MemberEditorDrawerProps) {
  const toast = useToast();
  const [draft, setDraft] = useState<StoredLikeConfig | null>(null);
  const [pickerSearch, setPickerSearch] = useState("");
  const [seasons, setSeasons] = useState<ChampionsSeasonSummary[]>(() => getCachedChampionsSeasons() || []);
  const [seasonsLoading, setSeasonsLoading] = useState(() => getCachedChampionsSeasons() === null);
  const [quickAddingKey, setQuickAddingKey] = useState<string | null>(null);
  const syncBtnRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (!target) {
      setDraft(null);
      setPickerSearch("");
      setQuickAddingKey(null);
      return;
    }
    setDraft(hydrateConfigSync(target.config));
    setPickerSearch("");
    setQuickAddingKey(null);
  }, [target]);

  useEffect(() => {
    if (!target) return;
    // Sync cached seasons immediately in case another page populated the cache after this drawer mounted.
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
  }, [target]);

  const handleDraftChange = useCallback((updater: StoredLikeConfig | ((prev: StoredLikeConfig | null) => StoredLikeConfig)) => {
    setDraft((prev) => (typeof updater === "function" ? updater(prev) : updater));
  }, []);

  const handleSave = useCallback(() => {
    if (!target || !draft?.pokemonId) {
      toast.error("请先选择一只宝可梦。");
      return;
    }

    if (target.kind === "box") {
      saveBoxConfig(draft);
      toast.success(target.isNew ? "已添加到宝可梦盒子" : "已保存盒子配置");
      onClose();
      return;
    }

    target.onSaveMember(draft);
    onClose();
  }, [target, draft, toast, onClose]);

  const handleQuickAddUsage = useCallback(async (
    pokemon: {
      id: number | string;
      nameZh?: string;
      nameEn?: string;
      formId?: number | string | null;
      formName?: string;
      formType?: string;
      primaryType?: string;
      secondaryType?: string;
    },
    ctx: { seasonId: string; format: "double" | "single"; rowKey: string },
  ) => {
    if (!target || quickAddingKey) return;
    setQuickAddingKey(ctx.rowKey);
    try {
      const { config, usage } = await buildConfigWithUsagePreset({
        pokemon,
        seasonId: ctx.seasonId,
        format: ctx.format,
        baseDraft: draft,
        isChampions: true,
      });
      const label = config.nameZh || pokemon.nameZh || String(pokemon.id);
      if (target.kind === "box") {
        saveBoxConfig(config);
        toast.success(usage ? `已按主流配置添加「${label}」到盒子` : `已添加「${label}」基础配置到盒子`);
        onClose();
      } else {
        target.onSaveMember(config);
        onClose();
      }
    } catch {
      toast.error("读取主流配置失败，请重试或点击该行手动配置。");
    } finally {
      setQuickAddingKey(null);
    }
  }, [target, quickAddingKey, draft, toast, onClose]);

  const handleSyncToBox = useCallback((createNew: boolean) => {
    if (!draft?.pokemonId) {
      toast.error("请先选择一只宝可梦。");
      return;
    }
    const res = syncMemberToBox(draft, { createNew });
    if (!res) return;
    flyPokemonToBox({ imageUrl: draft.imageUrl || "", fromEl: syncBtnRef.current });
    if (res.mode === "updated") {
      toast.success("已同步更新回来源盒子配置");
    } else {
      if (target?.kind === "teamMember") {
        const createdId = (res.config as { configId?: string } | null)?.configId;
        setDraft((prev) => (prev ? { ...prev, sourceConfigId: createdId } : prev));
      }
      toast.success("已另存为新的盒子配置");
    }
  }, [draft, target, toast]);

  const hasLinkedBoxSource = Boolean(
    target?.kind === "teamMember" &&
    draft?.sourceConfigId &&
    getBoxConfig(draft.sourceConfigId),
  );

  const title = !target
    ? ""
    : target.kind === "box"
      ? (target.isNew ? "新建盒子配置" : "编辑盒子配置")
      : `位置 ${target.slot} · ${target.isNew ? "添加队伍成员" : "编辑队伍成员"}`;

  const saveLabel = !target
    ? "保存配置"
    : target.kind === "box"
      ? (target.isNew ? "添加到盒子" : "保存修改")
      : (target.isNew ? "确认加入队伍" : "保存成员修改");

  const defaultSeasonId = seasons[0] ? String(seasons[0].id) : "";

  const headerActions = (() => {
    if (!target || !draft) return undefined;
    if (target.kind === "teamMember" && draft.pokemonId) {
      return (
        <div className="member-editor-sync-actions">
          {hasLinkedBoxSource ? (
            <>
              <button
                ref={syncBtnRef}
                type="button"
                className="med-sync-btn"
                onClick={() => handleSyncToBox(false)}
                title="将当前修改写回对应的盒子配置"
              >
                同步回盒子
              </button>
              <button
                type="button"
                className="med-sync-btn med-sync-btn-ghost"
                onClick={() => handleSyncToBox(true)}
                title="在盒子中另存一份独立配置"
              >
                另存新配置
              </button>
            </>
          ) : (
            <button
              ref={syncBtnRef}
              type="button"
              className="med-sync-btn"
              onClick={() => handleSyncToBox(true)}
              title="将该成员配置保存到宝可梦盒子"
            >
              存入盒子
            </button>
          )}
        </div>
      );
    }
    if (target.isNew) {
      return (
        <span className="med-step-badge">
          {draft.pokemonId ? "步骤 2/2 · 配置参数" : "步骤 1/2 · 选择宝可梦"}
        </span>
      );
    }
    return undefined;
  })();

  const drawerFooter = target && draft ? (
    <div className="med-drawer-footer">
      <div className="med-drawer-footer-hint">
        {draft.pokemonId ? (
          <>
            <strong className="med-footer-name">{draft.configName || draft.nameZh || draft.pokemonId}</strong>
            <span className="med-footer-meta">
              Lv.{draft.level || 50} · {draft.statMode === "champions" ? "Champions SP" : "经典 EV"}
            </span>
          </>
        ) : (
          <span>点击宝可梦进入配置，或点行尾「+ 主流」直接添加</span>
        )}
      </div>
      <div className="med-drawer-footer-actions">
        <button type="button" className="cfg-action-secondary" onClick={onClose}>
          取消
        </button>
        {draft.pokemonId && (
          <button type="button" className="cfg-action-primary" onClick={handleSave}>
            {saveLabel}
          </button>
        )}
      </div>
    </div>
  ) : undefined;

  return (
    <SideDrawer
      open={Boolean(target && draft)}
      onClose={onClose}
      side="right"
      mode="overlay"
      title={title}
      width="min(840px, 95vw)"
      className={`member-editor-drawer${!draft?.pokemonId ? " is-picking-mode" : ""}`}
      headerActions={headerActions}
      footer={drawerFooter}
    >
      {target && draft && (() => {
        const InlineEditor = PokemonConfigInlineEditor as any;
        return (
          <InlineEditor
            className="cfg-inline-wrap member-editor-body"
            layout="drawer"
            hideFooter
            config={draft}
            pickerSearch={pickerSearch}
            onPickerSearchChange={setPickerSearch}
            onChange={handleDraftChange}
            onSave={handleSave}
            onCancel={onClose}
            saveLabel={saveLabel}
            seasons={seasons}
            seasonsLoading={seasonsLoading}
            defaultSeasonId={defaultSeasonId}
            defaultFormat="double"
            onQuickAddUsage={handleQuickAddUsage}
            quickAddingKey={quickAddingKey}
          />
        );
      })()}
    </SideDrawer>
  );
}
