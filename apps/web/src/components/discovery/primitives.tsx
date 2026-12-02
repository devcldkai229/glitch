"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ChevronLeft, ChevronRight, type LucideIcon } from "lucide-react";

import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

/** Section heading with an optional "see all" link; `id` labels the section. */
export function SectionHeader({
  id,
  icon: Icon,
  title,
  subtitle,
  href,
  action,
}: {
  id: string;
  icon?: LucideIcon;
  title: string;
  subtitle?: string;
  href?: string;
  action?: ReactNode;
}) {
  const t = useT();
  return (
    <div className="mb-4 flex items-end justify-between gap-4">
      <div className="min-w-0">
        <h2 id={id} className="flex items-center gap-2 font-display text-lg font-semibold tracking-tight text-glitch-text sm:text-xl">
          {Icon ? <Icon className="size-[18px] shrink-0 text-glitch-accent" aria-hidden /> : null}
          {title}
        </h2>
        {subtitle ? <p className="mt-1 text-sm text-glitch-muted">{subtitle}</p> : null}
      </div>
      {action}
      {href ? (
        <Link
          href={href}
          className="shrink-0 rounded-md text-sm font-medium text-glitch-accent hover:underline focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
        >
          {t("common.seeAll")}
        </Link>
      ) : null}
    </div>
  );
}

/** A labelled page section. */
export function Section({ id, children, className }: { id: string; children: ReactNode; className?: string }) {
  return (
    <section aria-labelledby={id} className={cn("min-w-0", className)}>
      {children}
    </section>
  );
}

/**
 * Horizontal shelf: scroll-snap on touch, arrow buttons on wide screens,
 * arrow keys when focused. Items keep their own width (`itemClass`).
 */
export function Shelf({ label, children, itemClass = "w-[78vw] sm:w-72" }: { label: string; children: ReactNode[]; itemClass?: string }) {
  const t = useT();
  const ref = useRef<HTMLUListElement>(null);
  const [edges, setEdges] = useState({ start: true, end: false });
  const update = useCallback(() => {
    const el = ref.current;
    if (!el) return;
    setEdges({ start: el.scrollLeft <= 4, end: el.scrollLeft + el.clientWidth >= el.scrollWidth - 4 });
  }, []);
  useEffect(() => {
    update();
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [update, children.length]);
  const page = (dir: 1 | -1) => {
    const el = ref.current;
    if (!el) return;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollBy({ left: dir * el.clientWidth * 0.85, behavior: reduce ? "auto" : "smooth" });
  };
  return (
    <div className="group/shelf relative">
      <ul
        ref={ref}
        aria-label={label}
        tabIndex={0}
        onScroll={update}
        onKeyDown={(e) => {
          if (e.key === "ArrowRight") page(1);
          if (e.key === "ArrowLeft") page(-1);
        }}
        className="shelf-scroll -mx-4 flex snap-x snap-mandatory scroll-px-4 gap-3 overflow-x-auto px-4 pb-2 focus-visible:outline-none sm:-mx-6 sm:scroll-px-6 sm:px-6 lg:mx-0 lg:scroll-px-0 lg:px-0"
      >
        {children.map((c, i) => (
          <li key={i} className={cn("shrink-0 snap-start", itemClass)}>
            {c}
          </li>
        ))}
      </ul>
      {!edges.start ? (
        <button
          type="button"
          onClick={() => page(-1)}
          aria-label={t("discovery.prev")}
          className="absolute top-1/2 -left-4 hidden size-9 -translate-y-1/2 place-items-center rounded-full bg-glitch-surface text-glitch-text shadow-lg ring-1 ring-glitch-border transition hover:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent lg:grid"
        >
          <ChevronLeft className="size-4" aria-hidden />
        </button>
      ) : null}
      {!edges.end ? (
        <button
          type="button"
          onClick={() => page(1)}
          aria-label={t("discovery.next")}
          className="absolute top-1/2 -right-4 hidden size-9 -translate-y-1/2 place-items-center rounded-full bg-glitch-surface text-glitch-text shadow-lg ring-1 ring-glitch-border transition hover:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent lg:grid"
        >
          <ChevronRight className="size-4" aria-hidden />
        </button>
      ) : null}
    </div>
  );
}

/** Placeholder block for one section while its data loads. */
export function SectionSkeleton({ rows = 1, tall = false }: { rows?: number; tall?: boolean }) {
  return (
    <div className="space-y-3" aria-hidden>
      <div className="h-5 w-48 animate-pulse rounded bg-glitch-surface-2 motion-reduce:animate-none" />
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex gap-3 overflow-hidden">
          {Array.from({ length: 4 }, (_, j) => (
            <div
              key={j}
              className={cn("w-72 shrink-0 animate-pulse rounded-2xl bg-glitch-surface motion-reduce:animate-none", tall ? "h-64" : "h-40")}
            />
          ))}
        </div>
      ))}
    </div>
  );
}

/** Small dot that pulses (static under reduced motion / during a call). */
export function LiveDot({ className }: { className?: string }) {
  return (
    <span className={cn("relative inline-flex size-2", className)} aria-hidden>
      <span className="live-dot absolute inset-0 rounded-full bg-glitch-danger" />
    </span>
  );
}

/** Notice shown when some sources failed: the rest of the page still works. */
export function DegradedNote({ sources, onRetry }: { sources: string[]; onRetry: () => void }) {
  const t = useT();
  if (sources.length === 0) return null;
  return (
    <p role="status" className="flex flex-wrap items-center gap-2 rounded-xl border border-glitch-warning/30 bg-glitch-warning/5 px-3 py-2 text-xs text-glitch-muted">
      {t("discovery.degraded", { n: sources.length })}
      <button type="button" onClick={onRetry} className="font-medium text-glitch-accent hover:underline focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none">
        {t("common.retry")}
      </button>
    </p>
  );
}
