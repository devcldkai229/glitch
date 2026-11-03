"use client";

/**
 * In-memory Membership Studio preview. Refresh resets.
 * Not Subscription Service. Also powers Membership Scenario Lab.
 */

import { create } from "zustand";

import {
  buildInitialPreviewState,
  COMMUNITY_PRO_ID,
} from "@/data/subscription/fixtures";
import type {
  FeatureKey,
  SubscriberType,
  SubscriptionPreviewState,
  SubscriptionScenarioId,
} from "@/data/subscription/types";
import { DEMO_USER_ID } from "@/data/subscription/types";
import {
  advanceClockDays,
  jumpPastGrace,
  jumpToPeriodEnd,
  jumpToTrialEnd,
} from "@/lib/subscription/clock";
import {
  markInvoicePaid,
  voidInvoice,
} from "@/lib/subscription/invoice-lab";
import {
  advanceLifecycle,
  cancelAtPeriodEnd,
  defaultSubscriberId,
  resumeCancellation,
  simulatePaymentFailure,
  subscribeOrUpgrade,
} from "@/lib/subscription/mutations";
import {
  commitQuota,
  releaseQuota,
  reserveQuota,
} from "@/lib/subscription/quota";

type MutationResult = { ok: boolean; message: string };

type Store = SubscriptionPreviewState & {
  reset: () => void;
  resetFixture: () => void;
  setUserScenario: (id: SubscriptionScenarioId) => void;
  setCanManageCommunityBilling: (v: boolean) => void;
  setScenarioClock: (iso: string) => void;
  setLabSubject: (scope: SubscriberType, subscriberId: string) => void;
  clearNotice: () => void;
  changePlan: (input: {
    subscriberType: SubscriberType;
    subscriberId?: string;
    planCode: string;
  }) => MutationResult;
  cancelSubscription: (subscriptionId: string) => MutationResult;
  resumeSubscription: (subscriptionId: string) => MutationResult;
  failPayment: (subscriptionId: string) => MutationResult;
  advance: (subscriptionId: string) => MutationResult;
  advanceClock: (days: number) => MutationResult;
  jumpTrialEnd: (subscriptionId?: string) => MutationResult;
  jumpPeriodEnd: (subscriptionId?: string) => MutationResult;
  jumpGrace: (subscriptionId?: string) => MutationResult;
  reserveQuotaUnits: (input: {
    operationKey: string;
    featureKey: FeatureKey;
    units: number;
    subscriberType?: SubscriberType;
    subscriberId?: string;
  }) => MutationResult;
  commitQuotaUnits: (operationKey: string) => MutationResult;
  releaseQuotaUnits: (operationKey: string) => MutationResult;
  payInvoice: (
    invoiceId: string,
    eventKey: string,
    expectedBillingEpoch?: number,
  ) => MutationResult;
  voidInvoiceById: (
    invoiceId: string,
    eventKey: string,
    expectedBillingEpoch?: number,
  ) => MutationResult;
};

function apply(
  set: (partial: Partial<Store> | ((s: Store) => Partial<Store>)) => void,
  result: { state: SubscriptionPreviewState; error?: string },
): MutationResult {
  if (result.error) {
    // Still persist labEvents / notice when mutation logged a rejection
    set({ ...result.state });
    return { ok: false, message: result.error };
  }
  set({ ...result.state });
  return { ok: true, message: result.state.notice ?? "Updated (local preview)." };
}

export const useSubscriptionPreviewStore = create<Store>((set, get) => ({
  ...buildInitialPreviewState("user-plus-active"),
  reset: () => set({ ...buildInitialPreviewState(get().userScenario) }),
  resetFixture: () => set({ ...buildInitialPreviewState(get().userScenario) }),
  setUserScenario: (id) => set({ ...buildInitialPreviewState(id) }),
  setCanManageCommunityBilling: (v) => set({ canManageCommunityBilling: v }),
  setScenarioClock: (iso) => set({ scenarioClock: iso }),
  setLabSubject: (scope, subscriberId) =>
    set({ labScope: scope, labSubscriberId: subscriberId }),
  clearNotice: () => set({ notice: null }),
  changePlan: (input) => {
    const subscriberId =
      input.subscriberId ??
      defaultSubscriberId(input.subscriberType, COMMUNITY_PRO_ID);
    const key = `chg-${input.subscriberType}-${subscriberId}-${input.planCode}`;
    return apply(
      set,
      subscribeOrUpgrade(get(), {
        subscriberType: input.subscriberType,
        subscriberId,
        planCode: input.planCode,
        idempotencyKey: key,
      }),
    );
  },
  cancelSubscription: (subscriptionId) =>
    apply(set, cancelAtPeriodEnd(get(), subscriptionId)),
  resumeSubscription: (subscriptionId) =>
    apply(set, resumeCancellation(get(), subscriptionId)),
  failPayment: (subscriptionId) =>
    apply(set, simulatePaymentFailure(get(), subscriptionId)),
  advance: (subscriptionId) =>
    apply(set, advanceLifecycle(get(), subscriptionId)),
  advanceClock: (days) => apply(set, advanceClockDays(get(), days)),
  jumpTrialEnd: (subscriptionId) =>
    apply(set, jumpToTrialEnd(get(), subscriptionId)),
  jumpPeriodEnd: (subscriptionId) =>
    apply(set, jumpToPeriodEnd(get(), subscriptionId)),
  jumpGrace: (subscriptionId) =>
    apply(set, jumpPastGrace(get(), subscriptionId)),
  reserveQuotaUnits: (input) => {
    const s = get();
    return apply(
      set,
      reserveQuota(s, {
        operationKey: input.operationKey,
        featureKey: input.featureKey,
        units: input.units,
        subscriberType: input.subscriberType ?? s.labScope,
        subscriberId: input.subscriberId ?? s.labSubscriberId,
      }),
    );
  },
  commitQuotaUnits: (operationKey) =>
    apply(set, commitQuota(get(), operationKey)),
  releaseQuotaUnits: (operationKey) =>
    apply(set, releaseQuota(get(), operationKey)),
  payInvoice: (invoiceId, eventKey, expectedBillingEpoch) =>
    apply(
      set,
      markInvoicePaid(get(), invoiceId, eventKey, expectedBillingEpoch),
    ),
  voidInvoiceById: (invoiceId, eventKey, expectedBillingEpoch) =>
    apply(set, voidInvoice(get(), invoiceId, eventKey, expectedBillingEpoch)),
}));

export { DEMO_USER_ID, COMMUNITY_PRO_ID };
