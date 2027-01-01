import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { AnimatePresence, motion } from "framer-motion";
import ExternalImage from "../ExternalImage.tsx";
import { BOX_FLY_EVENT, prefersReducedMotion, type BoxFlyDetail } from "../../utils/boxFly.ts";

interface FlyItem {
  id: number;
  imageUrl?: string;
  from: { x: number; y: number };
  to: { x: number; y: number };
  toSelector: string;
}

export default function BoxFlyLayer({ onArrive }: { onArrive?: (toSelector: string) => void }) {
  const [flies, setFlies] = useState<FlyItem[]>([]);

  useEffect(() => {
    const handler = (event: Event) => {
      const detail = (event as CustomEvent<BoxFlyDetail>).detail || {};
      const toSelector = detail.toSelector || ".box-fab";
      if (prefersReducedMotion()) {
        onArrive?.(toSelector);
        return;
      }
      const targetEl = document.querySelector(toSelector);
      const fromRect = detail.fromRect;
      const toRect = detail.toRect || targetEl?.getBoundingClientRect() || null;
      if (!toRect || !fromRect) {
        onArrive?.(toSelector);
        return;
      }
      const item: FlyItem = {
        id: Date.now() + Math.random(),
        imageUrl: detail.imageUrl,
        from: { x: fromRect.left + fromRect.width / 2, y: fromRect.top + fromRect.height / 2 },
        to: { x: toRect.left + toRect.width / 2, y: toRect.top + toRect.height / 2 },
        toSelector,
      };
      setFlies((prev) => [...prev, item]);
    };
    window.addEventListener(BOX_FLY_EVENT, handler);
    return () => window.removeEventListener(BOX_FLY_EVENT, handler);
  }, [onArrive]);

  return createPortal(
    <div className="box-fly-layer" aria-hidden="true">
      <AnimatePresence>
        {flies.map((fly) => (
          <motion.div
            key={fly.id}
            className="box-fly-sprite"
            initial={{ left: fly.from.x, top: fly.from.y, scale: 0.72, opacity: 0.92 }}
            animate={{
              left: [fly.from.x, (fly.from.x + fly.to.x) / 2, fly.to.x],
              top: [fly.from.y, Math.min(fly.from.y, fly.to.y) - 72, fly.to.y],
              scale: [0.72, 1.04, 0.4],
              opacity: [0.95, 1, 0.2],
            }}
            transition={{ duration: 0.48, ease: [0.22, 1, 0.36, 1] }}
            onAnimationComplete={() => {
              setFlies((prev) => prev.filter((item) => item.id !== fly.id));
              onArrive?.(fly.toSelector);
            }}
          >
            {fly.imageUrl
              ? <ExternalImage src={fly.imageUrl} alt="" loading="eager" fallbackText="" />
              : <span className="box-fly-fallback" />}
          </motion.div>
        ))}
      </AnimatePresence>
    </div>,
    document.body,
  );
}
