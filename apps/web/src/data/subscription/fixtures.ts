/**
 * Deterministic Membership Studio fixture engine.
 * Tied to community worlds cw-signal-lab / cw-pixel-forge / cw-orbit-ai.
 */

import {
  CATALOG_ENTITLEMENTS,
  CATALOG_PLANS,
  CATALOG_VERSIONS,
  PV_COMMUNITY_FREE,
  PV_COMMUNITY_PRO,
  PV_USER_PLUS,
} from "./catalog";
import type {
  EntitlementSnapshot,
  InvoiceRecord,
  PlanEntitlementRecord,
  SubscriptionPreviewState,
  SubscriptionRecord,
  SubscriptionScenarioId,
  SubscriptionTransition,
  UsagePeriod,
} from "./types";
import { DEMO_USER_ID } from "./types";

function snapshotsFromEntitlements(
  subscriberType: EntitlementSnapshot["subscriberType"],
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

export const COMMUNITY_PRO_ID = "cw-signal-lab";
export const COMMUNITY_FREE_NEAR_CAP_ID = "cw-pixel-forge";
export const COMMUNITY_DOWNGRADE_ID = "cw-orbit-ai";

const CLOCK = "2026-11-03T08:00:00.000Z";

function period(startOffsetDays: number, endOffsetDays: number) {
  const start = new Date(CLOCK);
  start.setUTCDate(start.getUTCDate() + startOffsetDays);
  const end = new Date(CLOCK);
  end.setUTCDate(end.getUTCDate() + endOffsetDays);
  return {
    start: start.toISOString(),
    end: end.toISOString(),
  };
}

function makeUsage(
  id: string,
  subscriberType: UsagePeriod["subscriberType"],
  subscriberId: string,
  featureKey: UsagePeriod["featureKey"],
  consumed: number,
  hardLimit: number | null,
): UsagePeriod {
  const p = period(-5, 25);
  return {
    id,
    subscriberType,
    subscriberId,
    featureKey,
    periodStart: p.start,
    periodEnd: p.end,
    consumed,
    reserved: 0,
    hardLimit,
    counterVersion: 1,
  };
}

function buildUserSub(
  scenario: SubscriptionScenarioId,
): {
  subs: SubscriptionRecord[];
  transitions: SubscriptionTransition[];
  invoices: InvoiceRecord[];
  ownedCount: number;
} {
  const p = period(-10, 20);
  if (scenario === "user-free") {
    return { subs: [], transitions: [], invoices: [], ownedCount: 1 };
  }

  const base: SubscriptionRecord = {
    id: "sub-user-1",
    subscriberType: "USER",
    subscriberId: DEMO_USER_ID,
    planVersionId: PV_USER_PLUS,
    status: "ACTIVE",
    graceUntil: null,
    startedAt: p.start,
    currentPeriodStart: p.start,
    currentPeriodEnd: p.end,
    cancelAtPeriodEnd: false,
    canceledAt: null,
    trialEnd: null,
    billingEpoch: 1,
    version: 1,
  };

  if (scenario === "user-plus-active") {
    return {
      subs: [base],
      transitions: [
        {
          id: "tr-u1",
          subscriptionId: base.id,
          fromStatus: "NONE",
          toStatus: "ACTIVE",
          effectiveAt: p.start,
          cause: "UPGRADE",
          eventId: "ev-u1",
        },
      ],
      invoices: [
        makeInvoice(
          "inv-u-paid",
          "INV-2026-1001",
          "PAID",
          DEMO_USER_ID,
          "USER",
          base.id,
          1200,
          0,
          true,
        ),
      ],
      ownedCount: 8,
    };
  }

  if (scenario === "user-plus-trial") {
    const trialEnd = period(0, 10).end;
    return {
      subs: [
        {
          ...base,
          status: "TRIALING",
          trialEnd,
          nextTransitionAt: trialEnd,
        },
      ],
      transitions: [
        {
          id: "tr-u-trial",
          subscriptionId: base.id,
          fromStatus: "NONE",
          toStatus: "TRIALING",
          effectiveAt: p.start,
          cause: "TRIAL_END",
          eventId: "ev-u-trial",
        },
      ],
      invoices: [],
      ownedCount: 2,
    };
  }

  if (scenario === "user-past-due") {
    return {
      subs: [{ ...base, status: "PAST_DUE", billingEpoch: 2 }],
      transitions: [
        {
          id: "tr-u-pd",
          subscriptionId: base.id,
          fromStatus: "ACTIVE",
          toStatus: "PAST_DUE",
          effectiveAt: CLOCK,
          cause: "PAYMENT",
          eventId: "ev-u-pd",
        },
      ],
      invoices: [
        makeInvoice(
          "inv-u-issued",
          "INV-2026-1002",
          "ISSUED",
          DEMO_USER_ID,
          "USER",
          base.id,
          1200,
          0,
          false,
        ),
      ],
      ownedCount: 8,
    };
  }

  if (scenario === "user-grace") {
    const graceUntil = period(0, 5).end;
    return {
      subs: [
        {
          ...base,
          status: "GRACE",
          graceUntil,
          nextTransitionAt: graceUntil,
          billingEpoch: 3,
        },
      ],
      transitions: [
        {
          id: "tr-u-grace",
          subscriptionId: base.id,
          fromStatus: "PAST_DUE",
          toStatus: "GRACE",
          effectiveAt: CLOCK,
          cause: "PAYMENT",
          eventId: "ev-u-grace",
        },
      ],
      invoices: [
        makeInvoice(
          "inv-u-void",
          "INV-2026-1003",
          "VOID",
          DEMO_USER_ID,
          "USER",
          base.id,
          1200,
          0,
          false,
        ),
      ],
      ownedCount: 8,
    };
  }

  // user-expired
  return {
    subs: [
      {
        ...base,
        status: "EXPIRED",
        canceledAt: CLOCK,
        cancelAtPeriodEnd: false,
      },
    ],
    transitions: [
      {
        id: "tr-u-exp",
        subscriptionId: base.id,
        fromStatus: "GRACE",
        toStatus: "EXPIRED",
        effectiveAt: CLOCK,
        cause: "RENEWAL",
        eventId: "ev-u-exp",
      },
    ],
    invoices: [],
    ownedCount: 3,
  };
}

function makeInvoice(
  id: string,
  number: string,
  status: InvoiceRecord["status"],
  subscriberId: string,
  subscriberType: InvoiceRecord["subscriberType"],
  subscriptionId: string,
  subtotal: number,
  tax: number,
  paid: boolean,
): InvoiceRecord {
  const p = period(-30, 0);
  const total = subtotal + tax;
  return {
    id,
    subscriberType,
    subscriberId,
    subscriptionId,
    invoiceNumber: number,
    status,
    periodStart: p.start,
    periodEnd: p.end,
    subtotalMinor: subtotal,
    taxMinor: tax,
    totalMinor: total,
    currency: "USD",
    issuedAt: CLOCK,
    dueAt: period(0, 7).end,
    paidAt: paid ? CLOCK : null,
    lines: [
      {
        id: `${id}-line-1`,
        invoiceId: id,
        featureKey: null,
        description:
          subscriberType === "USER"
            ? "Plus membership (demo)"
            : "Community Pro (demo)",
        quantity: 1,
        unitPriceMinor: subtotal,
        amountMinor: subtotal,
      },
    ],
  };
}

function buildCommunityBundle(
  communityId: string,
  scenario: SubscriptionScenarioId,
): {
  subs: SubscriptionRecord[];
  transitions: SubscriptionTransition[];
  invoices: InvoiceRecord[];
  usage: UsagePeriod[];
} {
  const p = period(-12, 18);

  if (scenario === "community-free-near-cap") {
    return {
      subs: [],
      transitions: [],
      invoices: [],
      usage: [
        makeUsage(
          `u-${communityId}-members`,
          "COMMUNITY",
          communityId,
          "community.member_limit",
          460,
          500,
        ),
        makeUsage(
          `u-${communityId}-channels`,
          "COMMUNITY",
          communityId,
          "community.channel_max",
          92,
          100,
        ),
        makeUsage(
          `u-${communityId}-storage`,
          "COMMUNITY",
          communityId,
          "upload.storage_mb_month",
          900,
          1024,
        ),
      ],
    };
  }

  const pro: SubscriptionRecord = {
    id: `sub-${communityId}`,
    subscriberType: "COMMUNITY",
    subscriberId: communityId,
    planVersionId: PV_COMMUNITY_PRO,
    status: "ACTIVE",
    graceUntil: null,
    startedAt: p.start,
    currentPeriodStart: p.start,
    currentPeriodEnd: p.end,
    cancelAtPeriodEnd: false,
    canceledAt: null,
    trialEnd: null,
    billingEpoch: 1,
    version: 1,
  };

  if (scenario === "community-pro-downgrade") {
    return {
      subs: [
        {
          ...pro,
          scheduledPlanVersionId: PV_COMMUNITY_FREE,
          nextTransitionAt: p.end,
        },
      ],
      transitions: [
        {
          id: `tr-${communityId}-dg`,
          subscriptionId: pro.id,
          fromStatus: "ACTIVE",
          toStatus: "ACTIVE",
          effectiveAt: CLOCK,
          cause: "DOWNGRADE",
          eventId: `ev-${communityId}-dg`,
        },
      ],
      invoices: [
        makeInvoice(
          `inv-${communityId}-1`,
          "INV-2026-2001",
          "PAID",
          communityId,
          "COMMUNITY",
          pro.id,
          4900,
          0,
          true,
        ),
      ],
      usage: [
        makeUsage(
          `u-${communityId}-members`,
          "COMMUNITY",
          communityId,
          "community.member_limit",
          1200,
          50_000,
        ),
        makeUsage(
          `u-${communityId}-channels`,
          "COMMUNITY",
          communityId,
          "community.channel_max",
          140,
          500,
        ),
        makeUsage(
          `u-${communityId}-storage`,
          "COMMUNITY",
          communityId,
          "upload.storage_mb_month",
          8_000,
          51_200,
        ),
      ],
    };
  }

  // community-pro-active
  return {
    subs: [pro],
    transitions: [
      {
        id: `tr-${communityId}-act`,
        subscriptionId: pro.id,
        fromStatus: "NONE",
        toStatus: "ACTIVE",
        effectiveAt: p.start,
        cause: "UPGRADE",
        eventId: `ev-${communityId}-act`,
      },
    ],
    invoices: [
      makeInvoice(
        `inv-${communityId}-paid`,
        "INV-2026-2002",
        "PAID",
        communityId,
        "COMMUNITY",
        pro.id,
        4900,
        0,
        true,
      ),
      makeInvoice(
        `inv-${communityId}-iss`,
        "INV-2026-2003",
        "ISSUED",
        communityId,
        "COMMUNITY",
        pro.id,
        4900,
        0,
        false,
      ),
    ],
    usage: [
      makeUsage(
        `u-${communityId}-members`,
        "COMMUNITY",
        communityId,
        "community.member_limit",
        320,
        50_000,
      ),
      makeUsage(
        `u-${communityId}-channels`,
        "COMMUNITY",
        communityId,
        "community.channel_max",
        28,
        500,
      ),
      makeUsage(
        `u-${communityId}-attach`,
        "COMMUNITY",
        communityId,
        "message.attachment_max_mb",
        0,
        100,
      ),
      makeUsage(
        `u-${communityId}-storage`,
        "COMMUNITY",
        communityId,
        "upload.storage_mb_month",
        4200,
        51_200,
      ),
    ],
  };
}

export function buildInitialPreviewState(
  userScenario: SubscriptionScenarioId = "user-plus-active",
): SubscriptionPreviewState {
  const user = buildUserSub(userScenario);
  const communityMap: Record<string, SubscriptionScenarioId> = {
    [COMMUNITY_PRO_ID]: "community-pro-active",
    [COMMUNITY_FREE_NEAR_CAP_ID]: "community-free-near-cap",
    [COMMUNITY_DOWNGRADE_ID]: "community-pro-downgrade",
  };

  let subs = [...user.subs];
  let transitions = [...user.transitions];
  let invoices = [...user.invoices];
  let usage: UsagePeriod[] = [];

  if (userScenario === "user-plus-active" || userScenario === "user-plus-trial") {
    usage.push(
      makeUsage(
        "u-user-owned",
        "USER",
        DEMO_USER_ID,
        "community.owned_max",
        user.ownedCount,
        50,
      ),
    );
  } else {
    usage.push(
      makeUsage(
        "u-user-owned",
        "USER",
        DEMO_USER_ID,
        "community.owned_max",
        user.ownedCount,
        5,
      ),
    );
  }

  for (const [cid, sc] of Object.entries(communityMap)) {
    const bundle = buildCommunityBundle(cid, sc);
    subs = [...subs, ...bundle.subs];
    transitions = [...transitions, ...bundle.transitions];
    invoices = [...invoices, ...bundle.invoices];
    usage = [...usage, ...bundle.usage];
  }

  const snapshots = [];
  for (const s of subs) {
    if (
      s.status === "EXPIRED" ||
      s.status === "CANCELED"
    ) {
      continue;
    }
    const ents = CATALOG_ENTITLEMENTS.filter(
      (e) => e.planVersionId === s.planVersionId,
    );
    snapshots.push(
      ...snapshotsFromEntitlements(
        s.subscriberType,
        s.subscriberId,
        s.id,
        ents,
        CLOCK,
      ),
    );
  }

  return {
    scenarioClock: CLOCK,
    userScenario,
    communityScenarioById: communityMap,
    canManageCommunityBilling: true,
    labScope: "USER",
    labSubscriberId: DEMO_USER_ID,
    plans: CATALOG_PLANS,
    planVersions: CATALOG_VERSIONS,
    planEntitlements: CATALOG_ENTITLEMENTS,
    subscriptions: subs,
    snapshots,
    usagePeriods: usage,
    usageReservations: [],
    transitions,
    invoices,
    processedEventKeys: [],
    labEvents: [],
    ownedCommunityCount: user.ownedCount,
    notice: null,
  };
}

export function clonePreviewState(
  state: SubscriptionPreviewState,
): SubscriptionPreviewState {
  return structuredClone(state);
}
