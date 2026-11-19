/**
 * Run: node --test --experimental-strip-types src/lib/subscription/mutations.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  CATALOG_ENTITLEMENTS,
  CATALOG_PLANS,
  CATALOG_VERSIONS,
} from "../../data/subscription/catalog.ts";
import type { SubscriptionPreviewState } from "../../data/subscription/types.ts";
import { DEMO_USER_ID } from "../../data/subscription/types.ts";
import {
  cancelAtPeriodEnd,
  resumeCancellation,
  subscribeOrUpgrade,
} from "./mutations.ts";
import { currentSubscription, entitlementFor } from "./selectors.ts";

function freeUserState(): SubscriptionPreviewState {
  return {
    scenarioClock: "2026-11-03T08:00:00.000Z",
    userScenario: "user-free",
    communityScenarioById: {},
    canManageCommunityBilling: true,
    labScope: "USER",
    labSubscriberId: DEMO_USER_ID,
    plans: CATALOG_PLANS,
    planVersions: CATALOG_VERSIONS,
    planEntitlements: CATALOG_ENTITLEMENTS,
    subscriptions: [],
    snapshots: [],
    usagePeriods: [],
    usageReservations: [],
    transitions: [],
    invoices: [],
    processedEventKeys: [],
    labEvents: [],
    ownedCommunityCount: 1,
    notice: null,
  };
}

describe("subscription mutations", () => {
  it("upgrades FREE → PLUS and issues invoice once", () => {
    const base = freeUserState();
    const first = subscribeOrUpgrade(base, {
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      planCode: "USER_PLUS",
      idempotencyKey: "idem-1",
    });
    assert.equal(first.error, undefined);
    const sub = currentSubscription(first.state, "USER", DEMO_USER_ID);
    assert.ok(sub);
    assert.ok(sub.status === "TRIALING" || sub.status === "ACTIVE");
    const owned = entitlementFor(
      first.state,
      "USER",
      DEMO_USER_ID,
      "community.owned_max",
    );
    assert.equal(owned?.hardLimit, 50);

    const second = subscribeOrUpgrade(first.state, {
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      planCode: "USER_PLUS",
      idempotencyKey: "idem-1",
    });
    // Already at tier or trial — should error or no-op without double invoice
    const invoiceCount = second.state.invoices.filter((i) => i.id === "idem-1")
      .length;
    assert.ok(invoiceCount <= 1);
  });

  it("cancel then resume", () => {
    let state = freeUserState();
    const up = subscribeOrUpgrade(state, {
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      planCode: "USER_PLUS",
      idempotencyKey: "idem-2",
    });
    state = up.state;
    const sub = currentSubscription(state, "USER", DEMO_USER_ID)!;
    // Force ACTIVE for cancel path
    state = {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === sub.id ? { ...s, status: "ACTIVE" as const, trialEnd: null } : s,
      ),
    };
    const canceled = cancelAtPeriodEnd(state, sub.id);
    assert.equal(canceled.error, undefined);
    assert.equal(
      canceled.state.subscriptions.find((s) => s.id === sub.id)?.cancelAtPeriodEnd,
      true,
    );
    const resumed = resumeCancellation(canceled.state, sub.id);
    assert.equal(resumed.error, undefined);
    assert.equal(
      resumed.state.subscriptions.find((s) => s.id === sub.id)?.cancelAtPeriodEnd,
      false,
    );
  });

  it("schedules downgrade for COMMUNITY_PRO → FREE", () => {
    let state = freeUserState();
    const up = subscribeOrUpgrade(state, {
      subscriberType: "COMMUNITY",
      subscriberId: "cw-test",
      planCode: "COMMUNITY_PRO",
      idempotencyKey: "idem-c1",
    });
    state = up.state;
    const sub = currentSubscription(state, "COMMUNITY", "cw-test")!;
    state = {
      ...state,
      subscriptions: state.subscriptions.map((s) =>
        s.id === sub.id ? { ...s, status: "ACTIVE" as const, trialEnd: null } : s,
      ),
    };
    const down = subscribeOrUpgrade(state, {
      subscriberType: "COMMUNITY",
      subscriberId: "cw-test",
      planCode: "COMMUNITY_FREE",
      idempotencyKey: "idem-c2",
    });
    assert.equal(down.error, undefined);
    const after = currentSubscription(down.state, "COMMUNITY", "cw-test");
    assert.ok(after?.scheduledPlanVersionId);
  });
});
