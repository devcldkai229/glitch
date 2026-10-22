"use client";

import { useEffect, useRef, useState } from "react";
import { useReducedMotion } from "motion/react";

import WorldMap from "@/components/ui/world-map";
import { illustrativeMapDots } from "@/data/landing/global-connections";

export function GlobalConnectionSection() {
  const reduced = useReducedMotion();
  const sectionRef = useRef<HTMLElement>(null);
  const [inView, setInView] = useState(false);

  useEffect(() => {
    const el = sectionRef.current;
    if (!el) return;
    const io = new IntersectionObserver(
      ([entry]) => setInView(entry.isIntersecting),
      { rootMargin: "200px 0px", threshold: 0 },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);

  return (
    <section
      ref={sectionRef}
      id="global"
      className="relative scroll-mt-20 overflow-hidden border-t border-glitch-border/60 py-24 sm:py-32"
      aria-labelledby="global-heading"
    >
      <div className="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        <div className="mx-auto max-w-2xl text-center">
          <h2
            id="global-heading"
            className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl md:text-5xl"
          >
            Great communities know no borders.
          </h2>
          <p className="mt-5 text-base leading-relaxed text-glitch-muted sm:text-lg">
            A shared interest can start anywhere. The right conversation can
            bring people together from everywhere.
          </p>
          <p className="mt-4 text-xs text-glitch-muted/80">
            Markers and arcs are illustrative — not live user activity.
          </p>
        </div>

        <div
          className="relative mt-14 min-h-[220px] sm:mt-16"
          aria-hidden
        >
          {inView ? (
            <WorldMap
              dots={illustrativeMapDots}
              lineColor="#7eb6ff"
              className="rounded-xl border border-glitch-border/40 bg-[#0e1218]/60 p-3 sm:p-4"
              reduceMotion={!!reduced}
            />
          ) : (
            <div className="aspect-[2/1] w-full rounded-xl border border-glitch-border/40 bg-[#0e1218]/60" />
          )}
        </div>
      </div>
    </section>
  );
}
