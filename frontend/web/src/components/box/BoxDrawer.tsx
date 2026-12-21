import { useMemo, useState } from "react";
import SideDrawer from "../layout/SideDrawer";
import TypeChip from "../TypeChip.jsx";
import { proxyImageUrl } from "../../utils/imageProxy.js";
import { BOX_SORT_OPTIONS, getDisplayedBoxConfigs } from "../teams/boxSort.ts";
import type { BoxConfigItem } from "../../hooks/useBoxStore";

interface BoxDrawerProps {
  open: boolean;
  onClose: () => void;
  box: BoxConfigItem[];
  highlightId?: string | null;
}

export default function BoxDrawer({ open, onClose, box, highlightId }: BoxDrawerProps) {
  const [search, setSearch] = useState("");
  const [sortMode, setSortMode] = useState("current");
  const displayed = useMemo(
    () => getDisplayedBoxConfigs(box, search, sortMode),
    [box, search, sortMode],
  );

  return (
    <SideDrawer
      open={open}
      onClose={onClose}
      side="right"
      title={`宝可梦盒子 · ${box.length}`}
      footer={(
        <a className="box-drawer-teams-link" href="#/teams" onClick={onClose}>
          打开队伍页
        </a>
      )}
    >
      <div className="box-drawer-tools">
        <input
          className="box-drawer-search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="搜索配置或宝可梦…"
        />
        <select
          className="box-drawer-sort"
          value={sortMode}
          onChange={(e) => setSortMode(e.target.value)}
        >
          {BOX_SORT_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>
      </div>

      {displayed.length === 0 ? (
        <div className="box-drawer-empty">
          {box.length === 0 ? "盒子还是空的。可在图鉴详情里把配置加入盒子。" : "没有匹配的配置。"}
        </div>
      ) : (
        <ul className="box-drawer-list">
          {displayed.map((config) => {
            const imageUrl = typeof config.imageUrl === "string" ? config.imageUrl : "";
            const title = String(config.configName || config.nameZh || config.pokemonId || "未命名");
            return (
              <li key={String(config.configId || title)}>
                <a
                  className={`box-drawer-item${highlightId && config.configId === highlightId ? " box-drawer-item-highlight" : ""}`}
                  href="#/teams"
                  onClick={onClose}
                >
                  <span className="box-drawer-thumb">
                    {imageUrl
                      ? <img src={proxyImageUrl(imageUrl)} alt="" />
                      : <span>?</span>}
                  </span>
                  <span className="box-drawer-meta">
                    <span className="box-drawer-name">{title}</span>
                    <span className="box-drawer-sub">
                      {config.nameZh}
                      {config.formName && config.formName !== config.nameZh ? ` · ${config.formName}` : ""}
                      {config.itemName ? ` · ${config.itemName}` : ""}
                    </span>
                    <span className="box-drawer-types">
                      {config.primaryType ? <TypeChip type={String(config.primaryType)} /> : null}
                      {config.secondaryType ? <TypeChip type={String(config.secondaryType)} /> : null}
                    </span>
                  </span>
                </a>
              </li>
            );
          })}
        </ul>
      )}
    </SideDrawer>
  );
}
