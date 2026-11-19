/**
 * Pure entitlement / billing selectors for Membership Studio preview.
 * Leaf-friendly for node:test (type-only imports).
 */

import type {
  EntitlementSnapshot,
  FeatureKey,
  PlanEntitlementRecord,
  PlanRecord,
  PlanVersionRecord,
  SubscriberType,
  SubscriptionPreviewState,
  SubscriptionRecord,
  UsagePeriod,
} from "../../data/subscription/types";

/** Keep in sync with data/subscription/catalog.ts */
const PV_USER_FREE = "pv-user-free-1";
const PV_COMMUNITY_FREE = "pv-community-free-1";

export type ResolvedEntitlement = {
  featureKey: FeatureKey;
  allowed: boolean;
  hardLimit: number | null;
  source: "SNAPSHOT" | "FREE_DEFAULT";
  availability: PlanEntitlementRecord["availability"];
};

export function currentSubscription(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
): SubscriptionRecord | null {
  const active = state.subscriptions.filter(
    (s) =>
      s.subscriberType === subscriberType &&
      s.subscriberId === subscriberId &&
      (s.status === "TRIALING" ||
        s.status === "ACTIVE" ||
        s.status === "PAST_DUE" ||
        s.status === "GRACE"),
  );
  return active[0] ?? null;
}

export function planForVersion(
  state: SubscriptionPreviewState,
  planVersionId: string,
): PlanRecord | undefined {
  const ver = state.planVersions.find((v) => v.id === planVersionId);
  if (!ver) return undefined;
  return state.plans.find((p) => p.id === ver.planId);
}

export function freePlanVersionId(scope: SubscriberType): string {
  return scope === "USER" ? PV_USER_FREE : PV_COMMUNITY_FREE;
}

function entitlementsForVersion(
  state: SubscriptionPreviewState,
  planVersionId: string,
): PlanEntitlementRecord[] {
  return state.planEntitlements.filter((e) => e.planVersionId === planVersionId);
}

/** Resolve effective entitlements — FREE default when no subscription row. */
export function resolveEntitlements(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
): ResolvedEntitlement[] {
  const sub = currentSubscription(state, subscriberType, subscriberId);
  const versionId = sub?.planVersionId ?? freePlanVersionId(subscriberType);
  const ents = entitlementsForVersion(state, versionId);
  const snaps = state.snapshots.filter(
    (s) =>
      s.subscriberType === subscriberType && s.subscriberId === subscriberId,
  );

  return ents.map((e) => {
    const snap = snaps.find((s) => s.featureKey === e.featureKey);
    if (snap && sub) {
      return {
        featureKey: e.featureKey,
        allowed: snap.allowed,
        hardLimit: snap.hardLimit,
        source: "SNAPSHOT" as const,
        availability: e.availability,
      };
    }
    return {
      featureKey: e.featureKey,
      allowed: e.isEnabled,
      hardLimit: e.quotaLimit,
      source: "FREE_DEFAULT" as const,
      availability: e.availability,
    };
  });
}

export function entitlementFor(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
  featureKey: FeatureKey,
): ResolvedEntitlement | undefined {
  return resolveEntitlements(state, subscriberType, subscriberId).find(
    (e) => e.featureKey === featureKey,
  );
}

export function usageFor(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
  featureKey: FeatureKey,
): UsagePeriod | undefined {
  return state.usagePeriods.find(
    (u) =>
      u.subscriberType === subscriberType &&
      u.subscriberId === subscriberId &&
      u.featureKey === featureKey,
  );
}

export function remainingQuota(
  consumed: number,
  reserved: number,
  hardLimit: number | null,
): number | null {
  if (hardLimit === null) return null;
  return Math.max(0, hardLimit - consumed - reserved);
}

export function usageRatio(
  consumed: number,
  reserved: number,
  hardLimit: number | null,
): number | null {
  if (hardLimit === null || hardLimit <= 0) return null;
  return Math.min(1, (consumed + reserved) / hardLimit);
}

export function isNearLimit(
  consumed: number,
  reserved: number,
  hardLimit: number | null,
  threshold = 0.85,
): boolean {
  const r = usageRatio(consumed, reserved, hardLimit);
  return r !== null && r >= threshold && r < 1;
}

export function isExhausted(
  consumed: number,
  reserved: number,
  hardLimit: number | null,
): boolean {
  if (hardLimit === null) return false;
  return consumed + reserved >= hardLimit;
}

export function displayPlanName(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
): string {
  const sub = currentSubscription(state, subscriberType, subscriberId);
  if (!sub || sub.status === "EXPIRED" || sub.status === "CANCELED") {
    return subscriberType === "USER" ? "Free" : "Community Free";
  }
  return planForVersion(state, sub.planVersionId)?.name ?? "Free";
}

export function snapshotsFromEntitlements(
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

export function planVersionByCode(
  state: SubscriptionPreviewState,
  code: string,
): PlanVersionRecord | undefined {
  const plan = state.plans.find((p) => p.code === code);
  if (!plan) return undefined;
  return state.planVersions.find((v) => v.planId === plan.id && !v.validTo);
}
