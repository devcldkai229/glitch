/**
 * Scenario clock jumps + due lifecycle for Membership Scenario Lab.
 * Leaf module — no @/ imports (node:test).
 */

import type {
  FeatureKey,
  LabEvent,
  SubscriptionPreviewState,
  SubscriptionRecord,
  SubscriptionStatus,
  SubscriptionTransition,
  SubscriberType,
} from "../../data/subscription/types";

const PV_USER_FREE = "pv-user-free-1";
const PV_COMMUNITY_FREE = "pv-community-free-1";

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

function newId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 10)}`;
}

function appendEvent(
  state: SubscriptionPreviewState,
  partial: Omit<LabEvent, "id" | "at">,
): LabEvent[] {
  return [
    ...state.labEvents,
    {
      id: newId("evt"),
      at: state.scenarioClock,
      ...partial,
    },
  ];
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

function addDays(iso: string, days: number): string {
  const d = new Date(iso);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString();
}

function clearSnapshots(
  state: SubscriptionPreviewState,
  subscriberType: SubscriptionRecord["subscriberType"],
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
      ...ents.map((e, i) => ({
        id: `snap-${sub.subscriberId}-${e.featureKey}-${i}`,
        subscriberType: sub.subscriberType,
        subscriberId: sub.subscriberId,
        featureKey: e.featureKey,
        allowed: e.isEnabled,
        hardLimit: e.quotaLimit,
        effectiveFrom: state.scenarioClock,
        expiresAt: null,
        policyVersion: 1,
        sourceSubscriptionId: sub.id,
        source: "SNAPSHOT" as const,
      })),
    ],
  };
  return syncUsageHardLimits(
    withSnaps,
    sub.subscriberType,
    sub.subscriberId,
    sub.planVersionId,
  );
}

function ms(iso: string): number {
  return new Date(iso).getTime();
}

/**
 * Apply all lifecycle steps that are due at the current scenarioClock.
 * Pure; no setInterval.
 */
export function applyDueLifecycle(
  state: SubscriptionPreviewState,
): SubscriptionPreviewState {
  let next = state;
  const clock = ms(state.scenarioClock);
  // Snapshot ids to avoid mutating while iterating
  const ids = next.subscriptions.map((s) => s.id);

  for (const id of ids) {
    const sub = next.subscriptions.find((s) => s.id === id);
    if (!sub) continue;

    // TRIALING → ACTIVE when clock >= trialEnd
    if (
      sub.status === "TRIALING" &&
      sub.trialEnd &&
      clock >= ms(sub.trialEnd)
    ) {
      const updated: SubscriptionRecord = {
        ...sub,
        status: "ACTIVE",
        trialEnd: null,
        nextTransitionAt: sub.currentPeriodEnd,
        version: sub.version + 1,
      };
      next = {
        ...next,
        subscriptions: next.subscriptions.map((s) =>
          s.id === id ? updated : s,
        ),
        transitions: [
          ...next.transitions,
          pushTransition(next, id, "TRIALING", "ACTIVE", "TRIAL_END"),
        ],
      };
      next = refreshSnapshots(next, updated);
      continue;
    }

    // Scheduled downgrade at period end
    if (
      sub.scheduledPlanVersionId &&
      (sub.status === "ACTIVE" || sub.status === "TRIALING") &&
      clock >= ms(sub.currentPeriodEnd)
    ) {
      const updated: SubscriptionRecord = {
        ...sub,
        planVersionId: sub.scheduledPlanVersionId,
        scheduledPlanVersionId: null,
        nextTransitionAt: addDays(sub.currentPeriodEnd, 30),
        currentPeriodStart: sub.currentPeriodEnd,
        currentPeriodEnd: addDays(sub.currentPeriodEnd, 30),
        version: sub.version + 1,
      };
      next = {
        ...next,
        subscriptions: next.subscriptions.map((s) =>
          s.id === id ? updated : s,
        ),
        transitions: [
          ...next.transitions,
          pushTransition(next, id, sub.status, sub.status, "DOWNGRADE"),
        ],
      };
      next = refreshSnapshots(next, updated);
      continue;
    }

    // Cancel at period end
    if (
      sub.cancelAtPeriodEnd &&
      clock >= ms(sub.currentPeriodEnd) &&
      (sub.status === "ACTIVE" || sub.status === "TRIALING")
    ) {
      next = clearSnapshots(next, sub.subscriberType, sub.subscriberId);
      const updated: SubscriptionRecord = {
        ...sub,
        status: "CANCELED",
        canceledAt: next.scenarioClock,
        cancelAtPeriodEnd: false,
        version: sub.version + 1,
      };
      next = {
        ...next,
        subscriptions: next.subscriptions.map((s) =>
          s.id === id ? updated : s,
        ),
        transitions: [
          ...next.transitions,
          pushTransition(next, id, sub.status, "CANCELED", "CANCEL"),
        ],
      };
      continue;
    }

    // GRACE → EXPIRED when clock >= graceUntil
    if (
      sub.status === "GRACE" &&
      sub.graceUntil &&
      clock >= ms(sub.graceUntil)
    ) {
      next = clearSnapshots(next, sub.subscriberType, sub.subscriberId);
      const updated: SubscriptionRecord = {
        ...sub,
        status: "EXPIRED",
        graceUntil: null,
        scheduledPlanVersionId: null,
        version: sub.version + 1,
      };
      next = {
        ...next,
        subscriptions: next.subscriptions.map((s) =>
          s.id === id ? updated : s,
        ),
        transitions: [
          ...next.transitions,
          pushTransition(next, id, "GRACE", "EXPIRED", "RENEWAL"),
        ],
      };
    }
  }

  return next;
}

export function advanceClockDays(
  state: SubscriptionPreviewState,
  days: number,
): { state: SubscriptionPreviewState } {
  const clock = addDays(state.scenarioClock, days);
  let next: SubscriptionPreviewState = {
    ...state,
    scenarioClock: clock,
  };
  next = applyDueLifecycle(next);
  next = {
    ...next,
    labEvents: appendEvent(
      { ...state, scenarioClock: clock, labEvents: next.labEvents },
      {
        action: "advanceClockDays",
        effect: `Clock +${days}d → ${clock}`,
        kind: "applied",
      },
    ),
    notice: `Scenario clock advanced +${days}d (simulation).`,
  };
  return { state: next };
}

export function jumpToTrialEnd(
  state: SubscriptionPreviewState,
  subscriptionId?: string,
): { state: SubscriptionPreviewState; error?: string } {
  const sub =
    (subscriptionId
      ? state.subscriptions.find((s) => s.id === subscriptionId)
      : state.subscriptions.find(
          (s) => s.status === "TRIALING" && s.trialEnd,
        )) ?? null;
  if (!sub?.trialEnd) {
    return { state, error: "No trial end to jump to." };
  }
  let next: SubscriptionPreviewState = {
    ...state,
    scenarioClock: sub.trialEnd,
  };
  next = applyDueLifecycle(next);
  next = {
    ...next,
    labEvents: appendEvent(
      { ...state, scenarioClock: sub.trialEnd, labEvents: next.labEvents },
      {
        action: "jumpToTrialEnd",
        effect: `Clock → trial end ${sub.trialEnd}`,
        kind: "applied",
      },
    ),
    notice: "Jumped to trial end (simulation).",
  };
  return { state: next };
}

export function jumpToPeriodEnd(
  state: SubscriptionPreviewState,
  subscriptionId?: string,
): { state: SubscriptionPreviewState; error?: string } {
  const sub =
    (subscriptionId
      ? state.subscriptions.find((s) => s.id === subscriptionId)
      : state.subscriptions.find(
          (s) =>
            s.status === "ACTIVE" ||
            s.status === "TRIALING" ||
            s.cancelAtPeriodEnd ||
            s.scheduledPlanVersionId,
        )) ?? null;
  if (!sub) {
    return { state, error: "No period end to jump to." };
  }
  let next: SubscriptionPreviewState = {
    ...state,
    scenarioClock: sub.currentPeriodEnd,
  };
  next = applyDueLifecycle(next);
  next = {
    ...next,
    labEvents: appendEvent(
      {
        ...state,
        scenarioClock: sub.currentPeriodEnd,
        labEvents: next.labEvents,
      },
      {
        action: "jumpToPeriodEnd",
        effect: `Clock → period end ${sub.currentPeriodEnd}`,
        kind: "applied",
      },
    ),
    notice: "Jumped to period end (simulation).",
  };
  return { state: next };
}

export function jumpPastGrace(
  state: SubscriptionPreviewState,
  subscriptionId?: string,
): { state: SubscriptionPreviewState; error?: string } {
  const sub =
    (subscriptionId
      ? state.subscriptions.find((s) => s.id === subscriptionId)
      : state.subscriptions.find(
          (s) => s.status === "GRACE" && s.graceUntil,
        )) ?? null;
  if (!sub?.graceUntil) {
    return { state, error: "No grace window to jump past." };
  }
  const past = addDays(sub.graceUntil, 1);
  let next: SubscriptionPreviewState = {
    ...state,
    scenarioClock: past,
  };
  next = applyDueLifecycle(next);
  next = {
    ...next,
    labEvents: appendEvent(
      { ...state, scenarioClock: past, labEvents: next.labEvents },
      {
        action: "jumpPastGrace",
        effect: `Clock past grace → ${past}`,
        kind: "applied",
      },
    ),
    notice: "Jumped past grace → EXPIRED / FREE_DEFAULT (simulation).",
  };
  return { state: next };
}
