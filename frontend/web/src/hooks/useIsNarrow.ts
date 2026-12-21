import { useEffect, useState } from "react";

const NARROW_QUERY = "(max-width: 900px)";

function readNarrowMatch(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") {
    return false;
  }
  return window.matchMedia(NARROW_QUERY).matches;
}

/** 视口宽度 ≤ 900px 时为 true，与现有布局折叠断点一致。 */
export function useIsNarrow(): boolean {
  const [isNarrow, setIsNarrow] = useState(readNarrowMatch);

  useEffect(() => {
    const media = window.matchMedia(NARROW_QUERY);
    const onChange = () => setIsNarrow(media.matches);
    onChange();
    media.addEventListener("change", onChange);
    return () => media.removeEventListener("change", onChange);
  }, []);

  return isNarrow;
}
