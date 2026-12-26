interface HamburgerButtonProps {
  onClick: () => void;
  label?: string;
  expanded?: boolean;
  className?: string;
}

export default function HamburgerButton({
  onClick,
  label = "打开菜单",
  expanded = false,
  className = "",
}: HamburgerButtonProps) {
  return (
    <button
      type="button"
      className={`nav-hamburger-btn${className ? ` ${className}` : ""}`}
      onClick={onClick}
      aria-label={label}
      aria-expanded={expanded}
    >
      <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
        <line x1="3" y1="5" x2="15" y2="5" />
        <line x1="3" y1="9" x2="15" y2="9" />
        <line x1="3" y1="13" x2="15" y2="13" />
      </svg>
    </button>
  );
}
