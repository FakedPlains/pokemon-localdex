import { useCallback, useEffect, useRef, useState } from "react";
import SideDrawer from "../layout/SideDrawer";
import PokemonConfigInlineEditor from "./PokemonConfigInlineEditor.jsx";
import { useToast } from "../Toast.jsx";
import { getBoxConfig, saveBoxConfig, syncMemberToBox } from "../../utils/teamStorage.js";
import { flyPokemonToBox } from "../../utils/boxFly.ts";
import { hydrateConfigSync, type StoredLikeConfig } from "../../utils/entityHydration.ts";
import type { EditorTarget } from "../../contexts/BoxWorkspaceContext";

interface MemberEditorDrawerProps {
  target: EditorTarget | null;
  onClose: () => void;
}

export default function MemberEditorDrawer({ target, onClose }: MemberEditorDrawerProps) {
  const toast = useToast();
  const [draft, setDraft] = useState<StoredLikeConfig | null>(null);
  const [pickerSearch, setPickerSearch] = useState("");
  const syncBtnRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    if (!target) {
      setDraft(null);
      setPickerSearch("");
      return;
    }
    setDraft(hydrateConfigSync(target.config));
    setPickerSearch("");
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

    // 队伍成员独立快照保存
    target.onSaveMember(draft);
    onClose();
  }, [target, draft, toast, onClose]);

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
      // 同步记录新的 sourceConfigId，便于后续继续回写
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

  return (
    <SideDrawer
      open={Boolean(target && draft)}
      onClose={onClose}
      side="right"
      mode="overlay"
      title={title}
      width="min(780px, 95vw)"
      className="member-editor-drawer"
      headerActions={
        target?.kind === "teamMember" && draft?.pokemonId ? (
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
        ) : undefined
      }
    >
      {target && draft && (() => {
        const InlineEditor = PokemonConfigInlineEditor as any;
        return (
          <InlineEditor
            className="cfg-inline-wrap member-editor-body"
            title={target.kind === "teamMember" ? `${target.teamName || "当前队伍"} · 位置 ${target.slot}` : (target.isNew ? "选择并配置宝可梦" : "编辑配置")}
            config={draft}
            pickerSearch={pickerSearch}
            onPickerSearchChange={setPickerSearch}
            onChange={handleDraftChange}
            onSave={handleSave}
            onCancel={onClose}
            saveLabel={
              target.kind === "box"
                ? (target.isNew ? "添加到盒子" : "保存修改")
                : (target.isNew ? "确认加入队伍" : "保存成员修改")
            }
          />
        );
      })()}
    </SideDrawer>
  );
}
