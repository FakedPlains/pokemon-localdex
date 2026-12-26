import { useRef } from "react";
import type { ReactNode } from "react";
import { createPortal } from "react-dom";
import { AnimatePresence, motion } from "framer-motion";
import { useDialogA11y } from "../../hooks/useDialogA11y.ts";

interface SideDrawerProps {
  open: boolean;
  onClose: () => void;
  side?: "left" | "right";
  mode?: "overlay" | "docked";
  title?: string;
  headerActions?: ReactNode;
  children?: ReactNode;
  footer?: ReactNode;
  width?: string;
  className?: string;
}

export default function SideDrawer({
  open,
  onClose,
  side = "right",
  mode = "overlay",
  title,
  headerActions,
  children,
  footer,
  width = "min(400px, 92vw)",
  className = "",
}: SideDrawerProps) {
  const isDocked = mode === "docked";
  const drawerRef = useRef<HTMLElement>(null);

  useDialogA11y({ active: open && !isDocked, containerRef: drawerRef, onClose });

  const drawerContent = (
    <motion.aside
      ref={drawerRef}
      className={`side-drawer side-drawer-${side}${isDocked ? " side-drawer-docked" : ""}${className ? ` ${className}` : ""}`}
      style={{ width }}
      initial={{ x: side === "right" ? "100%" : "-100%", opacity: isDocked ? 0.6 : 1 }}
      animate={{ x: 0, opacity: 1 }}
      exit={{ x: side === "right" ? "100%" : "-100%", opacity: isDocked ? 0.6 : 1 }}
      transition={{ duration: 0.26, ease: [0.22, 1, 0.36, 1] }}
      onClick={(e) => e.stopPropagation()}
      role={isDocked ? "complementary" : "dialog"}
      aria-modal={isDocked ? undefined : true}
      aria-label={title || "侧栏"}
      tabIndex={isDocked ? undefined : -1}
    >
      <div className="side-drawer-header">
        <h3 className="side-drawer-title">{title}</h3>
        <div className="side-drawer-header-right">
          {headerActions}
          <button type="button" className="side-drawer-close" onClick={onClose} aria-label="关闭">
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
              <line x1="3" y1="3" x2="13" y2="13" />
              <line x1="13" y1="3" x2="3" y2="13" />
            </svg>
          </button>
        </div>
      </div>
      <div className="side-drawer-body">{children}</div>
      {footer && <div className="side-drawer-footer">{footer}</div>}
    </motion.aside>
  );

  return createPortal(
    <AnimatePresence>
      {open && (
        isDocked ? (
          drawerContent
        ) : (
          <motion.div
            className="side-drawer-overlay"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.2 }}
            onClick={onClose}
          >
            {drawerContent}
          </motion.div>
        )
      )}
    </AnimatePresence>,
    document.body,
  );
}
