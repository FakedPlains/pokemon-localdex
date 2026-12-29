import { useEffect, useState } from "react";

/**
 * Delays exposing a transient loading/pending flag so fast cache or network responses
 * (< delayMs) never trigger a jarring spinner flash. Clears immediately when inactive.
 */
export function useDelayedLoading(active: boolean, delayMs = 120): boolean {
  const [visible, setVisible] = useState(() => active && delayMs <= 0);

  useEffect(() => {
    if (!active) {
      setVisible(false);
      return;
    }
    if (delayMs <= 0) {
      setVisible(true);
      return;
    }
    const timer = window.setTimeout(() => {
      setVisible(true);
    }, delayMs);
    return () => {
      window.clearTimeout(timer);
    };
  }, [active, delayMs]);

  return visible;
}
