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
    <header className={cn("space-y-4", className)}>
      {eyebrow ? (
        <p className="text-[11px] tracking-[0.14em] text-glitch-muted uppercase">
          {eyebrow}
        </p>
      ) : null}
      <h1 className="font-display max-w-3xl text-3xl leading-[1.15] font-semibold text-balance text-glitch-text sm:text-4xl">
        {title}
      </h1>
      {lead ? (
        <p className="max-w-2xl text-[15px] leading-relaxed text-glitch-muted">
          {lead}
        </p>
      ) : null}
      {children}
    </header>
  );
}
