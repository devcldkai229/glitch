"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";

import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

const FADE = 32;

/**
 * A horizontally scrolling row of chips that shows it continues: the cut
 * edge fades out and an arrow appears on that side (wide screens). Touch and
 * wheel scrolling work as before; arrows are extra, not the only way.
 */
export function ChipRow({ children, className, ...rest }: { children: ReactNode; className?: string } & React.HTMLAttributes<HTMLDivElement>) {
  const t = useT();
  const [el, setEl] = useState<HTMLDivElement | null>(null);
  const [edge, setEdge] = useState({ left: false, right: false });
  const measure = useCallback(() => {
    if (!el) return;
    setEdge({ left: el.scrollLeft > 2, right: el.scrollLeft + el.clientWidth < el.scrollWidth - 2 });
  }, [el]);
  useEffect(() => {
    if (!el) return;
    // ResizeObserver reports once on observe, which gives the first measure.
    el.addEventListener("scroll", measure, { passive: true });
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => {
      el.removeEventListener("scroll", measure);
      ro.disconnect();
    };
  }, [el, measure]);
  const move = (d: number) =>
    el?.scrollBy({ left: d * el.clientWidth * 0.7, behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  const mask = `linear-gradient(to right, ${edge.left ? "transparent" : "#000"} 0, #000 ${edge.left ? FADE : 0}px, #000 calc(100% - ${edge.right ? FADE : 0}px), ${edge.right ? "transparent" : "#000"} 100%)`;
  const arrow = "absolute top-1/2 hidden size-8 -translate-y-1/2 place-items-center rounded-full bg-glitch-surface-2 text-glitch-text shadow ring-1 ring-glitch-border hover:bg-glitch-surface sm:grid";
  return (
    <div className="relative">
      <div ref={setEl} {...rest} className={cn("shelf-scroll flex gap-2 overflow-x-auto", className)} style={{ maskImage: mask, WebkitMaskImage: mask }}>
        {children}
      </div>
      {edge.left ? (
        <button type="button" tabIndex={-1} onClick={() => move(-1)} aria-label={t("live.discover.scrollPrev")} className={cn(arrow, "-left-1")} data-testid="chip-row-prev">
          <ChevronLeft className="size-4" aria-hidden />
        </button>
      ) : null}
      {edge.right ? (
        <button type="button" tabIndex={-1} onClick={() => move(1)} aria-label={t("live.discover.scrollNext")} className={cn(arrow, "-right-1")} data-testid="chip-row-next">
          <ChevronRight className="size-4" aria-hidden />
        </button>
      ) : null}
    </div>
  );
}
