interface BoxFabProps {
  count: number;
  bouncing?: boolean;
  active?: boolean;
  onClick: () => void;
}

export default function BoxFab({ count, bouncing = false, active = false, onClick }: BoxFabProps) {
  return (
    <button
      type="button"
      className={`box-fab${bouncing ? " box-fab-bounce" : ""}${active ? " box-fab-active" : ""}`}
      onClick={onClick}
      title={active ? "收起宝可梦盒子" : "打开宝可梦盒子"}
      aria-label={`宝可梦盒子，${count} 个配置`}
      aria-expanded={active}
    >
      <svg width="22" height="22" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
        <rect x="2" y="4" width="12" height="10" rx="1.5" />
        <path d="M2 7h12" />
        <path d="M6 4V2.5A.5.5 0 0 1 6.5 2h3a.5.5 0 0 1 .5.5V4" />
      </svg>
      {count > 0 && <span className="box-fab-badge">{count > 99 ? "99+" : count}</span>}
    </button>
  );
}
