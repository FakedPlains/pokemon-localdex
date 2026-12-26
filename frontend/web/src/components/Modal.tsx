import { useId, useRef } from "react";
import type { ReactNode } from "react";
import { createPortal } from "react-dom";
import { useDialogA11y } from "../hooks/useDialogA11y.ts";

interface ModalProps {
  /** 是否显示弹窗 */
  open: boolean;
  /** 关闭回调 */
  onClose: () => void;
  /** 弹窗标题 */
  title?: string;
  /** 标题栏额外内容 */
  headerExtra?: ReactNode;
  /** 最大宽度（如 "920px"） */
  maxWidth?: string;
  /** 弹窗内容 */
  children?: ReactNode;
}

/**
 * 通用弹窗组件
 * 支持 Escape 关闭、点击遮罩关闭、焦点陷阱/恢复与锁定 body 滚动
 */
export default function Modal({ open, onClose, title, headerExtra, maxWidth, children }: ModalProps) {
  const backdropRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLDivElement>(null);
  const titleId = useId();

  useDialogA11y({ active: open, containerRef: dialogRef, onClose });

  if (!open) return null;

  return createPortal(
    <div
      className="modal-backdrop"
      ref={backdropRef}
      onClick={(e) => {
        if (e.target === backdropRef.current) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="modal-container"
        style={maxWidth ? { maxWidth, width: "96vw" } : undefined}
        role="dialog"
        aria-modal="true"
        aria-labelledby={title ? titleId : undefined}
        aria-label={title ? undefined : "对话框"}
        tabIndex={-1}
      >
        <div className="modal-header">
          <strong id={title ? titleId : undefined} className="modal-title">{title}</strong>
          {headerExtra && <div className="modal-header-extra">{headerExtra}</div>}
          <button type="button" className="modal-close-btn" onClick={onClose} title="关闭" aria-label="关闭">
            <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
              <path d="M4.11 3.05a.75.75 0 0 0-1.06 1.06L6.94 8l-3.89 3.89a.75.75 0 1 0 1.06 1.06L8 9.06l3.89 3.89a.75.75 0 1 0 1.06-1.06L9.06 8l3.89-3.89a.75.75 0 0 0-1.06-1.06L8 6.94 4.11 3.05z" />
            </svg>
          </button>
        </div>
        <div className="modal-body">{children}</div>
      </div>
    </div>,
    document.body
  );
}
