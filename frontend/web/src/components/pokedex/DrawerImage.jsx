import { proxyImageUrl } from "../../utils/imageProxy.js";

/* ─── Drawer Image ─── */
export default function DrawerImage({ images, mode, onModeChange }) {
  const src = mode === "shiny"
    ? images?.shinyOfficial || images?.shinySprite || images?.official || images?.sprite
    : images?.official || images?.sprite || images?.shinyOfficial || images?.shinySprite;

  return (
    <div className="drawer-img-inner">
      {src?.url
        ? <img src={proxyImageUrl(src.url)} alt={src.alt || ""} />
        : <span className="drawer-img-empty">暂无图片</span>}
      <div className="drawer-img-toggle">
        <button className={mode === "official" ? "active" : ""} onClick={() => onModeChange("official")}>普通</button>
        <button className={mode === "shiny" ? "active" : ""} onClick={() => onModeChange("shiny")}>闪光</button>
      </div>
    </div>
  );
}
