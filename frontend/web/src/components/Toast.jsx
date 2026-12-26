import { createContext, useContext, useState, useCallback, useMemo, useRef, useEffect } from "react";

const ToastContext = createContext(null);

let globalToast = null;

/**
 * 全局 Toast 通知
 * 类型: "error" | "success" | "info"
 * 第三参数支持 number (duration) 或 { duration?, actionLabel?, onAction? }
 */
export function ToastProvider({ children }) {
  const [toasts, setToasts] = useState([]);
  const idRef = useRef(0);
  const timersRef = useRef(new Map());

  const dismissToast = useCallback((id) => {
    const existingTimer = timersRef.current.get(id);
    if (existingTimer) {
      clearTimeout(existingTimer);
      timersRef.current.delete(id);
    }
    setToasts((prev) => prev.map((t) => (t.id === id ? { ...t, leaving: true } : t)));
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, 260);
  }, []);

  const addToast = useCallback((message, type = "info", durationOrOpts = 3000) => {
    const opts = typeof durationOrOpts === "object" && durationOrOpts !== null
      ? durationOrOpts
      : { duration: durationOrOpts };
    const duration = typeof opts.duration === "number" ? opts.duration : (opts.actionLabel ? 5000 : 3000);
    const id = ++idRef.current;

    setToasts((prev) => [
      ...prev,
      {
        id,
        message,
        type,
        leaving: false,
        actionLabel: opts.actionLabel || "",
        onAction: typeof opts.onAction === "function" ? opts.onAction : null,
      },
    ]);

    const timer = setTimeout(() => {
      timersRef.current.delete(id);
      dismissToast(id);
    }, duration);
    timersRef.current.set(id, timer);
  }, [dismissToast]);

  const toast = useMemo(() => ({
    error: (msg, opts) => addToast(msg, "error", opts),
    success: (msg, opts) => addToast(msg, "success", opts),
    info: (msg, opts) => addToast(msg, "info", opts),
  }), [addToast]);

  useEffect(() => {
    globalToast = toast;
    const timers = timersRef.current;
    return () => {
      globalToast = null;
      for (const timer of timers.values()) clearTimeout(timer);
      timers.clear();
    };
  }, [toast]);

  return (
    <ToastContext.Provider value={toast}>
      {children}
      <div className="toast-container">
        {toasts.map((t) => (
          <div key={t.id} className={`toast-item toast-${t.type}${t.leaving ? " toast-leaving" : ""}`}>
            <span className="toast-icon">
              {t.type === "error" && (
                <svg width="18" height="18" viewBox="0 0 20 20" fill="none">
                  <circle cx="10" cy="10" r="9" stroke="currentColor" strokeWidth="1.5" />
                  <path d="M10 6v5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
                  <circle cx="10" cy="14" r="1" fill="currentColor" />
                </svg>
              )}
              {t.type === "success" && (
                <svg width="18" height="18" viewBox="0 0 20 20" fill="none">
                  <circle cx="10" cy="10" r="9" stroke="currentColor" strokeWidth="1.5" />
                  <path d="M6.5 10.5l2.5 2.5 5-5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
                </svg>
              )}
              {t.type === "info" && (
                <svg width="18" height="18" viewBox="0 0 20 20" fill="none">
                  <circle cx="10" cy="10" r="9" stroke="currentColor" strokeWidth="1.5" />
                  <path d="M10 9v5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
                  <circle cx="10" cy="6.5" r="1" fill="currentColor" />
                </svg>
              )}
            </span>
            <span className="toast-message">{t.message}</span>
            {t.actionLabel && t.onAction && (
              <button
                type="button"
                className="toast-action-btn"
                onClick={() => {
                  t.onAction();
                  dismissToast(t.id);
                }}
              >
                {t.actionLabel}
              </button>
            )}
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}

export function useToast() {
  const ctx = useContext(ToastContext);
  if (!ctx) throw new Error("useToast must be used within ToastProvider");
  return ctx;
}

export function getToast() {
  return globalToast;
}
