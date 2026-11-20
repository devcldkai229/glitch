"use client";

import Link from "next/link";
import { useInfiniteQuery } from "@tanstack/react-query";
import { ReceiptText } from "lucide-react";

import { EmptyState, ErrorState, ListSkeleton } from "@/components/common/states";
import { StatusBadge } from "@/components/community/status-badge";
import { Button } from "@/components/ui/button";
import { useFormat, useT } from "@/i18n/provider";
import { listInvoices, type Scope } from "@/lib/subscription/api";
import { money } from "@/lib/subscription/live";

const TONE = { PAID: "ok", ISSUED: "warn", VOID: "neutral", DRAFT: "neutral" } as const;

/** Paged invoice history (Subscription #9). `base` is the billing root, e.g. /app/profile/settings/membership. */
export function InvoiceList({ scope, base }: { scope: Scope; base: string }) {
  const t = useT();
  const fmt = useFormat();
  const q = useInfiniteQuery({
    queryKey: ["subscription", "invoices", scope.type, scope.id ?? ""],
    queryFn: ({ pageParam, signal }) => listInvoices(scope, pageParam, signal),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
    staleTime: 30_000,
  });

  if (q.isPending) return <ListSkeleton rows={4} avatar={false} />;
  if (q.isError) {
    return (
      <ErrorState title={t("billingPages.invoices.failed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />
    );
  }
  const items = q.data.pages.flatMap((p) => p.items);
  if (items.length === 0) {
    return <EmptyState icon={ReceiptText} title={t("billingPages.invoices.empty")} description={t("billingPages.invoices.emptyBody")} />;
  }

  return (
    <div className="space-y-4">
      <ul className="divide-y divide-glitch-border/60 overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface">
        {items.map((i) => (
          <li key={i.id}>
            <Link
              href={`${base}/invoices/${i.id}`}
              className="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3.5 hover:bg-glitch-surface-2/40 focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
            >
              <span className="font-mono text-xs text-glitch-text">{i.number}</span>
              <span className="text-xs text-glitch-muted">
                {t("billingPages.invoices.period", { from: fmt.date(i.period_start), to: fmt.date(i.period_end) })}
              </span>
              <span className="ml-auto flex items-center gap-3">
                <span className="text-sm font-medium tabular-nums text-glitch-text">{money(i.total_minor, i.currency)}</span>
                <StatusBadge tone={TONE[i.status]}>{t(`billing.invoiceStatus.${i.status}`)}</StatusBadge>
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {q.hasNextPage ? (
        <div className="flex justify-center">
          <Button variant="outline" size="sm" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
            {q.isFetchingNextPage ? t("common.loading") : t("billingPages.invoices.loadMore")}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
