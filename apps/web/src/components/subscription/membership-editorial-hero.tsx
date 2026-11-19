"use client";

import { cn } from "@/lib/utils";

export function MembershipEditorialHero({
  eyebrow,
  title,
  lead,
  className,
  children,
}: {
  eyebrow?: string;
  title: string;
  lead?: string;
  className?: string;
  children?: React.ReactNode;
}) {
  return (
    <header
      className={cn(
        "relative space-y-4 overflow-hidden rounded-2xl border border-glitch-border/50",
        "bg-gradient-to-br from-glitch-surface via-glitch-surface to-glitch-bg px-5 py-6 sm:px-8 sm:py-8",
        className,
      )}
    >
      <div
        aria-hidden
        className="pointer-events-none absolute -top-24 right-0 size-56 rounded-full bg-glitch-accent/8 blur-3xl"
      />
      <div
        aria-hidden
        className="pointer-events-none absolute bottom-0 left-1/4 h-px w-1/2 bg-gradient-to-r from-transparent via-glitch-border to-transparent"
      />
      <div className="relative">
        {eyebrow ? (
          <p className="text-[11px] tracking-[0.14em] text-glitch-muted uppercase">
            {eyebrow}
          </p>
        ) : null}
        <h1 className="font-display mt-2 max-w-3xl text-3xl leading-[1.15] font-semibold text-balance text-glitch-text sm:text-4xl">
          {title}
        </h1>
        {lead ? (
          <p className="mt-3 max-w-2xl text-[15px] leading-relaxed text-glitch-muted">
            {lead}
          </p>
        ) : null}
        {children}
      </div>
    </header>
  );
}
