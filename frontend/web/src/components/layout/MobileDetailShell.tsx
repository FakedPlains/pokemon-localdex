import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import HamburgerButton from "./HamburgerButton";
import SideDrawer from "./SideDrawer";

interface MobileDetailShellProps {
  title: string;
  subtitle?: string;
  onClose: () => void;
  listTitle?: string;
  listContent?: ReactNode;
  children?: ReactNode;
}

export default function MobileDetailShell({
  title,
  subtitle,
  onClose,
  listTitle = "列表",
  listContent,
  children,
}: MobileDetailShellProps) {
  const [listOpen, setListOpen] = useState(false);

  useEffect(() => {
    document.body.classList.add("is-mobile-detail");
    window.scrollTo(0, 0);
    return () => document.body.classList.remove("is-mobile-detail");
  }, []);

  useEffect(() => {
    window.scrollTo(0, 0);
    setListOpen(false);
  }, [title]);

  return (
    <div className="mobile-detail-shell">
      <header className="mobile-detail-header">
        {listContent ? (
          <HamburgerButton
            onClick={() => setListOpen(true)}
            label={`打开${listTitle}`}
            expanded={listOpen}
          />
        ) : (
          <span className="mobile-detail-header-spacer" />
        )}
        <div className="mobile-detail-heading">
          <strong className="mobile-detail-title">{title}</strong>
          {subtitle && <span className="mobile-detail-subtitle">{subtitle}</span>}
        </div>
        <button type="button" className="mobile-detail-close" onClick={onClose} aria-label="返回列表">
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
            <line x1="4" y1="4" x2="14" y2="14" />
            <line x1="14" y1="4" x2="4" y2="14" />
          </svg>
        </button>
      </header>
      <div className="mobile-detail-body">{children}</div>
      {listContent && (
        <SideDrawer
          open={listOpen}
          onClose={() => setListOpen(false)}
          side="left"
          title={listTitle}
          width="min(340px, 88vw)"
        >
          <div className="mobile-detail-list">{listContent}</div>
        </SideDrawer>
      )}
    </div>
  );
}
