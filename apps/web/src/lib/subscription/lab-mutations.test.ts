/**
 * Run: node --test --experimental-strip-types src/lib/subscription/lab-mutations.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  CATALOG_ENTITLEMENTS,
  CATALOG_PLANS,
  CATALOG_VERSIONS,
} from "../../data/subscription/catalog.ts";
import type {
  SubscriptionPreviewState,
  SubscriptionRecord,
  UsagePeriod,
} from "../../data/subscription/types.ts";
import { DEMO_USER_ID } from "../../data/subscription/types.ts";
import { jumpPastGrace } from "./clock.ts";
import { markInvoicePaid } from "./invoice-lab.ts";
import { subscribeOrUpgrade } from "./mutations.ts";
import { commitQuota, releaseQuota, reserveQuota } from "./quota.ts";
import {
  currentSubscription,
  entitlementFor,
  resolveEntitlements,
} from "./selectors.ts";

const CLOCK = "2026-11-03T08:00:00.000Z";
const PV_USER_PLUS = "pv-user-plus-1";

function baseState(
  overrides: Partial<SubscriptionPreviewState> = {},
): SubscriptionPreviewState {
  return {
    scenarioClock: CLOCK,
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
    ...overrides,
  };
}

function graceSub(): SubscriptionRecord {
  return {
    id: "sub-grace",
    subscriberType: "USER",
    subscriberId: DEMO_USER_ID,
    planVersionId: PV_USER_PLUS,
    status: "GRACE",
    graceUntil: "2026-11-08T08:00:00.000Z",
    startedAt: "2026-10-01T08:00:00.000Z",
    currentPeriodStart: "2026-10-01T08:00:00.000Z",
    currentPeriodEnd: "2026-11-01T08:00:00.000Z",
    cancelAtPeriodEnd: false,
    canceledAt: null,
    trialEnd: null,
    billingEpoch: 3,
    version: 3,
    nextTransitionAt: "2026-11-08T08:00:00.000Z",
    scheduledPlanVersionId: null,
  };
}

describe("lab mutations", () => {
  it("FREE rowless resolves FREE_DEFAULT entitlements", () => {
    const state = baseState();
    const ents = resolveEntitlements(state, "USER", DEMO_USER_ID);
    assert.ok(ents.length > 0);
    assert.ok(ents.every((e) => e.source === "FREE_DEFAULT"));
    assert.equal(currentSubscription(state, "USER", DEMO_USER_ID), null);
  });

  it("duplicate event_key skips markInvoicePaid", () => {
    let state = baseState();
    const up = subscribeOrUpgrade(state, {
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      planCode: "USER_PLUS",
      idempotencyKey: "inv-dup-1",
    });
    state = up.state;
    // Force ACTIVE + ISSUED invoice if trial skipped invoice
    if (state.invoices.length === 0) {
      state = {
        ...state,
        invoices: [
          {
            id: "inv-dup-1",
            subscriberType: "USER",
            subscriberId: DEMO_USER_ID,
            subscriptionId: state.subscriptions[0]!.id,
            invoiceNumber: "INV-DEMO-DUP001",
            status: "ISSUED",
            periodStart: CLOCK,
            periodEnd: CLOCK,
            subtotalMinor: 999,
            taxMinor: 0,
            totalMinor: 999,
            currency: "USD",
            issuedAt: CLOCK,
            dueAt: CLOCK,
            paidAt: null,
            lines: [],
          },
        ],
      };
    }
    const invId = state.invoices[0]!.id;
    const first = markInvoicePaid(state, invId, "evt-pay-1");
    assert.equal(first.state.invoices[0]!.status, "PAID");
    const second = markInvoicePaid(first.state, invId, "evt-pay-1");
    assert.equal(
      second.state.labEvents.some((e) => e.kind === "skipped_duplicate"),
      true,
    );
    assert.equal(
      second.state.invoices.filter((i) => i.status === "PAID").length,
      1,
    );
  });

  it("quota reserve rejects over hard_limit", () => {
    const usage: UsagePeriod = {
      id: "u1",
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      featureKey: "community.owned_max",
      periodStart: CLOCK,
      periodEnd: CLOCK,
      consumed: 2,
      reserved: 0,
      hardLimit: 3,
      counterVersion: 1,
    };
    const state = baseState({ usagePeriods: [usage] });
    const ok = reserveQuota(state, {
      operationKey: "op-1",
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      featureKey: "community.owned_max",
      units: 1,
    });
    assert.equal(ok.error, undefined);
    assert.equal(ok.state.usagePeriods[0]!.reserved, 1);

    const over = reserveQuota(ok.state, {
      operationKey: "op-2",
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      featureKey: "community.owned_max",
      units: 1,
    });
    assert.ok(over.error);
    assert.equal(
      over.state.labEvents.some((e) => e.kind === "rejected"),
      true,
    );
    assert.equal(over.state.usagePeriods[0]!.reserved, 1);
  });

  it("quota commit then duplicate commit skips", () => {
    const usage: UsagePeriod = {
      id: "u1",
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      featureKey: "community.owned_max",
      periodStart: CLOCK,
      periodEnd: CLOCK,
      consumed: 1,
      reserved: 0,
      hardLimit: 5,
      counterVersion: 1,
    };
    let state = baseState({ usagePeriods: [usage] });
    state = reserveQuota(state, {
      operationKey: "op-commit",
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      featureKey: "community.owned_max",
      units: 2,
    }).state;
    const committed = commitQuota(state, "op-commit");
    assert.equal(committed.error, undefined);
    assert.equal(committed.state.usagePeriods[0]!.consumed, 3);
    assert.equal(committed.state.usagePeriods[0]!.reserved, 0);
    const dup = commitQuota(committed.state, "op-commit");
    assert.equal(
      dup.state.labEvents.some((e) => e.kind === "skipped_duplicate"),
      true,
    );
    assert.equal(dup.state.usagePeriods[0]!.consumed, 3);
  });

  it("quota release and unknown key reject", () => {
    const usage: UsagePeriod = {
      id: "u1",
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      featureKey: "community.owned_max",
      periodStart: CLOCK,
      periodEnd: CLOCK,
      consumed: 1,
      reserved: 0,
      hardLimit: 5,
      counterVersion: 1,
    };
    let state = baseState({ usagePeriods: [usage] });
    state = reserveQuota(state, {
      operationKey: "op-rel",
      subscriberType: "USER",
      subscriberId: DEMO_USER_ID,
      featureKey: "community.owned_max",
      units: 2,
    }).state;
    const released = releaseQuota(state, "op-rel");
    assert.equal(released.error, undefined);
    assert.equal(released.state.usagePeriods[0]!.reserved, 0);
    assert.equal(released.state.usagePeriods[0]!.consumed, 1);
    const unknown = releaseQuota(released.state, "op-missing");
    assert.ok(unknown.error);
  });

  it("jump past grace → EXPIRED and FREE_DEFAULT", () => {
    const sub = graceSub();
    const state = baseState({
      userScenario: "user-grace",
      subscriptions: [sub],
      snapshots: [
        {
          id: "snap-1",
          subscriberType: "USER",
          subscriberId: DEMO_USER_ID,
          featureKey: "community.owned_max",
          allowed: true,
          hardLimit: 50,
          effectiveFrom: CLOCK,
          expiresAt: null,
          policyVersion: 1,
          sourceSubscriptionId: sub.id,
          source: "SNAPSHOT",
        },
      ],
    });
    const result = jumpPastGrace(state, sub.id);
    assert.equal(result.error, undefined);
    const expired = result.state.subscriptions.find((s) => s.id === sub.id);
    assert.equal(expired?.status, "EXPIRED");
    assert.equal(currentSubscription(result.state, "USER", DEMO_USER_ID), null);
    const owned = entitlementFor(
      result.state,
      "USER",
      DEMO_USER_ID,
      "community.owned_max",
    );
    assert.equal(owned?.source, "FREE_DEFAULT");
  });

  it("COMMUNITY FREE → PRO syncs usage hardLimit", () => {
    const communityId = "cw-pixel-forge";
    const state = baseState({
      labScope: "COMMUNITY",
      labSubscriberId: communityId,
      usagePeriods: [
        {
          id: "u-members",
          subscriberType: "COMMUNITY",
          subscriberId: communityId,
          featureKey: "community.member_limit",
          periodStart: CLOCK,
          periodEnd: CLOCK,
          consumed: 460,
          reserved: 0,
          hardLimit: 500,
          counterVersion: 1,
        },
        {
          id: "u-channels",
          subscriberType: "COMMUNITY",
          subscriberId: communityId,
          featureKey: "community.channel_max",
          periodStart: CLOCK,
          periodEnd: CLOCK,
          consumed: 92,
          reserved: 0,
          hardLimit: 100,
          counterVersion: 1,
        },
      ],
    });
    const result = subscribeOrUpgrade(state, {
      subscriberType: "COMMUNITY",
      subscriberId: communityId,
      planCode: "COMMUNITY_PRO",
      idempotencyKey: "idem-comm-pro",
    });
    assert.equal(result.error, undefined);
    const members = result.state.usagePeriods.find(
      (p) => p.featureKey === "community.member_limit",
    );
    const channels = result.state.usagePeriods.find(
      (p) => p.featureKey === "community.channel_max",
    );
    assert.equal(members?.hardLimit, 50_000);
    assert.equal(channels?.hardLimit, 500);
    assert.equal(members?.consumed, 460);
  });

  it("stale billing_epoch is ignored; epoch stays monotonic", () => {
    const sub = graceSub();
    const state = baseState({
      subscriptions: [sub],
      invoices: [
        {
          id: "inv-stale",
          subscriberType: "USER",
          subscriberId: DEMO_USER_ID,
          subscriptionId: sub.id,
          invoiceNumber: "INV-DEMO-STALE",
          status: "ISSUED",
          periodStart: CLOCK,
          periodEnd: CLOCK,
          subtotalMinor: 999,
          taxMinor: 0,
          totalMinor: 999,
          currency: "USD",
          issuedAt: CLOCK,
          dueAt: CLOCK,
          paidAt: null,
          lines: [],
        },
      ],
    });
    const result = markInvoicePaid(state, "inv-stale", "evt-stale", 1);
    assert.equal(result.state.invoices[0]!.status, "ISSUED");
    assert.equal(
      result.state.labEvents.some((e) => e.kind === "ignored_stale"),
      true,
    );
    assert.equal(
      result.state.subscriptions.find((s) => s.id === sub.id)?.billingEpoch,
      3,
    );
  });
});
