"use client";

import { useQuery } from "@tanstack/react-query";
import { Gauge } from "lucide-react";

import { UsageMeter } from "@/components/common/layout";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { useFormat, useT } from "@/i18n/provider";
import { getUsage, type Scope } from "@/lib/subscription/api";
import { featureLabel } from "@/lib/subscription/live";

/** Metered usage for the current period (Subscription #11). */
export function UsagePanel({ scope }: { scope: Scope }) {
  const t = useT();
  const fmt = useFormat();
  const q = useQuery({
    queryKey: ["subscription", "usage", scope.type, scope.id ?? ""],
    queryFn: ({ signal }) => getUsage(scope, signal),
    staleTime: 30_000,
  });

  if (q.isPending) return <ListSkeleton rows={3} avatar={false} />;
  if (q.isError) {
    return <ErrorState title={t("billingPages.usage.failed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />;
  }
  const items = q.data.items;

  return (
    <section className="space-y-4">
      <div>
        <h2 className="font-display text-lg font-semibold text-glitch-text">{t("billingPages.usage.title")}</h2>
        <p className="text-sm text-glitch-muted">{t("billingPages.usage.subtitle", { date: fmt.date(q.data.reset_at) })}</p>
      </div>
      {items.length === 0 ? (
        <EmptyState icon={Gauge} title={t("billingPages.usage.empty")} description={t("billingPages.usage.emptyBody")} />
      ) : (
        <div className="space-y-5 rounded-2xl border border-glitch-border/70 bg-glitch-surface p-5">
          {items.map((u) => (
            <div key={u.feature} className="space-y-1">
              <UsageMeter label={featureLabel(u.feature)} used={u.consumed + u.reserved} limit={u.limit} />
              {u.reserved > 0 ? (
                <p className="text-xs text-glitch-muted">{t("billingPages.usage.reserved", { n: fmt.number(u.reserved) })}</p>
              ) : null}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
