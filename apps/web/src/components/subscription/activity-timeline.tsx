"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { History } from "lucide-react";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { bffKeys } from "@/lib/bff/query-keys";
import { listTransitions, type Scope } from "@/lib/subscription/api";
import type { BillingWire } from "@/lib/subscription/live";

/** Every status change of the current subscription (Subscription transitions endpoint). */
export function ActivityTimeline({ scope }: { scope: Scope }) {
  const t = useT();
  const fmt = useFormat();
  const billing = useQuery({
    queryKey: bffKeys.billing(scope.type, scope.id),
    queryFn: ({ signal }) =>
      bffFetch<BillingWire>(`/api/bff/billing?scope=${scope.type}${scope.id ? `&id=${scope.id}` : ""}`, { signal }),
    staleTime: 60_000,
  });
  const subscriptionId = billing.data?.overview.subscription?.id;
  const q = useInfiniteQuery({
    queryKey: ["subscription", "transitions", subscriptionId ?? ""],
    queryFn: ({ pageParam, signal }) => listTransitions(subscriptionId!, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
    enabled: Boolean(subscriptionId),
    staleTime: 30_000,
  });

  const empty = (
    <EmptyState icon={History} title={t("billingPages.activity.empty")} description={t("billingPages.activity.emptyBody")} />
  );
  if (billing.isPending) return <ListSkeleton rows={4} avatar={false} />;
  if (billing.isError) {
    return (
      <ErrorState title={t("billingPages.activity.failed")} description={t("states.errorBody")} onRetry={() => void billing.refetch()} />
    );
  }
  if (!subscriptionId) return empty;
  if (q.isPending) return <ListSkeleton rows={4} avatar={false} />;
  if (q.isError) {
    return <ErrorState title={t("billingPages.activity.failed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />;
  }
  const items = q.data.pages.flatMap((p) => p.items);
  if (items.length === 0) return empty;

  const status = (s: string) => t(`billingPages.activity.status.${s}`);

  return (
    <section className="space-y-4">
      <div>
        <h2 className="font-display text-lg font-semibold text-glitch-text">{t("billingPages.activity.title")}</h2>
        <p className="text-sm text-glitch-muted">{t("billingPages.activity.subtitle")}</p>
      </div>
      <ol className="space-y-0 border-l border-glitch-border/70 pl-5">
        {items.map((it) => (
          <li key={it.id} className="relative pb-5 last:pb-0">
            <span aria-hidden className="absolute top-1.5 -left-[25px] size-2.5 rounded-full bg-glitch-accent ring-4 ring-glitch-bg" />
            <p className="text-sm font-medium text-glitch-text">
              {t(`billingPages.activity.cause.${it.cause}`)}
              <span className="ml-2 font-normal text-glitch-muted">
                {it.from_status
                  ? t("billingPages.activity.change", { from: status(it.from_status), to: status(it.to_status) })
                  : t("billingPages.activity.started", { to: status(it.to_status) })}
              </span>
            </p>
            <p className="text-xs text-glitch-muted">
              {fmt.dateTime(it.effective_at)} · {it.actor_id ? t("billingPages.activity.by") : t("billingPages.activity.byAuto")}
            </p>
          </li>
        ))}
      </ol>
      {q.hasNextPage ? (
        <Button variant="outline" size="sm" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
          {q.isFetchingNextPage ? t("common.loading") : t("billingPages.activity.loadMore")}
        </Button>
      ) : null}
    </section>
  );
}
