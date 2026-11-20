"use client";

/** Subscription reads through the BFF gateway (allowlisted `v1` routes). */

import { bffFetch } from "@/lib/bff/client";
import type { InvoiceWire, Page, TransitionWire, UsagePageWire } from "@/lib/subscription/live";
import { GW } from "@/lib/subscription/payments";

export type Scope = { type: "USER" | "COMMUNITY"; id?: string };

function subscriberQuery(scope: Scope): string {
  const q = new URLSearchParams({ subscriber_type: scope.type });
  if (scope.id) q.set("subscriber_id", scope.id);
  return q.toString();
}

export function listInvoices(scope: Scope, cursor: string | null, signal?: AbortSignal) {
  const q = new URLSearchParams(subscriberQuery(scope));
  q.set("limit", "20");
  if (cursor) q.set("cursor", cursor);
  return bffFetch<Page<InvoiceWire>>(`${GW}/invoices?${q}`, { signal });
}

export function getInvoice(id: string, signal?: AbortSignal) {
  return bffFetch<InvoiceWire>(`${GW}/invoices/${encodeURIComponent(id)}`, { signal });
}

export function getUsage(scope: Scope, signal?: AbortSignal) {
  return bffFetch<UsagePageWire>(`${GW}/usage?${subscriberQuery(scope)}`, { signal });
}

export function listTransitions(subscriptionId: string, cursor: string | null, signal?: AbortSignal) {
  const q = new URLSearchParams({ limit: "20" });
  if (cursor) q.set("cursor", cursor);
  return bffFetch<Page<TransitionWire>>(`${GW}/subscriptions/${encodeURIComponent(subscriptionId)}/transitions?${q}`, { signal });
}
