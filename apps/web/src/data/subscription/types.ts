/**
 * Subscription preview presentation types — aligned with subscription-api-plan
 * and migrations 00002–00006. Local preview only; no network.
 */

export type SubscriberType = "USER" | "COMMUNITY";

export type PlanScope = "USER" | "COMMUNITY";

export type PlanState = "DRAFT" | "ACTIVE" | "RETIRED";

export type BillingPeriod = "MONTHLY" | "YEARLY";

export type SubscriptionStatus =
  | "TRIALING"
  | "ACTIVE"
  | "PAST_DUE"
  | "GRACE"
  | "CANCELED"
  | "EXPIRED";

export type InvoiceStatus = "DRAFT" | "ISSUED" | "PAID" | "VOID";

export type TransitionCause =
  | "RENEWAL"
  | "CANCEL"
  | "PAYMENT"
  | "UPGRADE"
  | "DOWNGRADE"
  | "TRIAL_END";

export type FeatureKey =
  | "community.owned_max"
  | "community.member_limit"
  | "community.channel_max"
  | "message.attachment_max_mb"
  | "upload.storage_mb_month"
  | "ai.tokens_month"
  | "media.live_minutes_month";

export type QuotaPeriod = "DAY" | "MONTH" | "CONCURRENT";
export type OveragePolicy = "REJECT" | "THROTTLE" | "BILL";

/** Availability of a feature in preview UI (not the same as allowed entitlement). */
export type FeatureAvailability =
  | "ACTIVE"
  | "PLANNED"
  | "NOT_METERED"
  | "UNAVAILABLE";

export type PlanRecord = {
  id: string;
  code: string;
  name: string;
  scope: PlanScope;
  tierRank: number;
  state: PlanState;
  billingPeriod: BillingPeriod;
  /** Illustrative only — DEMO PRICING */
  priceMinor: number;
  currency: string;
  trialDays: number | null;
  effectiveFrom: string;
  effectiveTo: string | null;
  version: number;
};

export type PlanVersionRecord = {
  id: string;
  planId: string;
  revision: number;
  validFrom: string;
  validTo: string | null;
};

export type PlanEntitlementRecord = {
  id: string;
  planVersionId: string;
  featureKey: FeatureKey;
  isEnabled: boolean;
  quotaLimit: number | null;
  quotaPeriod: QuotaPeriod | null;
  dimension: string | null;
  overagePolicy: OveragePolicy | null;
  availability: FeatureAvailability;
};

export type SubscriptionRecord = {
  id: string;
  subscriberType: SubscriberType;
  subscriberId: string;
  planVersionId: string;
  status: SubscriptionStatus;
  graceUntil: string | null;
  startedAt: string;
  currentPeriodStart: string;
  currentPeriodEnd: string;
  cancelAtPeriodEnd: boolean;
  canceledAt: string | null;
  trialEnd: string | null;
  billingEpoch: number;
  version: number;
  /**
   * Preview-only (proposed migration 00007 — not claimed as applied).
   */
  nextTransitionAt?: string | null;
  scheduledPlanVersionId?: string | null;
};

export type EntitlementSnapshot = {
  id: string;
  subscriberType: SubscriberType;
  subscriberId: string;
  featureKey: FeatureKey;
  allowed: boolean;
  hardLimit: number | null;
  effectiveFrom: string;
  expiresAt: string | null;
  policyVersion: number;
  sourceSubscriptionId: string | null;
  source: "SNAPSHOT" | "FREE_DEFAULT";
};

export type UsagePeriod = {
  id: string;
  subscriberType: SubscriberType;
  subscriberId: string;
  featureKey: FeatureKey;
  periodStart: string;
  periodEnd: string;
  consumed: number;
  reserved: number;
  hardLimit: number | null;
  counterVersion: number;
};

export type SubscriptionTransition = {
  id: string;
  subscriptionId: string;
  fromStatus: SubscriptionStatus | "NONE";
  toStatus: SubscriptionStatus;
  effectiveAt: string;
  cause: TransitionCause;
  eventId: string;
};

export type InvoiceLine = {
  id: string;
  invoiceId: string;
  featureKey: FeatureKey | null;
  description: string;
  quantity: number;
  unitPriceMinor: number;
  amountMinor: number;
};

export type InvoiceRecord = {
  id: string;
  subscriberType: SubscriberType;
  subscriberId: string;
  subscriptionId: string;
  invoiceNumber: string;
  status: InvoiceStatus;
  periodStart: string;
  periodEnd: string;
  subtotalMinor: number;
  taxMinor: number;
  totalMinor: number;
  currency: string;
  issuedAt: string | null;
  dueAt: string | null;
  paidAt: string | null;
  lines: InvoiceLine[];
};

export type SubscriptionScenarioId =
  | "user-free"
  | "user-plus-active"
  | "user-plus-trial"
  | "user-past-due"
  | "user-grace"
  | "user-expired"
  | "community-pro-active"
  | "community-free-near-cap"
  | "community-pro-downgrade";

export type LabEventKind =
  | "applied"
  | "skipped_duplicate"
  | "rejected"
  | "ignored_stale";

/** Dev-only inspector log — never expose on product pages. */
export type LabEvent = {
  id: string;
  at: string;
  action: string;
  effect: string;
  kind: LabEventKind;
  eventKey?: string;
};

export type UsageReservation = {
  operationKey: string;
  subscriberType: SubscriberType;
  subscriberId: string;
  featureKey: FeatureKey;
  units: number;
  state: "RESERVED" | "COMMITTED" | "RELEASED";
};

export type SubscriptionPreviewState = {
  scenarioClock: string;
  userScenario: SubscriptionScenarioId;
  communityScenarioById: Record<string, SubscriptionScenarioId>;
  /** Billing actor preview: owner can manage community billing */
  canManageCommunityBilling: boolean;
  /** Lab subject selection (dev workbench). */
  labScope: SubscriberType;
  labSubscriberId: string;
  plans: PlanRecord[];
  planVersions: PlanVersionRecord[];
  planEntitlements: PlanEntitlementRecord[];
  subscriptions: SubscriptionRecord[];
  snapshots: EntitlementSnapshot[];
  usagePeriods: UsagePeriod[];
  usageReservations: UsageReservation[];
  transitions: SubscriptionTransition[];
  invoices: InvoiceRecord[];
  /** Processed simulation event keys (idempotency). */
  processedEventKeys: string[];
  labEvents: LabEvent[];
  /** Owned community count for USER capacity UI */
  ownedCommunityCount: number;
  notice: string | null;
};

export const DEMO_USER_ID = "user-demo-nova";
export const DEMO_CURRENCY = "USD";

export const ALL_FEATURE_KEYS: FeatureKey[] = [
  "community.owned_max",
  "community.member_limit",
  "community.channel_max",
  "message.attachment_max_mb",
  "upload.storage_mb_month",
  "ai.tokens_month",
  "media.live_minutes_month",
];
