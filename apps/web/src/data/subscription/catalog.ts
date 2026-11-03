/**
 * Seed plan catalog — illustrative quotas/prices from subscription-api-plan §2.
 * DEMO PRICING — NOT FINAL.
 */

import type {
  PlanEntitlementRecord,
  PlanRecord,
  PlanVersionRecord,
} from "./types";

export const PLAN_USER_FREE = "plan-user-free";
export const PLAN_USER_PLUS = "plan-user-plus";
export const PLAN_COMMUNITY_FREE = "plan-community-free";
export const PLAN_COMMUNITY_PRO = "plan-community-pro";

export const PV_USER_FREE = "pv-user-free-1";
export const PV_USER_PLUS = "pv-user-plus-1";
export const PV_COMMUNITY_FREE = "pv-community-free-1";
export const PV_COMMUNITY_PRO = "pv-community-pro-1";

export const CATALOG_PLANS: PlanRecord[] = [
  {
    id: PLAN_USER_FREE,
    code: "USER_FREE",
    name: "Free",
    scope: "USER",
    tierRank: 0,
    state: "ACTIVE",
    billingPeriod: "MONTHLY",
    priceMinor: 0,
    currency: "USD",
    trialDays: null,
    effectiveFrom: "2026-01-01T00:00:00.000Z",
    effectiveTo: null,
    version: 1,
  },
  {
    id: PLAN_USER_PLUS,
    code: "USER_PLUS",
    name: "Plus",
    scope: "USER",
    tierRank: 10,
    state: "ACTIVE",
    billingPeriod: "MONTHLY",
    priceMinor: 1200,
    currency: "USD",
    trialDays: 14,
    effectiveFrom: "2026-01-01T00:00:00.000Z",
    effectiveTo: null,
    version: 1,
  },
  {
    id: PLAN_COMMUNITY_FREE,
    code: "COMMUNITY_FREE",
    name: "Community Free",
    scope: "COMMUNITY",
    tierRank: 0,
    state: "ACTIVE",
    billingPeriod: "MONTHLY",
    priceMinor: 0,
    currency: "USD",
    trialDays: null,
    effectiveFrom: "2026-01-01T00:00:00.000Z",
    effectiveTo: null,
    version: 1,
  },
  {
    id: PLAN_COMMUNITY_PRO,
    code: "COMMUNITY_PRO",
    name: "Community Pro",
    scope: "COMMUNITY",
    tierRank: 10,
    state: "ACTIVE",
    billingPeriod: "MONTHLY",
    priceMinor: 4900,
    currency: "USD",
    trialDays: 14,
    effectiveFrom: "2026-01-01T00:00:00.000Z",
    effectiveTo: null,
    version: 1,
  },
];

export const CATALOG_VERSIONS: PlanVersionRecord[] = [
  {
    id: PV_USER_FREE,
    planId: PLAN_USER_FREE,
    revision: 1,
    validFrom: "2026-01-01T00:00:00.000Z",
    validTo: null,
  },
  {
    id: PV_USER_PLUS,
    planId: PLAN_USER_PLUS,
    revision: 1,
    validFrom: "2026-01-01T00:00:00.000Z",
    validTo: null,
  },
  {
    id: PV_COMMUNITY_FREE,
    planId: PLAN_COMMUNITY_FREE,
    revision: 1,
    validFrom: "2026-01-01T00:00:00.000Z",
    validTo: null,
  },
  {
    id: PV_COMMUNITY_PRO,
    planId: PLAN_COMMUNITY_PRO,
    revision: 1,
    validFrom: "2026-01-01T00:00:00.000Z",
    validTo: null,
  },
];

function ent(
  id: string,
  planVersionId: string,
  featureKey: PlanEntitlementRecord["featureKey"],
  quotaLimit: number | null,
  availability: PlanEntitlementRecord["availability"] = "ACTIVE",
  isEnabled = true,
): PlanEntitlementRecord {
  return {
    id,
    planVersionId,
    featureKey,
    isEnabled,
    quotaLimit,
    quotaPeriod: featureKey.includes("month") ? "MONTH" : null,
    dimension: null,
    overagePolicy: "REJECT",
    availability,
  };
}

export const CATALOG_ENTITLEMENTS: PlanEntitlementRecord[] = [
  // USER FREE
  ent("pe-uf-owned", PV_USER_FREE, "community.owned_max", 5),
  ent("pe-uf-ai", PV_USER_FREE, "ai.tokens_month", 0, "PLANNED", false),
  // USER PLUS
  ent("pe-up-owned", PV_USER_PLUS, "community.owned_max", 50),
  ent("pe-up-ai", PV_USER_PLUS, "ai.tokens_month", 200_000, "PLANNED", true),
  // COMMUNITY FREE
  ent("pe-cf-members", PV_COMMUNITY_FREE, "community.member_limit", 500),
  ent("pe-cf-channels", PV_COMMUNITY_FREE, "community.channel_max", 100),
  ent("pe-cf-attach", PV_COMMUNITY_FREE, "message.attachment_max_mb", 10),
  ent("pe-cf-storage", PV_COMMUNITY_FREE, "upload.storage_mb_month", 1024),
  ent("pe-cf-ai", PV_COMMUNITY_FREE, "ai.tokens_month", 0, "PLANNED", false),
  ent("pe-cf-live", PV_COMMUNITY_FREE, "media.live_minutes_month", 0, "PLANNED", false),
  // COMMUNITY PRO
  ent("pe-cp-members", PV_COMMUNITY_PRO, "community.member_limit", 50_000),
  ent("pe-cp-channels", PV_COMMUNITY_PRO, "community.channel_max", 500),
  ent("pe-cp-attach", PV_COMMUNITY_PRO, "message.attachment_max_mb", 100),
  ent("pe-cp-storage", PV_COMMUNITY_PRO, "upload.storage_mb_month", 51_200),
  ent("pe-cp-ai", PV_COMMUNITY_PRO, "ai.tokens_month", 2_000_000, "PLANNED", true),
  ent("pe-cp-live", PV_COMMUNITY_PRO, "media.live_minutes_month", 3000, "PLANNED", true),
];
