/**
 * Run: node --test --experimental-strip-types src/lib/subscription/selectors.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  CATALOG_ENTITLEMENTS,
  CATALOG_PLANS,
  CATALOG_VERSIONS,
  PV_USER_FREE,
} from "../../data/subscription/catalog.ts";
import type { SubscriptionPreviewState } from "../../data/subscription/types.ts";
import { DEMO_USER_ID } from "../../data/subscription/types.ts";
import {
  currentSubscription,
  entitlementFor,
  isExhausted,
  remainingQuota,
  resolveEntitlements,
} from "./selectors.ts";

function emptyState(): SubscriptionPreviewState {
  return {
    scenarioClock: "2026-11-03T08:00:00.000Z",
    userScenario: "user-free",
    communityScenarioById: {},
    canManageCommunityBilling: true,
    plans: CATALOG_PLANS,
    planVersions: CATALOG_VERSIONS,
    planEntitlements: CATALOG_ENTITLEMENTS,
    subscriptions: [],
    snapshots: [],
    usagePeriods: [],
    transitions: [],
    invoices: [],
    ownedCommunityCount: 1,
    notice: null,
  };
}

describe("subscription selectors", () => {
  it("FREE default when no subscription row", () => {
    const state = emptyState();
    assert.equal(currentSubscription(state, "USER", DEMO_USER_ID), null);
    const owned = entitlementFor(
      state,
      "USER",
      DEMO_USER_ID,
      "community.owned_max",
    );
    assert.equal(owned?.hardLimit, 5);
    assert.equal(owned?.source, "FREE_DEFAULT");
    const all = resolveEntitlements(state, "USER", DEMO_USER_ID);
    assert.ok(all.some((e) => e.featureKey === "community.owned_max"));
  });

  it("remaining and exhausted", () => {
    assert.equal(remainingQuota(5, 0, 5), 0);
    assert.equal(isExhausted(5, 0, 5), true);
    assert.equal(isExhausted(4, 0, 5), false);
  });

  it("free version id present in catalog", () => {
    assert.ok(CATALOG_VERSIONS.some((v) => v.id === PV_USER_FREE));
  });
});
