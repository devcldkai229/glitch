"use client";

import {
  formatQuota,
  formatStorageMb,
} from "@/lib/subscription/format";
import {
  isExhausted,
  isNearLimit,
  remainingQuota,
  usageRatio,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";

export function UsageMeter({
  label,
  unit,
  consumed,
  reserved,
  hardLimit,
  availability,
  resetLabel,
}: {
  label: string;
  unit: "count" | "mb" | "tokens" | "minutes";
  consumed: number;
  reserved?: number;
  hardLimit: number | null;
  availability?: "ACTIVE" | "PLANNED" | "NOT_METERED" | "UNAVAILABLE";
  resetLabel?: string;
}) {
  const res = reserved ?? 0;
  const ratio = usageRatio(consumed, res, hardLimit);
  const remaining = remainingQuota(consumed, res, hardLimit);
  const near = isNearLimit(consumed, res, hardLimit);
  const exhausted = isExhausted(consumed, res, hardLimit);

  function fmt(n: number) {
    if (unit === "mb") return formatStorageMb(n);
    return formatQuota(n);
  }

  if (availability === "PLANNED" || availability === "UNAVAILABLE") {
    return (
      <div className="rounded-xl border border-glitch-border/50 px-4 py-3">
        <div className="flex items-baseline justify-between gap-2">
          <p className="text-sm text-glitch-text">{label}</p>
          <p className="text-[11px] text-glitch-muted">Planned · not live</p>
        </div>
      </div>
    );
  }

  if (hardLimit === null || availability === "NOT_METERED") {
    return (
      <div className="rounded-xl border border-glitch-border/50 px-4 py-3">
        <p className="text-sm text-glitch-text">{label}</p>
        <p className="mt-1 text-[12px] text-glitch-muted">
          Not yet metered in this preview
        </p>
      </div>
    );
  }

  return (
    <div
      className={cn(
        "rounded-xl border px-4 py-3",
        exhausted
          ? "border-red-400/40 bg-red-500/5"
          : near
            ? "border-amber-400/35 bg-amber-500/5"
            : "border-glitch-border/50",
      )}
    >
      <div className="flex items-baseline justify-between gap-2">
        <p className="text-sm text-glitch-text">{label}</p>
        <p className="text-[12px] text-glitch-muted">
          {fmt(consumed + res)} / {fmt(hardLimit)}
        </p>
      </div>
      <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-glitch-surface">
        <div
          className={cn(
            "h-full rounded-full transition-[width] duration-500",
            exhausted
              ? "bg-red-400"
              : near
                ? "bg-amber-300"
                : "bg-glitch-accent",
          )}
          style={{ width: `${Math.round((ratio ?? 0) * 100)}%` }}
        />
      </div>
      <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[11px] text-glitch-muted">
        <span>Remaining {remaining === null ? "—" : fmt(remaining)}</span>
        {resetLabel ? <span>Resets {resetLabel}</span> : null}
        {exhausted ? <span className="text-red-300">Quota exhausted</span> : null}
        {near && !exhausted ? (
          <span className="text-amber-200">Near limit</span>
        ) : null}
      </div>
      {exhausted ? (
        <p className="mt-2 text-[11px] leading-snug text-red-200/90">
          New actions that need this quota are blocked until usage resets or the
          plan increases capacity (preview).
        </p>
      ) : null}
    </div>
  );
}
