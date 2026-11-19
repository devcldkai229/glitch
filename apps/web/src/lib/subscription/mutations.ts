/**
 * Pure local subscription transitions for Membership Studio preview.
 * No network. Idempotent invoice keys where provided.
 */

import type {
  EntitlementSnapshot,
  FeatureKey,
  InvoiceRecord,
  PlanEntitlementRecord,
  PlanRecord,
  SubscriberType,
  SubscriptionPreviewState,
  SubscriptionRecord,
  SubscriptionStatus,
  SubscriptionTransition,
} from "../../data/subscription/types";

/** Keep in sync with data/subscription/types.ts + catalog.ts */
const DEMO_USER_ID = "user-demo-nova";
const PV_USER_FREE = "pv-user-free-1";
const PV_USER_PLUS = "pv-user-plus-1";
const PV_COMMUNITY_FREE = "pv-community-free-1";
const PV_COMMUNITY_PRO = "pv-community-pro-1";

function planForVersion(
  state: SubscriptionPreviewState,
  planVersionId: string,
): PlanRecord | undefined {
  const ver = state.planVersions.find((v) => v.id === planVersionId);
  if (!ver) return undefined;
  return state.plans.find((p) => p.id === ver.planId);
}

function planVersionByCode(
  state: SubscriptionPreviewState,
  code: string,
) {
  const plan = state.plans.find((p) => p.code === code);
  if (!plan) return undefined;
  return state.planVersions.find((v) => v.planId === plan.id && !v.validTo);
}

function snapshotsFromEntitlements(
  subscriberType: SubscriberType,
  subscriberId: string,
  subscriptionId: string | null,
  ents: PlanEntitlementRecord[],
  clock: string,
): EntitlementSnapshot[] {
  return ents.map((e, i) => ({
    id: `snap-${subscriberId}-${e.featureKey}-${i}`,
    subscriberType,
    subscriberId,
    featureKey: e.featureKey,
    allowed: e.isEnabled,
    hardLimit: e.quotaLimit,
    effectiveFrom: clock,
    expiresAt: null,
    policyVersion: 1,
    sourceSubscriptionId: subscriptionId,
    source: subscriptionId ? ("SNAPSHOT" as const) : ("FREE_DEFAULT" as const),
  }));
}

