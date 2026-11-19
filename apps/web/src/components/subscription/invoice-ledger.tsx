"use client";

import Link from "next/link";

import { StatusBadge } from "@/components/community/status-badge";
import type { InvoiceRecord } from "@/data/subscription/types";
import { formatIsoDate, formatMinorCurrency } from "@/lib/subscription/format";

export function InvoiceLedger({
  invoices,
  detailHref,
}: {
  invoices: InvoiceRecord[];
  detailHref: (id: string) => string;
}) {
  if (invoices.length === 0) {
    return (
      <p className="text-sm text-glitch-muted">
        No simulated invoices for this subscriber yet.
      </p>
    );
  }

  return (
    <div className="overflow-x-auto rounded-xl border border-glitch-border/70">
      <table className="w-full min-w-[36rem] text-left text-sm">
        <thead className="border-b border-glitch-border/60 bg-glitch-surface text-[11px] text-glitch-muted">
          <tr>
            <th className="px-3 py-2 font-medium">Invoice</th>
            <th className="px-3 py-2 font-medium">Period</th>
            <th className="px-3 py-2 font-medium">Issued</th>
            <th className="px-3 py-2 font-medium">Amount</th>
            <th className="px-3 py-2 font-medium">Status</th>
            <th className="px-3 py-2 font-medium" />
          </tr>
        </thead>
        <tbody>
          {invoices.map((inv) => (
            <tr
              key={inv.id}
              className="border-b border-glitch-border/40 last:border-0"
            >
              <td className="px-3 py-2.5 font-mono text-[12px] text-glitch-text">
                {inv.invoiceNumber}
              </td>
              <td className="px-3 py-2.5 text-glitch-muted">
                {formatIsoDate(inv.periodStart)} – {formatIsoDate(inv.periodEnd)}
              </td>
              <td className="px-3 py-2.5 text-glitch-muted">
                {formatIsoDate(inv.issuedAt)}
              </td>
              <td className="px-3 py-2.5 text-glitch-text">
                {formatMinorCurrency(inv.totalMinor, inv.currency)}
              </td>
              <td className="px-3 py-2.5">
                <StatusBadge
                  tone={
                    inv.status === "PAID"
                      ? "ok"
                      : inv.status === "ISSUED"
                        ? "warn"
                        : "neutral"
                  }
                >
                  {inv.status}
                </StatusBadge>
              </td>
              <td className="px-3 py-2.5">
                <Link
                  href={detailHref(inv.id)}
                  className="text-glitch-accent hover:underline"
                >
                  View
                </Link>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
