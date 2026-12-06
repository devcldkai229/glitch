import { INTL_TAG } from "../../i18n/config.ts";
import { currentLocale, currentTimeZone, tNow } from "../../i18n/now.ts";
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

export type InvoiceLineWire = {
  feature: string;
  description: string;
  quantity: number;
  unit_price_minor: number;
  amount_minor: number;
};

export type InvoiceWire = {
  id: string;
  subscription_id?: string;
  number: string;
  status: "DRAFT" | "ISSUED" | "PAID" | "VOID";
  period_start: string;
  period_end: string;
  subtotal_minor?: number;
  tax_minor?: number;
  total_minor: number;
  currency: string;
  issued_at: string | null;
  due_at: string | null;
  paid_at: string | null;
  /** Only on GET /v1/invoices/{id}. */
  lines?: InvoiceLineWire[];
};

export type TransitionWire = {
  id: string;
  from_status: string | null;
  to_status: string;
  cause: string;
  effective_at: string;
  actor_id: string | null;
};

export type Page<T> = { items: T[]; next_cursor: string | null };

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

export type UsagePageWire = { period_start: string; reset_at: string; items: UsageWire[] };

export type BillingWire = {
  scope: "USER" | "COMMUNITY";
  overview: { subscription: SubscriptionWire | null; plan: PlanWire; usage: UsageWire[] };
  plans: { items: PlanWire[] } | null;
  invoices: { items: InvoiceWire[] } | null;
  errors: Record<string, string>;
};

/** "$9.99" / "Free". Amounts are minor units. */
/**
 * Amounts are in the currency's minor unit; zero-decimal currencies (VND)
 * have none, so the divisor comes from Intl, not a fixed 100.
 */
export function money(minor: number, currency: string): string {
  if (minor === 0) return tNow("billing.free");
  try {
    const nf = new Intl.NumberFormat(INTL_TAG[currentLocale()], { style: "currency", currency });
    const digits = nf.resolvedOptions().maximumFractionDigits ?? 2;
    return nf.format(minor / 10 ** digits);
  } catch {
    return `${minor} ${currency}`;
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
  if (key in FEATURE_LABELS) return tNow(`billing.features.${key}`);
  return key.replace(/[._]/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

/** One line for a plan feature: "50 · Communities you can own", "Unlimited members". */
export function featureLine(e: PlanWire["entitlements"][number]): { text: string; included: boolean } {
  const label = featureLabel(e.feature);
  if (!e.enabled || e.limit === 0) return { text: label, included: false };
  if (e.limit === null) return { text: tNow("billing.features.unlimited", { label: label.toLowerCase() }), included: true };
  return {
    text: tNow("billing.features.amount", { amount: new Intl.NumberFormat(INTL_TAG[currentLocale()]).format(e.limit), label }),
    included: true,
  };
}

export type StatusView = { label: string; tone: "success" | "info" | "warning" | "danger" | "muted"; detail: string | null };

const fmtDate = (iso: string | null) =>
  iso ? new Date(iso).toLocaleDateString(INTL_TAG[currentLocale()], { month: "short", day: "numeric", year: "numeric", timeZone: currentTimeZone() }) : "";

/** Status chip and a plain sentence about what happens next. */
export function statusView(s: SubscriptionWire | null): StatusView {
  const t = (k: string, v?: Record<string, string>) => tNow(`billing.status.${k}`, v);
  if (!s) return { label: t("free"), tone: "muted", detail: t("freeDetail") };
  switch (s.status) {
    case "TRIALING":
      return {
        label: t("trial"),
        tone: "info",
        detail: t(s.cancel_at_period_end ? "trialNoRenew" : "trialThenBilling", { date: fmtDate(s.trial_end) }),
      };
    case "ACTIVE":
      if (s.cancel_at_period_end) return { label: t("ending"), tone: "warning", detail: t("endingDetail", { date: fmtDate(s.current_period_end) }) };
      if (s.open_invoice)
        return {
          label: t("paymentDue"),
          tone: "warning",
          detail: t("paymentDueDetail", { number: s.open_invoice.number, date: fmtDate(s.open_invoice.due_at) }),
        };
      if (s.scheduled_plan)
        return { label: t("active"), tone: "success", detail: t("switches", { plan: s.scheduled_plan.name, date: fmtDate(s.current_period_end) }) };
      return { label: t("active"), tone: "success", detail: t("renews", { date: fmtDate(s.current_period_end) }) };
    case "PAST_DUE":
      return { label: t("pastDue"), tone: "danger", detail: t("pastDueDetail") };
    case "GRACE":
      return { label: t("grace"), tone: "danger", detail: t("graceDetail", { date: fmtDate(s.grace_until) }) };
    case "CANCELED":
      return { label: t("canceled"), tone: "muted", detail: t("canceledDetail") };
    case "EXPIRED":
      return { label: t("expired"), tone: "muted", detail: t("expiredDetail") };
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
