/**
 * Live Subscription view model (subscription-api-plan #1–#11). Pure.
 */

export type PlanWire = {
  code: string;
  name: string;
  scope: "USER" | "COMMUNITY";
  tier_rank: number;
  billing_period: "MONTHLY" | "YEARLY";
  price_minor: number;
  currency: string;
  trial_days: number | null;
  entitlements: { feature: string; enabled: boolean; limit: number | null; period: string | null }[];
};

export type InvoiceWire = {
  id: string;
  number: string;
  status: "DRAFT" | "ISSUED" | "PAID" | "VOID";
  period_start: string;
  period_end: string;
  total_minor: number;
  currency: string;
  issued_at: string | null;
  due_at: string | null;
  paid_at: string | null;
};

export type SubscriptionWire = {
  id: string;
  status: "TRIALING" | "ACTIVE" | "PAST_DUE" | "GRACE" | "CANCELED" | "EXPIRED";
  plan: PlanWire;
  current_period_end: string;
  trial_end: string | null;
  grace_until: string | null;
  cancel_at_period_end: boolean;
  version: number;
  scheduled_plan: PlanWire | null;
  open_invoice: InvoiceWire | null;
};

export type UsageWire = { feature: string; consumed: number; reserved: number; limit: number | null; period_end: string };

export type BillingWire = {
  scope: "USER" | "COMMUNITY";
  overview: { subscription: SubscriptionWire | null; plan: PlanWire; usage: UsageWire[] };
  plans: { items: PlanWire[] } | null;
  invoices: { items: InvoiceWire[] } | null;
  errors: Record<string, string>;
};

/** "$9.99" / "Free". Amounts are minor units. */
export function money(minor: number, currency: string): string {
  if (minor === 0) return "Free";
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(minor / 100);
  } catch {
    return `${(minor / 100).toFixed(2)} ${currency}`;
  }
}

const FEATURE_LABELS: Record<string, string> = {
  "community.owned_max": "Communities you can own",
  "community.member_limit": "Members",
  "community.channel_max": "Channels",
  "message.attachment_max_mb": "Attachment size (MB)",
  "upload.storage_mb_month": "Storage per month (MB)",
  "ai.tokens_month": "AI tokens per month",
  "media.live_minutes_month": "Live minutes per month",
};

export function featureLabel(key: string): string {
  return FEATURE_LABELS[key] ?? key.replace(/[._]/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

/** One line for a plan feature: "50 communities you can own", "Unlimited members", "No AI tokens". */
export function featureLine(e: PlanWire["entitlements"][number]): { text: string; included: boolean } {
  const label = featureLabel(e.feature);
  if (!e.enabled || e.limit === 0) return { text: label, included: false };
  if (e.limit === null) return { text: `Unlimited ${label.toLowerCase()}`, included: true };
  return { text: `${e.limit.toLocaleString()} · ${label}`, included: true };
}

export type StatusView = { label: string; tone: "success" | "info" | "warning" | "danger" | "muted"; detail: string | null };

const fmtDate = (iso: string | null) => (iso ? new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" }) : "");

/** Status chip and a plain sentence about what happens next. */
export function statusView(s: SubscriptionWire | null): StatusView {
  if (!s) return { label: "Free", tone: "muted", detail: "You're on the free plan." };
  switch (s.status) {
    case "TRIALING":
      return { label: "Trial", tone: "info", detail: s.cancel_at_period_end ? `Trial ends ${fmtDate(s.trial_end)} and won't renew.` : `Trial ends ${fmtDate(s.trial_end)}, then billing starts.` };
    case "ACTIVE":
      if (s.cancel_at_period_end) return { label: "Ending", tone: "warning", detail: `Ends ${fmtDate(s.current_period_end)}. You can resume before then.` };
      if (s.open_invoice) return { label: "Payment due", tone: "warning", detail: `Invoice ${s.open_invoice.number} is due ${fmtDate(s.open_invoice.due_at)}. Benefits start once it's paid.` };
      if (s.scheduled_plan) return { label: "Active", tone: "success", detail: `Switches to ${s.scheduled_plan.name} on ${fmtDate(s.current_period_end)}.` };
      return { label: "Active", tone: "success", detail: `Renews ${fmtDate(s.current_period_end)}.` };
    case "PAST_DUE":
      return { label: "Past due", tone: "danger", detail: "A payment failed. Pay the open invoice to keep your benefits." };
    case "GRACE":
      return { label: "Grace period", tone: "danger", detail: `Benefits end ${fmtDate(s.grace_until)} unless the invoice is paid.` };
    case "CANCELED":
      return { label: "Canceled", tone: "muted", detail: null };
    case "EXPIRED":
      return { label: "Expired", tone: "muted", detail: null };
  }
}

export type PlanAction = "current" | "subscribe" | "upgrade" | "downgrade" | "scheduled" | "none";

/** What the plan card's button does for this subscriber. */
export function planAction(plan: PlanWire, s: SubscriptionWire | null): PlanAction {
  const live = s && ["TRIALING", "ACTIVE", "PAST_DUE", "GRACE"].includes(s.status) ? s : null;
  if (!live) return plan.price_minor === 0 ? "current" : "subscribe";
  if (plan.code === live.plan.code) return "current";
  if (plan.price_minor === 0) return "none"; // cancel instead of "changing" to free
  if (live.scheduled_plan?.code === plan.code) return "scheduled";
  return plan.tier_rank > live.plan.tier_rank ? "upgrade" : "downgrade";
}

export function usagePercent(u: UsageWire): number {
  if (!u.limit) return 0;
  return Math.min(100, Math.round(((u.consumed + u.reserved) / u.limit) * 100));
}
