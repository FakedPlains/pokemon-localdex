import { useEffect, useRef, useState } from "react";
import type { ChampionsSeasonSummary } from "@pokemon-localdex/store-types";
import PokemonConfigInlineEditor from "./PokemonConfigInlineEditor.jsx";
import type { StoredLikeConfig } from "../../utils/entityHydration.ts";

interface TeamInlineMemberEditorProps {
  slot: number;
  teamName: string;
  isNew: boolean;
  draft: StoredLikeConfig;
  hasLinkedBoxSource: boolean;
  seasons: ChampionsSeasonSummary[];
  seasonsLoading?: boolean;
  defaultSeasonId?: string;
  defaultFormat?: "double" | "single";
  quickAddingKey?: string | null;
  onQuickAddUsage?: (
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
  ) => void;
  onChange: (updater: StoredLikeConfig | ((prev: StoredLikeConfig) => StoredLikeConfig)) => void;
  onSave: () => void;
  onCancel: () => void;
  onSyncToBox: (draft: StoredLikeConfig, createNew: boolean, fromEl: Element | null) => void;
}

export default function TeamInlineMemberEditor({
  slot,
  isNew,
  draft,
  hasLinkedBoxSource,
  seasons,
  seasonsLoading = false,
  defaultSeasonId = "",
  defaultFormat = "double",
  quickAddingKey = null,
  onQuickAddUsage,
  onChange,
  onSave,
  onCancel,
  onSyncToBox,
}: TeamInlineMemberEditorProps) {
  const [pickerSearch, setPickerSearch] = useState("");
  const containerRef = useRef<HTMLDivElement | null>(null);
  const syncBtnRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    setPickerSearch("");
    const timer = window.setTimeout(() => {
      containerRef.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }, 50);
    return () => window.clearTimeout(timer);
  }, [slot, isNew]);

  const InlineEditor = PokemonConfigInlineEditor as any;

  return (
    <section className="tw-inline-editor" ref={containerRef} aria-label={`位置 ${slot} 成员编辑器`}>
      <div className="tw-inline-editor-head">
        <div className="tw-inline-editor-title-wrap">
          <span className="tw-inline-slot-badge">位置 #{slot}</span>
          <strong className="tw-inline-editor-title">
            {isNew ? "新建队伍成员" : "编辑队伍成员"}
          </strong>
          <span className="tw-inline-editor-sub">
            {draft?.pokemonId
              ? "配置参数时上方 6 槽与健康条实时联动"
              : "点击宝可梦自定义配招，或点行尾「+ 主流」直接加入队伍"}
          </span>
        </div>

        <div className="tw-inline-editor-ops">
          {draft?.pokemonId && (
            hasLinkedBoxSource ? (
              <>
                <button
                  ref={syncBtnRef}
                  type="button"
                  className="med-sync-btn"
                  onClick={() => onSyncToBox(draft, false, syncBtnRef.current)}
                  title="将当前修改写回对应的盒子配置"
                >
                  同步回盒子
                </button>
                <button
                  type="button"
                  className="med-sync-btn med-sync-btn-ghost"
                  onClick={() => onSyncToBox(draft, true, syncBtnRef.current)}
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
                onClick={() => onSyncToBox(draft, true, syncBtnRef.current)}
                title="将该成员配置保存到宝可梦盒子"
              >
                存入盒子
              </button>
            )
          )}
          <button
            type="button"
            className="tw-inline-close-btn"
            onClick={onCancel}
            title="收起编辑器"
            aria-label="收起编辑器"
          >
            <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
              <path d="M3.5 3.5l9 9M12.5 3.5l-9 9" />
            </svg>
          </button>
        </div>
      </div>

      <InlineEditor
        className="cfg-inline-wrap tw-inline-editor-inner"
        layout="inline"
        config={draft}
        pickerSearch={pickerSearch}
        onPickerSearchChange={setPickerSearch}
        onChange={onChange}
        onSave={onSave}
        onCancel={onCancel}
        saveLabel={isNew ? "确认加入队伍" : "保存成员修改"}
        seasons={seasons}
        seasonsLoading={seasonsLoading}
        defaultSeasonId={defaultSeasonId}
        defaultFormat={defaultFormat}
        onQuickAddUsage={onQuickAddUsage}
        quickAddingKey={quickAddingKey}
      />
    </section>
  );
}