function newId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 10)}`;
}

function addDays(iso: string, days: number): string {
  const d = new Date(iso);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString();
}

function pushTransition(
  state: SubscriptionPreviewState,
  subId: string,
  from: SubscriptionStatus | "NONE",
  to: SubscriptionStatus,
  cause: SubscriptionTransition["cause"],
): SubscriptionTransition {
  return {
    id: newId("tr"),
    subscriptionId: subId,
    fromStatus: from,
    toStatus: to,
    effectiveAt: state.scenarioClock,
    cause,
    eventId: newId("ev"),
  };
}

/** Update existing usage rows only — never invent new periods. */
function syncUsageHardLimits(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
  planVersionId: string,
): SubscriptionPreviewState {
  const limits = new Map<FeatureKey, number | null>();
  for (const e of state.planEntitlements) {
    if (e.planVersionId === planVersionId) {
      limits.set(e.featureKey, e.quotaLimit);
    }
  }
  if (limits.size === 0) return state;

  let changed = false;
  const usagePeriods = state.usagePeriods.map((p) => {
    if (
      p.subscriberType !== subscriberType ||
      p.subscriberId !== subscriberId ||
      !limits.has(p.featureKey)
    ) {
      return p;
    }
    const nextLimit = limits.get(p.featureKey) ?? p.hardLimit;
    if (nextLimit === p.hardLimit) return p;
    changed = true;
    return { ...p, hardLimit: nextLimit };
  });

  return changed ? { ...state, usagePeriods } : state;
}

function refreshSnapshots(
  state: SubscriptionPreviewState,
  sub: SubscriptionRecord,
): SubscriptionPreviewState {
  const ents = state.planEntitlements.filter(
    (e) => e.planVersionId === sub.planVersionId,
  );
  const nextSnaps = state.snapshots.filter(
    (s) =>
      !(
        s.subscriberType === sub.subscriberType &&
        s.subscriberId === sub.subscriberId
      ),
  );
  const withSnaps: SubscriptionPreviewState = {
    ...state,
    snapshots: [
      ...nextSnaps,
      ...snapshotsFromEntitlements(
        sub.subscriberType,
        sub.subscriberId,
        sub.id,
        ents,
        state.scenarioClock,
      ),
    ],
  };
  return syncUsageHardLimits(
    withSnaps,
    sub.subscriberType,
    sub.subscriberId,
    sub.planVersionId,
  );
}

function clearSnapshots(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
): SubscriptionPreviewState {
  const freeVersion =
    subscriberType === "USER" ? PV_USER_FREE : PV_COMMUNITY_FREE;
  const cleared: SubscriptionPreviewState = {
    ...state,
    snapshots: state.snapshots.filter(
      (s) =>
        !(
          s.subscriberType === subscriberType &&
          s.subscriberId === subscriberId
        ),
    ),
  };
  return syncUsageHardLimits(
    cleared,
    subscriberType,
    subscriberId,
    freeVersion,
  );
}

function issueInvoice(
  state: SubscriptionPreviewState,
  sub: SubscriptionRecord,
  amountMinor: number,
  description: string,
  idempotencyKey: string,
): { state: SubscriptionPreviewState; invoice?: InvoiceRecord } {
  if (state.invoices.some((i) => i.id === idempotencyKey)) {
    return { state };
  }
  const plan = planForVersion(state, sub.planVersionId);
  const invoice: InvoiceRecord = {
    id: idempotencyKey,
    subscriberType: sub.subscriberType,
    subscriberId: sub.subscriberId,
    subscriptionId: sub.id,
    invoiceNumber: `INV-DEMO-${idempotencyKey.slice(-6).toUpperCase()}`,
    status: "ISSUED",
    periodStart: sub.currentPeriodStart,
    periodEnd: sub.currentPeriodEnd,
    subtotalMinor: amountMinor,
    taxMinor: 0,
    totalMinor: amountMinor,
    currency: plan?.currency ?? "USD",
    issuedAt: state.scenarioClock,
    dueAt: addDays(state.scenarioClock, 7),
    paidAt: null,
    lines: [
      {
        id: `${idempotencyKey}-l1`,
        invoiceId: idempotencyKey,
        featureKey: null,
        description,
        quantity: 1,
        unitPriceMinor: amountMinor,
        amountMinor,
      },
    ],
  };
  return {
    state: { ...state, invoices: [...state.invoices, invoice] },
    invoice,
  };
}

export function subscribeOrUpgrade(
  state: SubscriptionPreviewState,
  input: {
    subscriberType: SubscriberType;
    subscriberId: string;
    planCode: string;
    idempotencyKey: string;
  },
): { state: SubscriptionPreviewState; error?: string } {
  const target = planVersionByCode(state, input.planCode);
  if (!target) return { state, error: "Unknown plan." };
  const plan = state.plans.find((p) => p.id === target.planId);
  if (!plan || plan.scope !== input.subscriberType) {
    return { state, error: "Plan scope mismatch." };
  }

  const existing = state.subscriptions.find(
    (s) =>
      s.subscriberType === input.subscriberType &&
      s.subscriberId === input.subscriberId &&
      (s.status === "TRIALING" ||
        s.status === "ACTIVE" ||
        s.status === "PAST_DUE" ||
        s.status === "GRACE"),
  );

  const isUpgrade =
    existing &&
    (plan.tierRank >
      (planForVersion(state, existing.planVersionId)?.tierRank ?? 0));
  const isDowngrade =
    existing &&
    (plan.tierRank <
      (planForVersion(state, existing.planVersionId)?.tierRank ?? 0));

  if (isDowngrade && existing) {
    const next: SubscriptionRecord = {
      ...existing,
      scheduledPlanVersionId: target.id,
      nextTransitionAt: existing.currentPeriodEnd,
      version: existing.version + 1,
    };
    const nextState: SubscriptionPreviewState = {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === existing.id ? next : s,
      ),
      transitions: [
        ...state.transitions,
        pushTransition(state, existing.id, existing.status, existing.status, "DOWNGRADE"),
      ],
      notice:
        "Downgrade scheduled for period end (local preview). Proposed 00007 fields used locally only.",
    };
    return { state: nextState };
  }

  if (existing && isUpgrade) {
    const next: SubscriptionRecord = {
      ...existing,
      planVersionId: target.id,
      status: "ACTIVE",
      scheduledPlanVersionId: null,
      nextTransitionAt: existing.currentPeriodEnd,
      billingEpoch: existing.billingEpoch + 1,
      version: existing.version + 1,
      cancelAtPeriodEnd: false,
      canceledAt: null,
    };
    let nextState: SubscriptionPreviewState = {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === existing.id ? next : s,
      ),
      transitions: [
        ...state.transitions,
        pushTransition(state, existing.id, existing.status, "ACTIVE", "UPGRADE"),
      ],
    };
    nextState = refreshSnapshots(nextState, next);
    const issued = issueInvoice(
      nextState,
      next,
      plan.priceMinor,
      `${plan.name} upgrade (simulated)`,
      input.idempotencyKey,
    );
    return {
      state: {
        ...issued.state,
        notice: "Preview updated locally — not a real charge.",
      },
    };
  }

  if (existing) {
    return { state, error: "Already subscribed at this tier." };
  }

  const start = state.scenarioClock;
  const end = addDays(start, 30);
  const trial =
    plan.trialDays && plan.trialDays > 0
      ? addDays(start, plan.trialDays)
      : null;
  const sub: SubscriptionRecord = {
    id: newId("sub"),
    subscriberType: input.subscriberType,
    subscriberId: input.subscriberId,
    planVersionId: target.id,
    status: trial ? "TRIALING" : "ACTIVE",
    graceUntil: null,
    startedAt: start,
    currentPeriodStart: start,
    currentPeriodEnd: end,
    cancelAtPeriodEnd: false,
    canceledAt: null,
    trialEnd: trial,
    billingEpoch: 1,
    version: 1,
    nextTransitionAt: trial ?? end,
    scheduledPlanVersionId: null,
  };
  let nextState: SubscriptionPreviewState = {
    ...state,
    subscriptions: [...state.subscriptions, sub],
    transitions: [
      ...state.transitions,
      pushTransition(state, sub.id, "NONE", sub.status, trial ? "TRIAL_END" : "UPGRADE"),
    ],
  };
  nextState = refreshSnapshots(nextState, sub);
  if (!trial && plan.priceMinor > 0) {
    const issued = issueInvoice(
      nextState,
      sub,
      plan.priceMinor,
      `${plan.name} (simulated)`,
      input.idempotencyKey,
    );
    nextState = issued.state;
  }
  return {
    state: {
      ...nextState,
      notice: "Preview updated locally — not a real charge.",
    },
  };
}

export function cancelAtPeriodEnd(
  state: SubscriptionPreviewState,
  subscriptionId: string,
): { state: SubscriptionPreviewState; error?: string } {
  const sub = state.subscriptions.find((s) => s.id === subscriptionId);
  if (!sub) return { state, error: "Subscription not found." };
  if (sub.status !== "ACTIVE" && sub.status !== "TRIALING") {
    return { state, error: "Cannot cancel in this status." };
  }
  const next = {
    ...sub,
    cancelAtPeriodEnd: true,
    nextTransitionAt: sub.currentPeriodEnd,
    version: sub.version + 1,
  };
  return {
    state: {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === subscriptionId ? next : s,
      ),
      transitions: [
        ...state.transitions,
        pushTransition(state, sub.id, sub.status, sub.status, "CANCEL"),
      ],
      notice:
        "Cancellation scheduled at period end (local preview). Access continues until then.",
    },
  };
}

export function resumeCancellation(
  state: SubscriptionPreviewState,
  subscriptionId: string,
): { state: SubscriptionPreviewState; error?: string } {
  const sub = state.subscriptions.find((s) => s.id === subscriptionId);
  if (!sub?.cancelAtPeriodEnd) {
    return { state, error: "Nothing to resume." };
  }
  const next = {
    ...sub,
    cancelAtPeriodEnd: false,
    canceledAt: null,
    nextTransitionAt: sub.currentPeriodEnd,
    version: sub.version + 1,
  };
  return {
    state: {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === subscriptionId ? next : s,
      ),
      notice: "Scheduled cancellation cleared (local preview).",
    },
  };
}

export function simulatePaymentFailure(
  state: SubscriptionPreviewState,
  subscriptionId: string,
): { state: SubscriptionPreviewState; error?: string } {
  const sub = state.subscriptions.find((s) => s.id === subscriptionId);
  if (!sub || sub.status !== "ACTIVE") {
    return { state, error: "Only ACTIVE can enter PAST_DUE in this preview." };
  }
  const next = {
    ...sub,
    status: "PAST_DUE" as const,
    billingEpoch: sub.billingEpoch + 1,
    version: sub.version + 1,
  };
  return {
    state: {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === subscriptionId ? next : s,
      ),
      transitions: [
        ...state.transitions,
        pushTransition(state, sub.id, "ACTIVE", "PAST_DUE", "PAYMENT"),
      ],
      notice:
        "Simulated invoice failure → PAST_DUE. Not a real payment problem.",
    },
  };
}

export function advanceLifecycle(
  state: SubscriptionPreviewState,
  subscriptionId: string,
): { state: SubscriptionPreviewState; error?: string } {
  const sub = state.subscriptions.find((s) => s.id === subscriptionId);
  if (!sub) return { state, error: "Not found." };

  if (sub.status === "PAST_DUE") {
    const graceUntil = addDays(state.scenarioClock, 5);
    const next = {
      ...sub,
      status: "GRACE" as const,
      graceUntil,
      nextTransitionAt: graceUntil,
      version: sub.version + 1,
    };
    return {
      state: {
        ...state,
        subscriptions: state.subscriptions.map((s) =>
          s.id === subscriptionId ? next : s,
        ),
        transitions: [
          ...state.transitions,
          pushTransition(state, sub.id, "PAST_DUE", "GRACE", "PAYMENT"),
        ],
        notice: "Entered GRACE (local preview).",
      },
    };
  }

  if (sub.status === "GRACE" || sub.status === "EXPIRED") {
    let nextState = clearSnapshots(
      state,
      sub.subscriberType,
      sub.subscriberId,
    );
    const next = {
      ...sub,
      status: "EXPIRED" as const,
      graceUntil: null,
      scheduledPlanVersionId: null,
      version: sub.version + 1,
    };
    nextState = {
      ...nextState,
      subscriptions: nextState.subscriptions.map((s) =>
        s.id === subscriptionId ? next : s,
      ),
      transitions: [
        ...nextState.transitions,
        pushTransition(
          state,
          sub.id,
          sub.status === "EXPIRED" ? "EXPIRED" : "GRACE",
          "EXPIRED",
          "RENEWAL",
        ),
      ],
      notice: "Expired → FREE default entitlements (local preview).",
    };
    return { state: nextState };
  }

  if (sub.scheduledPlanVersionId && sub.status === "ACTIVE") {
    const next = {
      ...sub,
      planVersionId: sub.scheduledPlanVersionId,
      scheduledPlanVersionId: null,
      nextTransitionAt: sub.currentPeriodEnd,
      version: sub.version + 1,
    };
    let nextState: SubscriptionPreviewState = {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === subscriptionId ? next : s,
      ),
      notice: "Scheduled downgrade applied (local preview).",
    };
    nextState = refreshSnapshots(nextState, next);
    return { state: nextState };
  }

  if (sub.cancelAtPeriodEnd) {
    const nextState = clearSnapshots(
      state,
      sub.subscriberType,
      sub.subscriberId,
    );
    const next = {
      ...sub,
      status: "CANCELED" as const,
      canceledAt: state.scenarioClock,
      cancelAtPeriodEnd: false,
      version: sub.version + 1,
    };
    return {
      state: {
        ...nextState,
        subscriptions: nextState.subscriptions.map((s) =>
          s.id === subscriptionId ? next : s,
        ),
        transitions: [
          ...nextState.transitions,
          pushTransition(state, sub.id, sub.status, "CANCELED", "CANCEL"),
        ],
        notice: "Canceled at period end (local preview).",
      },
    };
  }

  return { state, error: "No lifecycle step available." };
}

export function targetPlanCodes(subscriberType: SubscriberType): {
  free: string;
  paid: string;
} {
  if (subscriberType === "USER") {
    return { free: "USER_FREE", paid: "USER_PLUS" };
  }
  return { free: "COMMUNITY_FREE", paid: "COMMUNITY_PRO" };
}

export function defaultSubscriberId(
  subscriberType: SubscriberType,
  communityId?: string,
): string {
  return subscriberType === "USER"
    ? DEMO_USER_ID
    : (communityId ?? "cw-signal-lab");
}

/** Exported for tests — map free version ids */
export const FREE_VERSIONS = {
  USER: PV_USER_FREE,
  COMMUNITY: PV_COMMUNITY_FREE,
  USER_PLUS: PV_USER_PLUS,
  COMMUNITY_PRO: PV_COMMUNITY_PRO,
};
