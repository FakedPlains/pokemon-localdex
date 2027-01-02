import { createRoot } from "react-dom/client";
import App from "./App.jsx";
import { runMigrationIfNeeded } from "./utils/migrateStorage.js";
import "./styles/index.css";

// Auto-recover once when a stale in-memory SPA hits a missing hashed chunk after a deploy.
const CHUNK_RELOAD_KEY = "localdex_chunk_reload_at";
window.addEventListener("vite:preloadError", (event) => {
  // Never force-reload while offline (would wipe unsaved user edits without recovering).
  if (typeof navigator !== "undefined" && navigator.onLine === false) return;
  try {
    const now = Date.now();
    const last = Number(sessionStorage.getItem(CHUNK_RELOAD_KEY) || 0);
    if (now - last < 15_000) return;
    sessionStorage.setItem(CHUNK_RELOAD_KEY, String(now));
  } catch {
    // Abort reload when sessionStorage is unavailable (private mode / restricted WebView)
    // so repeated preload errors cannot trigger an infinite reload loop.
    return;
  }
  event.preventDefault();
  window.location.reload();
});

// 启动时执行 localStorage 数据迁移（旧格式中文名 → 数字 ID）
// 迁移是异步的，完成后派发事件通知组件刷新
runMigrationIfNeeded()
  .then(() => {
    // 迁移完成后派发自定义事件，让已挂载的组件可以感知数据变更
    window.dispatchEvent(new CustomEvent("localdex-migration-done"));
  })
  .catch((err) => {
    console.error("[LocalDex Migration] 启动迁移异常:", err);
  });

const root = createRoot(document.getElementById("root"));
root.render(<App />);
