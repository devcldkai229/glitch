"use client";

import type { LucideIcon } from "lucide-react";
import { AlertTriangle, RotateCw } from "lucide-react";
import type { ReactNode } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

/** Friendly empty state: icon in a soft tile, one title, one line, one action. */
export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
  className,
  compact = false,
}: {
  icon: LucideIcon;
  title: string;
  description?: string;
  action?: ReactNode;
  className?: string;
  compact?: boolean;
}) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center text-center",
        compact ? "gap-2 px-4 py-8" : "gap-3 px-6 py-14",
        className,
      )}
    >
      <span
        aria-hidden
        className={cn(
          "grid place-items-center rounded-2xl bg-glitch-accent/10 text-glitch-accent ring-1 ring-glitch-accent/20",
          compact ? "size-10" : "size-14",
        )}
      >
        <Icon className={compact ? "size-5" : "size-7"} />
      </span>
      <div className="space-y-1">
        <p className={cn("font-display font-semibold text-glitch-text", compact ? "text-sm" : "text-base")}>{title}</p>
        {description ? <p className="mx-auto max-w-sm text-sm text-glitch-muted">{description}</p> : null}
      </div>
      {action ? <div className="pt-1">{action}</div> : null}
    </div>
  );
}

/** Error state with retry; never replaces more than its own panel. */
export function ErrorState({
  title,
  description,
  onRetry,
  className,
  compact = false,
}: {
  title?: string;
  description?: string;
  onRetry?: () => void;
  className?: string;
  compact?: boolean;
}) {
  const t = useT();
  return (
    <div
      role="alert"
      className={cn(
        "flex flex-col items-center justify-center gap-3 text-center",
        compact ? "px-4 py-6" : "px-6 py-12",
        className,
      )}
    >
      <span aria-hidden className="grid size-11 place-items-center rounded-2xl bg-glitch-danger/10 text-glitch-danger">
        <AlertTriangle className="size-5" />
      </span>
      <div className="space-y-1">
        <p className="text-sm font-semibold text-glitch-text">{title ?? t("states.errorTitle")}</p>
        <p className="text-sm text-glitch-muted">{description ?? t("states.errorBody")}</p>
      </div>
      {onRetry ? (
        <Button variant="outline" size="sm" onClick={onRetry}>
          <RotateCw /> {t("common.retry")}
        </Button>
      ) : null}
    </div>
  );
}

/** List skeleton: avatar + two text lines per row. */
export function ListSkeleton({ rows = 5, avatar = true }: { rows?: number; avatar?: boolean }) {
  const t = useT();
  return (
    <div className="space-y-3" aria-busy="true" aria-label={t("common.loading")}>
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-center gap-3">
          {avatar ? <Skeleton className="size-9 shrink-0 rounded-full" /> : null}
          <div className="flex-1 space-y-2">
            <Skeleton className="h-3.5" style={{ width: `${45 + ((i * 17) % 40)}%` }} />
            <Skeleton className="h-3 w-3/4 opacity-60" />
          </div>
        </div>
      ))}
    </div>
  );
}

/** Card-grid skeleton. */
export function CardsSkeleton({ count = 3 }: { count?: number }) {
  const t = useT();
  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" aria-busy="true" aria-label={t("common.loading")}>
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="space-y-3 rounded-2xl border border-glitch-border/60 p-5">
          <Skeleton className="h-4 w-1/3" />
          <Skeleton className="h-8 w-1/2" />
          <Skeleton className="h-3 w-full" />
          <Skeleton className="h-3 w-4/5" />
        </div>
      ))}
    </div>
  );
}

/** Page-level loading placeholder (Suspense fallbacks): header + content blocks. */
export function PageSkeleton() {
  const t = useT();
  return (
    <div className="mx-auto w-full max-w-4xl space-y-6 p-6" aria-busy="true" aria-label={t("common.loading")}>
      <div className="flex items-center gap-4">
        <Skeleton className="size-11 rounded-2xl" />
        <div className="flex-1 space-y-2">
          <Skeleton className="h-5 w-48" />
          <Skeleton className="h-3.5 w-72 opacity-60" />
        </div>
      </div>
      <div className="space-y-3 rounded-2xl border border-glitch-border/60 p-5">
        <ListSkeleton rows={4} />
      </div>
    </div>
  );
}
