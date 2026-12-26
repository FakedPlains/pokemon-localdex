import { useMemo, useState } from "react";
import Modal from "../Modal.tsx";
import ViewToggle from "../ViewToggle.jsx";
import CustomSelect from "../CustomSelect.jsx";
import BoxCard from "../teams/BoxCard.jsx";
import BoxListRow from "../teams/BoxListRow.jsx";
import { BOX_SORT_OPTIONS, getDisplayedBoxConfigs } from "../teams/boxSort.ts";
import { deleteBoxConfig, duplicateBoxConfig, saveBoxConfig } from "../../utils/teamStorage.js";
import { useToast } from "../Toast.jsx";
import type { BoxConfigItem } from "../../hooks/useBoxStore";

interface BoxManagerModalProps {
  open: boolean;
  onClose: () => void;
  box: BoxConfigItem[];
  onNewConfig: () => void;
  onEditConfig: (cfg: BoxConfigItem) => void;
  onAddToTeam?: (cfg: BoxConfigItem) => void;
}

export default function BoxManagerModal({
  open,
  onClose,
  box,
  onNewConfig,
  onEditConfig,
  onAddToTeam,
}: BoxManagerModalProps) {
  const toast = useToast();
  const [viewMode, setViewMode] = useState<"card" | "list">("card");
  const [search, setSearch] = useState("");
  const [sortMode, setSortMode] = useState("current");

  const displayed = useMemo(
    () => getDisplayedBoxConfigs(box, search, sortMode),
    [box, search, sortMode],
  );

  const handleDelete = (configId: string) => {
    const target = box.find((c) => String(c.configId) === String(configId));
    if (!target) return;
    deleteBoxConfig(configId);
    toast.info(`已删除「${target.configName || target.nameZh || "配置"}」`, {
      duration: 5000,
      actionLabel: "撤销",
      onAction: () => {
        saveBoxConfig(target);
      },
    });
  };

  const handleDuplicate = (configId: string) => {
    duplicateBoxConfig(configId);
    toast.success("已复制盒子配置");
  };

  return (
    <Modal
      open={open}
      title={`宝可梦盒子全屏整理 · ${box.length} 个配置`}
      onClose={onClose}
      maxWidth="1180px"
    >
      <div className="box-manager-modal">
        <div className="box-action-bar box-manager-bar">
          <button
            type="button"
            className="bm-new-btn"
            onClick={() => {
              onClose();
              onNewConfig();
            }}
          >
            <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
              <path d="M8 3v10M3 8h10" />
            </svg>
            <span>新建配置</span>
          </button>
          <div className="box-tools">
            <div className="box-search-wrap search-input-wrap search-input-sm">
              <svg className="search-input-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <circle cx="8.5" cy="8.5" r="5.5" /><path d="M13 13l4 4" />
              </svg>
              <input
                className="search-input"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="搜索宝可梦、形态或配置名称…"
              />
              {search && (
                <button type="button" className="search-input-clear" onClick={() => setSearch("")} aria-label="清空搜索">
                  <svg width="10" height="10" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                    <path d="M4 4l8 8M12 4l-8 8" />
                  </svg>
                </button>
              )}
            </div>
            <CustomSelect
              className="box-sort-select"
              value={sortMode}
              options={BOX_SORT_OPTIONS}
              onChange={setSortMode}
              align="right"
            />
            <ViewToggle mode={viewMode} onChange={setViewMode} />
          </div>
        </div>

        {box.length === 0 ? (
          <div className="detail-empty box-filter-empty">
            <p>盒子里还没有宝可梦配置。</p>
            <p>可以在图鉴详情页一键「存盒子」，或点击上方「新建配置」。</p>
          </div>
        ) : displayed.length === 0 ? (
          <div className="detail-empty box-filter-empty">
            <p>没有匹配的宝可梦配置。</p>
            <button type="button" className="box-filter-clear" onClick={() => setSearch("")}>清空搜索</button>
          </div>
        ) : viewMode === "card" ? (
          <div className="te-card-grid">
            {displayed.map((config) => (
              <BoxCard
                key={config.configId}
                config={config}
                onEdit={(cfg) => { onClose(); onEditConfig(cfg); }}
                onDelete={handleDelete}
                onDuplicate={handleDuplicate}
                onAddToTeam={onAddToTeam ? (cfg) => { onAddToTeam(cfg); } : undefined}
              />
            ))}
          </div>
        ) : (
          <div className="box-list-view">
            <div className="box-list-header">
              <span className="box-list-hcol box-list-hcol-img"></span>
              <span className="box-list-hcol box-list-hcol-name">名称</span>
              <span className="box-list-hcol box-list-hcol-types">属性</span>
              <span className="box-list-hcol box-list-hcol-ability">特性</span>
              <span className="box-list-hcol box-list-hcol-nature">性格</span>
              <span className="box-list-hcol box-list-hcol-combined" title="种族值 / 能力值">HP</span>
              <span className="box-list-hcol box-list-hcol-combined" title="种族值 / 能力值">攻击</span>
              <span className="box-list-hcol box-list-hcol-combined" title="种族值 / 能力值">防御</span>
              <span className="box-list-hcol box-list-hcol-combined" title="种族值 / 能力值">特攻</span>
              <span className="box-list-hcol box-list-hcol-combined" title="种族值 / 能力值">特防</span>
              <span className="box-list-hcol box-list-hcol-combined" title="种族值 / 能力值">速度</span>
              <span className="box-list-hcol box-list-hcol-actions"></span>
            </div>
            {displayed.map((config) => (
              <BoxListRow
                key={config.configId}
                config={config}
                onEdit={(cfg) => { onClose(); onEditConfig(cfg); }}
                onDelete={handleDelete}
                onDuplicate={handleDuplicate}
              />
            ))}
          </div>
        )}
      </div>
    </Modal>
  );
}
