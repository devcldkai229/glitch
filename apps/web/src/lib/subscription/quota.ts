/**
 * Pure quota reserve / commit / release for Membership Scenario Lab.
 * Leaf module — no @/ imports (node:test).
 */

import type {
  FeatureKey,
  LabEvent,
  SubscriberType,
  SubscriptionPreviewState,
  UsagePeriod,
  UsageReservation,
} from "../../data/subscription/types";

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

function findPeriod(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
  featureKey: FeatureKey,
): UsagePeriod | undefined {
  return state.usagePeriods.find(
    (p) =>
      p.subscriberType === subscriberType &&
      p.subscriberId === subscriberId &&
      p.featureKey === featureKey,
  );
}

function reservedUnits(
  state: SubscriptionPreviewState,
  subscriberType: SubscriberType,
  subscriberId: string,
  featureKey: FeatureKey,
): number {
  return state.usageReservations
    .filter(
      (r) =>
        r.subscriberType === subscriberType &&
        r.subscriberId === subscriberId &&
        r.featureKey === featureKey &&
        r.state === "RESERVED",
    )
    .reduce((sum, r) => sum + r.units, 0);
}

export type QuotaInput = {
  operationKey: string;
  subscriberType: SubscriberType;
  subscriberId: string;
  featureKey: FeatureKey;
  units: number;
};

export function reserveQuota(
  state: SubscriptionPreviewState,
  input: QuotaInput,
): { state: SubscriptionPreviewState; error?: string } {
  const existing = state.usageReservations.find(
    (r) => r.operationKey === input.operationKey,
  );
  if (existing) {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "reserveQuota",
          effect: `Duplicate operation_key ${input.operationKey}`,
          kind: "skipped_duplicate",
          eventKey: input.operationKey,
        }),
        notice: "Skipped duplicate reserve (operation_key).",
      },
    };
  }

  const period = findPeriod(
    state,
    input.subscriberType,
    input.subscriberId,
    input.featureKey,
  );
  const hardLimit = period?.hardLimit ?? null;
  if (hardLimit == null) {
    const nextState = {
      ...state,
      labEvents: appendEvent(state, {
        action: "reserveQuota",
        effect: `No hard_limit for ${input.featureKey}`,
        kind: "rejected",
        eventKey: input.operationKey,
      }),
      notice: "Quota reserve rejected — feature has no hard limit.",
    };
    return { state: nextState, error: nextState.notice ?? undefined };
  }

  const reserved = reservedUnits(
    state,
    input.subscriberType,
    input.subscriberId,
    input.featureKey,
  );
  const consumed = period?.consumed ?? 0;
  if (consumed + reserved + input.units > hardLimit) {
    const nextState = {
      ...state,
      labEvents: appendEvent(state, {
        action: "reserveQuota",
        effect: `Over limit: ${consumed}+${reserved}+${input.units} > ${hardLimit}`,
        kind: "rejected",
        eventKey: input.operationKey,
      }),
      notice: "Quota reserve rejected — would exceed hard_limit.",
    };
    return { state: nextState, error: nextState.notice ?? undefined };
  }

  const reservation: UsageReservation = {
    operationKey: input.operationKey,
    subscriberType: input.subscriberType,
    subscriberId: input.subscriberId,
    featureKey: input.featureKey,
    units: input.units,
    state: "RESERVED",
  };

  return {
    state: {
      ...state,
      usageReservations: [...state.usageReservations, reservation],
      usagePeriods: state.usagePeriods.map((p) =>
        p.id === period?.id
          ? { ...p, reserved: p.reserved + input.units }
          : p,
      ),
      labEvents: appendEvent(state, {
        action: "reserveQuota",
        effect: `Reserved ${input.units} ${input.featureKey}`,
        kind: "applied",
        eventKey: input.operationKey,
      }),
      notice: `Reserved ${input.units} units (simulation).`,
    },
  };
}

export function commitQuota(
  state: SubscriptionPreviewState,
  operationKey: string,
): { state: SubscriptionPreviewState; error?: string } {
  const idx = state.usageReservations.findIndex(
    (r) => r.operationKey === operationKey,
  );
  if (idx < 0) {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "commitQuota",
          effect: `Unknown operation_key ${operationKey}`,
          kind: "rejected",
          eventKey: operationKey,
        }),
        notice: "Commit rejected — unknown operation_key.",
      },
      error: "Unknown operation_key.",
    };
  }
  const res = state.usageReservations[idx]!;
  if (res.state !== "RESERVED") {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "commitQuota",
          effect: `Already ${res.state}`,
          kind: "skipped_duplicate",
          eventKey: operationKey,
        }),
        notice: `Skipped — reservation already ${res.state}.`,
      },
    };
  }

  const reservations = state.usageReservations.map((r, i) =>
    i === idx ? { ...r, state: "COMMITTED" as const } : r,
  );
  const periods = state.usagePeriods.map((p) => {
    if (
      p.subscriberType !== res.subscriberType ||
      p.subscriberId !== res.subscriberId ||
      p.featureKey !== res.featureKey
    ) {
      return p;
    }
    return {
      ...p,
      reserved: Math.max(0, p.reserved - res.units),
      consumed: p.consumed + res.units,
    };
  });

  return {
    state: {
      ...state,
      usageReservations: reservations,
      usagePeriods: periods,
      labEvents: appendEvent(state, {
        action: "commitQuota",
        effect: `Committed ${res.units} ${res.featureKey}`,
        kind: "applied",
        eventKey: operationKey,
      }),
      notice: "Quota committed (simulation).",
    },
  };
}

export function releaseQuota(
  state: SubscriptionPreviewState,
  operationKey: string,
): { state: SubscriptionPreviewState; error?: string } {
  const idx = state.usageReservations.findIndex(
    (r) => r.operationKey === operationKey,
  );
  if (idx < 0) {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "releaseQuota",
          effect: `Unknown operation_key ${operationKey}`,
          kind: "rejected",
          eventKey: operationKey,
        }),
        notice: "Release rejected — unknown operation_key.",
      },
      error: "Unknown operation_key.",
    };
  }
  const res = state.usageReservations[idx]!;
  if (res.state !== "RESERVED") {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "releaseQuota",
          effect: `Already ${res.state}`,
          kind: "skipped_duplicate",
          eventKey: operationKey,
        }),
        notice: `Skipped — reservation already ${res.state}.`,
      },
    };
  }

  const reservations = state.usageReservations.map((r, i) =>
    i === idx ? { ...r, state: "RELEASED" as const } : r,
  );
  const periods = state.usagePeriods.map((p) => {
    if (
      p.subscriberType !== res.subscriberType ||
      p.subscriberId !== res.subscriberId ||
      p.featureKey !== res.featureKey
    ) {
      return p;
    }
    return {
      ...p,
      reserved: Math.max(0, p.reserved - res.units),
    };
  });

  return {
    state: {
      ...state,
      usageReservations: reservations,
      usagePeriods: periods,
      labEvents: appendEvent(state, {
        action: "releaseQuota",
        effect: `Released ${res.units} ${res.featureKey}`,
        kind: "applied",
        eventKey: operationKey,
      }),
      notice: "Quota reservation released (simulation).",
    },
  };
}
