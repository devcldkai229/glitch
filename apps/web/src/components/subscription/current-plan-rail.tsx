"use client";

import { StatusBadge } from "@/components/community/status-badge";
import type { SubscriptionStatus } from "@/data/subscription/types";
import { formatIsoDate, formatMinorCurrency } from "@/lib/subscription/format";
import { cn } from "@/lib/utils";

export function CurrentPlanRail({
  planName,
  status,
  priceMinor,
  currency,
  periodEnd,
  trialEnd,
  cancelAtPeriodEnd,
  source,
  className,
}: {
  planName: string;
  status: SubscriptionStatus | "FREE";
  priceMinor?: number;
  currency?: string;
  periodEnd?: string | null;
  trialEnd?: string | null;
  cancelAtPeriodEnd?: boolean;
  source?: "FREE_DEFAULT" | "SNAPSHOT";
  className?: string;
}) {
  const tone =
    status === "ACTIVE" || status === "TRIALING"
      ? "ok"
      : status === "PAST_DUE" || status === "GRACE"
        ? "warn"
        : status === "EXPIRED" || status === "CANCELED"
          ? "danger"
          : "neutral";

  return (
    <div
      className={cn(
        "relative overflow-hidden rounded-2xl border border-glitch-border/70 bg-gradient-to-br from-glitch-surface to-glitch-bg px-5 py-6",
        className,
      )}
    >
      <div className="absolute inset-y-0 left-0 w-1 bg-glitch-accent/80" aria-hidden />
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-[11px] text-glitch-muted">Current plan</p>
          <p className="font-display mt-1 text-3xl font-semibold tracking-tight text-glitch-text">
            {planName}
          </p>
        </div>
        <StatusBadge tone={tone}>{status}</StatusBadge>
      </div>
      <dl className="mt-5 grid gap-3 text-sm sm:grid-cols-2">
        {typeof priceMinor === "number" ? (
          <div>
            <dt className="text-[11px] text-glitch-muted">Demo price</dt>
            <dd className="text-glitch-text">
              {formatMinorCurrency(priceMinor, currency ?? "USD")}
              <span className="ml-1 text-[11px] text-glitch-muted">
                / mo · not final
              </span>
            </dd>
          </div>
        ) : null}
        {trialEnd ? (
          <div>
            <dt className="text-[11px] text-glitch-muted">Trial ends</dt>
            <dd className="text-glitch-text">{formatIsoDate(trialEnd)}</dd>
          </div>
        ) : null}
        {periodEnd ? (
          <div>
            <dt className="text-[11px] text-glitch-muted">
              {cancelAtPeriodEnd ? "Ends" : "Renews"}
            </dt>
            <dd className="text-glitch-text">{formatIsoDate(periodEnd)}</dd>
          </div>
        ) : null}
        {source ? (
          <div>
            <dt className="text-[11px] text-glitch-muted">Entitlement source</dt>
            <dd className="font-mono text-[12px] text-glitch-muted">{source}</dd>
          </div>
        ) : null}
      </dl>
      {cancelAtPeriodEnd ? (
        <p className="mt-4 text-xs text-amber-200/90">
          Cancellation scheduled at period end — access continues until then
          (preview).
        </p>
      ) : null}
      {status === "EXPIRED" ? (
        <p className="mt-4 text-xs text-red-200/90">
          Subscription expired — entitlements fell back to Free defaults in this
          preview. Paid features stay locked until a new plan is active.
        </p>
      ) : null}
    </div>
  );
}
