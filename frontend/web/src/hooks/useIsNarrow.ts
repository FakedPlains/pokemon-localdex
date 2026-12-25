import { useEffect, useState } from "react";

const NARROW_QUERY = "(max-width: 900px)";
const DOCK_BOX_QUERY = "(min-width: 1180px)";

function readMatch(query: string): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return false;
  }
  return window.matchMedia(query).matches;
}

function useMediaQuery(query: string): boolean {
  const [matches, setMatches] = useState(() => readMatch(query));

  useEffect(() => {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
      return;
    }
    const media = window.matchMedia(query);
    const onChange = () => setMatches(media.matches);
    onChange();
    media.addEventListener("change", onChange);
    return () => media.removeEventListener("change", onChange);
  }, [query]);

  return matches;
}

/** 视口宽度 ≤ 900px 时为 true，与现有布局折叠断点一致。 */
export function useIsNarrow(): boolean {
  return useMediaQuery(NARROW_QUERY);
}

/** 视口宽度 ≥ 1180px 时允许队伍页三栏停靠盒子；更窄视口自动退回遮罩抽屉避免挤压工作区。 */
export function useCanDockBox(): boolean {
  return useMediaQuery(DOCK_BOX_QUERY);
}
