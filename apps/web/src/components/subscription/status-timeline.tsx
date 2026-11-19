"use client";

import type { SubscriptionTransition } from "@/data/subscription/types";
import { formatIsoDate } from "@/lib/subscription/format";

const CAUSE_LABEL: Record<SubscriptionTransition["cause"], string> = {
  RENEWAL: "Renewal",
  CANCEL: "Cancel",
  PAYMENT: "Payment",
  UPGRADE: "Upgrade",
  DOWNGRADE: "Downgrade",
  TRIAL_END: "Trial",
};

export function StatusTimeline({
  transitions,
}: {
  transitions: SubscriptionTransition[];
}) {
  const sorted = [...transitions].sort((a, b) =>
    b.effectiveAt.localeCompare(a.effectiveAt),
  );

  if (sorted.length === 0) {
    return (
      <p className="text-sm text-glitch-muted">
        No lifecycle events in this preview scenario yet.
      </p>
    );
  }

  return (
    <ol className="relative space-y-4 border-l border-glitch-border/70 pl-4">
      {sorted.map((t) => (
        <li key={t.id} className="relative">
          <span
            aria-hidden
            className="absolute top-1.5 -left-[1.28rem] size-2.5 rounded-full bg-glitch-accent/80 ring-4 ring-glitch-bg"
          />
          <p className="text-sm text-glitch-text">
            {t.fromStatus} → {t.toStatus}
          </p>
          <p className="text-[11px] text-glitch-muted">
            {CAUSE_LABEL[t.cause]} · {formatIsoDate(t.effectiveAt)}
          </p>
        </li>
      ))}
    </ol>
  );
}
