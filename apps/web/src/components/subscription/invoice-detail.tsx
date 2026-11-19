"use client";

import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import type { InvoiceRecord } from "@/data/subscription/types";
import { formatIsoDate, formatMinorCurrency } from "@/lib/subscription/format";
import { cn } from "@/lib/utils";

export function InvoiceDetailView({
  invoice,
  backHref,
}: {
  invoice: InvoiceRecord;
  backHref: string;
}) {
  return (
    <div className="mx-auto max-w-2xl space-y-4">
      <p className="text-[11px] font-medium tracking-wide text-amber-200/90 uppercase">
        DEMO INVOICE — NOT A TAX RECEIPT
      </p>
      <div className="rounded-2xl border border-glitch-border/70 bg-[#f4f1ea] px-6 py-8 text-[#1a1a1a] shadow-sm">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p className="font-display text-2xl font-semibold">
              {invoice.invoiceNumber}
            </p>
            <p className="mt-1 text-sm opacity-70">Status {invoice.status}</p>
          </div>
          <button
            type="button"
            className={cn(
              buttonVariants({ variant: "outline", size: "sm" }),
              "border-[#1a1a1a]/30 text-[#1a1a1a]",
            )}
            onClick={() => window.print()}
          >
            Print
          </button>
        </div>
        <dl className="mt-6 grid gap-2 text-sm sm:grid-cols-2">
          <div>
            <dt className="opacity-60">Period</dt>
            <dd>
              {formatIsoDate(invoice.periodStart)} –{" "}
              {formatIsoDate(invoice.periodEnd)}
            </dd>
          </div>
          <div>
            <dt className="opacity-60">Issued</dt>
            <dd>{formatIsoDate(invoice.issuedAt)}</dd>
          </div>
          <div>
            <dt className="opacity-60">Due</dt>
            <dd>{formatIsoDate(invoice.dueAt)}</dd>
          </div>
          <div>
            <dt className="opacity-60">Paid</dt>
            <dd>{formatIsoDate(invoice.paidAt)}</dd>
          </div>
        </dl>
        <table className="mt-6 w-full text-sm">
          <thead>
            <tr className="border-b border-[#1a1a1a]/20 text-left text-[11px] opacity-60">
              <th className="py-2">Description</th>
              <th className="py-2">Qty</th>
              <th className="py-2">Amount</th>
            </tr>
          </thead>
          <tbody>
            {invoice.lines.map((l) => (
              <tr key={l.id} className="border-b border-[#1a1a1a]/10">
                <td className="py-2">{l.description}</td>
                <td className="py-2">{l.quantity}</td>
                <td className="py-2">
                  {formatMinorCurrency(l.amountMinor, invoice.currency)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <div className="mt-4 space-y-1 text-right text-sm">
          <p>
            Subtotal{" "}
            {formatMinorCurrency(invoice.subtotalMinor, invoice.currency)}
          </p>
          <p>
            Tax {formatMinorCurrency(invoice.taxMinor, invoice.currency)}
          </p>
          <p className="text-base font-semibold">
            Total {formatMinorCurrency(invoice.totalMinor, invoice.currency)}
          </p>
        </div>
      </div>
      <Link
        href={backHref}
        className="inline-flex h-9 items-center text-sm text-glitch-muted hover:text-glitch-text"
      >
        Back to invoices
      </Link>
    </div>
  );
}
