/**
 * Locale-safe formatting for Membership Studio preview (leaf module).
 */

import { INTL_TAG } from "../../i18n/config.ts";
import { currentLocale, currentTimeZone } from "../../i18n/now.ts";

export function formatMinorCurrency(
  minor: number,
  currency = "USD",
  locale = "en-US",
): string {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    minimumFractionDigits: 2,
  }).format(minor / 100);
}

export function formatStorageMb(mb: number): string {
  if (mb >= 1024) {
    const gb = mb / 1024;
    return `${gb % 1 === 0 ? gb.toFixed(0) : gb.toFixed(1)} GB`;
  }
  return `${mb.toLocaleString("en-US")} MB`;
}

export function formatQuota(n: number | null | undefined): string {
  if (n === null || n === undefined) return "Not metered";
  return n.toLocaleString("en-US");
}

export function formatIsoDate(iso: string | null | undefined): string {
  if (!iso) return "—";
  return new Intl.DateTimeFormat(INTL_TAG[currentLocale()], {
    year: "numeric",
    month: "short",
    day: "numeric",
    timeZone: currentTimeZone(),
  }).format(new Date(iso));
}

export function daysBetween(fromIso: string, toIso: string): number {
  const a = Date.parse(fromIso);
  const b = Date.parse(toIso);
  return Math.max(0, Math.ceil((b - a) / 86_400_000));
}

export function sumInvoiceLines(
  lines: Array<{ amountMinor: number }>,
): number {
  return lines.reduce((s, l) => s + l.amountMinor, 0);
}
