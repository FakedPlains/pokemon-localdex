import { useCallback, useEffect, useState } from "react";
import { useBoxStore } from "../../hooks/useBoxStore";
import { getBox } from "../../utils/teamStorage.js";
import { BOX_CHANGED_EVENT } from "../../utils/boxFly.ts";
import BoxFab from "./BoxFab";
import BoxDrawer from "./BoxDrawer";
import BoxFlyLayer from "./BoxFlyLayer";

export default function BoxHost() {
  const { box, count } = useBoxStore();
  const [open, setOpen] = useState(false);
  const [bouncing, setBouncing] = useState(false);
  const [highlightId, setHighlightId] = useState<string | null>(null);

  const bounce = useCallback(() => {
    setBouncing(true);
    window.setTimeout(() => setBouncing(false), 420);
  }, []);

  useEffect(() => {
    const onChanged = () => {
      const latest = getBox().at(-1);
      if (latest?.configId) setHighlightId(String(latest.configId));
    };
    window.addEventListener(BOX_CHANGED_EVENT, onChanged);
    return () => window.removeEventListener(BOX_CHANGED_EVENT, onChanged);
  }, []);

  useEffect(() => {
    if (!highlightId) return;
    const timer = window.setTimeout(() => setHighlightId(null), 1800);
    return () => window.clearTimeout(timer);
  }, [highlightId]);

  return (
    <>
      <BoxFab count={count} bouncing={bouncing} onClick={() => setOpen(true)} />
      <BoxDrawer open={open} onClose={() => setOpen(false)} box={box} highlightId={highlightId} />
      <BoxFlyLayer onArrive={bounce} />
    </>
  );
}
