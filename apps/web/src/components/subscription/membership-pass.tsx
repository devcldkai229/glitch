"use client";

import { cn } from "@/lib/utils";

/** Personal membership identity object — not a bank card or NFT. */
export function MembershipPass({
  planName,
  handle = "novachen",
  displayName = "Nova Chen",
  className,
}: {
  planName: string;
  handle?: string;
  displayName?: string;
  className?: string;
}) {
  const isPlus = planName.toLowerCase().includes("plus");

  return (
    <div
      className={cn(
        "relative overflow-hidden rounded-2xl border border-glitch-border/70",
        "bg-gradient-to-br from-glitch-surface via-glitch-surface to-glitch-bg",
        "p-5 sm:p-6",
        "shadow-[inset_0_1px_0_rgba(255,255,255,0.06)]",
        className,
      )}
    >
      <div
        aria-hidden
        className="pointer-events-none absolute -top-16 -right-10 size-48 rounded-full bg-glitch-accent/10 blur-3xl"
      />
      <div
        aria-hidden
        className="pointer-events-none absolute bottom-0 left-0 h-px w-full bg-gradient-to-r from-transparent via-glitch-accent/35 to-transparent"
      />

      <div className="relative flex items-start justify-between gap-3">
        <div>
          <p className="text-[10px] tracking-[0.16em] text-glitch-muted uppercase">
            GLITCH · Personal
          </p>
          <p className="font-display mt-2 text-xl font-semibold text-glitch-text">
            {displayName}
          </p>
          <p className="mt-0.5 text-sm text-glitch-muted">@{handle}</p>
        </div>
        <span
          className={cn(
            "rounded-lg px-2.5 py-1 text-[11px] font-medium",
            isPlus
              ? "bg-glitch-accent/20 text-glitch-accent"
              : "bg-glitch-surface text-glitch-muted",
          )}
        >
          {planName}
        </span>
      </div>

      <p className="relative mt-8 max-w-sm text-[13px] leading-relaxed text-glitch-muted">
        {isPlus
          ? "More room to host the communities you care about — separate from any Community Pro plan."
          : "Start with Free. Upgrade when you need more owned communities."}
      </p>

      <div className="relative mt-6 flex items-center justify-between border-t border-glitch-border/50 pt-4 text-[11px] text-glitch-muted">
        <span>Membership Studio · local preview</span>
        <span className="tabular-nums text-glitch-text/70">
          {isPlus ? "50" : "5"} owned max
        </span>
      </div>
    </div>
  );
}
