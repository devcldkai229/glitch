"use client";

import Link from "next/link";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, CreditCard, ReceiptText } from "lucide-react";
import { useState } from "react";

import { EmptyState, ErrorState, PageSkeleton } from "@/components/common/states";
import { StatusBadge } from "@/components/community/status-badge";
import { CheckoutDialog } from "@/components/subscription/checkout-dialog";
import { Button } from "@/components/ui/button";
import { useShell } from "@/hooks/bff/use-shell";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { getInvoice, type Scope } from "@/lib/subscription/api";
import { featureLabel, money } from "@/lib/subscription/live";

const TONE = { PAID: "ok", ISSUED: "warn", VOID: "neutral", DRAFT: "neutral" } as const;

/** One invoice with its line items and, while it is open, a Pay button (Subscription #10). */
export function InvoiceDetail({ invoiceId, scope, backHref }: { invoiceId: string; scope: Scope; backHref: string }) {
  const t = useT();
  const fmt = useFormat();
  const qc = useQueryClient();
  const meId = useShell().data?.me?.id;
  const [paying, setPaying] = useState(false);
  const q = useQuery({
    queryKey: ["subscription", "invoice", invoiceId],
    queryFn: ({ signal }) => getInvoice(invoiceId, signal),
    retry: (n, err) => !(err instanceof BffError && err.status === 404) && n < 1,
  });

  const subscriberId = scope.type === "COMMUNITY" ? scope.id : meId;
  const back = (
    <Link href={backHref} className="inline-flex items-center gap-1.5 text-xs text-glitch-muted hover:text-glitch-text">
      <ArrowLeft className="size-3.5" aria-hidden /> {t("billingPages.invoice.back")}
    </Link>
  );

  if (q.isPending) return <PageSkeleton />;
  if (q.isError) {
    const notFound = q.error instanceof BffError && q.error.status === 404;
    return (
      <div className="space-y-4">
        {back}
        {notFound ? (
          <EmptyState icon={ReceiptText} title={t("billingPages.invoice.notFound")} />
        ) : (
          <ErrorState title={t("billingPages.invoice.failed")} description={t("states.errorBody")} onRetry={() => void q.refetch()} />
        )}
      </div>
    );
  }

  const inv = q.data;
  const lines = inv.lines ?? [];
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["subscription"] });
    void qc.invalidateQueries({ queryKey: ["bff"] });
  };
  const facts: [string, string][] = [
    [t("billingPages.invoice.period"), `${fmt.date(inv.period_start)} – ${fmt.date(inv.period_end)}`],
    [t("billingPages.invoice.issued"), inv.issued_at ? fmt.date(inv.issued_at) : "—"],
    [t("billingPages.invoice.dueDate"), inv.due_at ? fmt.date(inv.due_at) : "—"],
    [t("billingPages.invoice.paid"), inv.paid_at ? fmt.date(inv.paid_at) : "—"],
  ];

  return (
    <div className="space-y-6">
      {back}
      <header className="flex flex-wrap items-center gap-3">
        <h2 className="font-display text-xl font-semibold text-glitch-text">
          {t("billingPages.invoice.title", { number: inv.number })}
        </h2>
        <StatusBadge tone={TONE[inv.status]}>{t(`billing.invoiceStatus.${inv.status}`)}</StatusBadge>
        {inv.status === "ISSUED" && subscriberId ? (
          <Button className="ml-auto" onClick={() => setPaying(true)}>
            <CreditCard aria-hidden /> {t("billingPages.invoice.pay")}
          </Button>
        ) : null}
      </header>
      {inv.status === "ISSUED" ? <p className="-mt-3 text-sm text-glitch-muted">{t("billingPages.invoice.payHint")}</p> : null}

      <dl className="grid gap-3 text-sm sm:grid-cols-2">
        {facts.map(([label, value]) => (
          <div key={label} className="rounded-lg border border-glitch-border px-3 py-2">
            <dt className="text-xs text-glitch-muted">{label}</dt>
            <dd className="text-glitch-text">{value}</dd>
          </div>
        ))}
      </dl>

      <div className="overflow-x-auto rounded-2xl border border-glitch-border/70 bg-glitch-surface">
        {lines.length === 0 ? (
          <p className="px-5 py-6 text-sm text-glitch-muted">{t("billingPages.invoice.noLines")}</p>
        ) : (
          <table className="w-full text-sm">
            <thead className="bg-glitch-surface-2/60 text-left text-xs text-glitch-muted">
              <tr>
                <th className="px-5 py-2.5 font-medium">{t("billingPages.invoice.description")}</th>
                <th className="px-3 py-2.5 text-right font-medium">{t("billingPages.invoice.qty")}</th>
                <th className="px-3 py-2.5 text-right font-medium max-sm:hidden">{t("billingPages.invoice.unit")}</th>
                <th className="px-5 py-2.5 text-right font-medium">{t("billingPages.invoice.amount")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-glitch-border/50">
              {lines.map((l, idx) => (
                <tr key={`${l.feature}-${idx}`}>
                  <td className="px-5 py-3 text-glitch-text">{l.description || featureLabel(l.feature)}</td>
                  <td className="px-3 py-3 text-right tabular-nums text-glitch-muted">{l.quantity}</td>
                  <td className="px-3 py-3 text-right tabular-nums text-glitch-muted max-sm:hidden">
                    {money(l.unit_price_minor, inv.currency)}
                  </td>
                  <td className="px-5 py-3 text-right tabular-nums text-glitch-text">{money(l.amount_minor, inv.currency)}</td>
                </tr>
              ))}
            </tbody>
            <tfoot className="text-sm">
              {inv.subtotal_minor !== undefined ? (
                <tr className="border-t border-glitch-border/50">
                  <td colSpan={3} className="px-5 py-2 text-right text-glitch-muted">
                    {t("billingPages.invoice.subtotal")}
                  </td>
                  <td className="px-5 py-2 text-right tabular-nums">{money(inv.subtotal_minor, inv.currency)}</td>
                </tr>
              ) : null}
              {inv.tax_minor ? (
                <tr>
                  <td colSpan={3} className="px-5 py-2 text-right text-glitch-muted">
                    {t("billingPages.invoice.tax")}
                  </td>
                  <td className="px-5 py-2 text-right tabular-nums">{money(inv.tax_minor, inv.currency)}</td>
                </tr>
              ) : null}
              <tr className="font-semibold">
                <td colSpan={3} className="px-5 py-3 text-right text-glitch-text">
                  {t("billingPages.invoice.total")}
                </td>
                <td className="px-5 py-3 text-right tabular-nums text-glitch-text">{money(inv.total_minor, inv.currency)}</td>
              </tr>
            </tfoot>
          </table>
        )}
      </div>

      {paying && subscriberId ? (
        <CheckoutDialog
          invoice={inv}
          subscriber={{ type: scope.type, id: subscriberId }}
          open
          onOpenChange={(o) => !o && setPaying(false)}
          onPaid={refresh}
        />
      ) : null}
    </div>
  );
}
