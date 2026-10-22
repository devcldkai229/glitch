"use client";

import dynamic from "next/dynamic";
import { useEffect, useRef, useState } from "react";
import { useReducedMotion } from "motion/react";

const BackgroundCubesGrid = dynamic(
  () =>
    import("@/components/ui/background-cubes-grid").then(
      (m) => m.BackgroundCubesGrid,
    ),
  { ssr: false },
);

const staticFallback =
  "absolute inset-0 bg-[radial-gradient(ellipse_at_center,#14181F_0%,#0B0D10_70%)]";

export function HeroCubesBackground() {
  const reduced = useReducedMotion();
  const hostRef = useRef<HTMLDivElement>(null);
  const [inView, setInView] = useState(true);

  useEffect(() => {
    if (reduced) return;
    const el = hostRef.current;
    if (!el) return;

    const io = new IntersectionObserver(
      ([entry]) => setInView(entry.isIntersecting),
      { rootMargin: "120px 0px", threshold: 0 },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [reduced]);

  if (reduced) {
    return <div className={staticFallback} aria-hidden />;
  }

  return (
    <div ref={hostRef} className="absolute inset-0" aria-hidden>
      {inView ? (
        <BackgroundCubesGrid
          topColor="#1a1f28"
          leftColor="#12161c"
          rightColor="#0e1218"
          glowColor="#7eb6ff"
          amplitude={0.45}
          glow={0.35}
          cellSize={140}
          idleRipples
        />
      ) : (
        <div className={staticFallback} />
      )}
    </div>
  );
}
