"use client";

/**
 * In-memory Membership Studio preview. Refresh resets.
 * Not Subscription Service.
 */

import { create } from "zustand";

import {
  buildInitialPreviewState,
  COMMUNITY_PRO_ID,
} from "@/data/subscription/fixtures";
import type {
  SubscriberType,
  SubscriptionPreviewState,
  SubscriptionScenarioId,
} from "@/data/subscription/types";
import { DEMO_USER_ID } from "@/data/subscription/types";
import {
  advanceLifecycle,
  cancelAtPeriodEnd,
  defaultSubscriberId,
  resumeCancellation,
  simulatePaymentFailure,
  subscribeOrUpgrade,
} from "@/lib/subscription/mutations";

type Store = SubscriptionPreviewState & {
  reset: () => void;
  setUserScenario: (id: SubscriptionScenarioId) => void;
  setCanManageCommunityBilling: (v: boolean) => void;
  setScenarioClock: (iso: string) => void;
  clearNotice: () => void;
  changePlan: (input: {
    subscriberType: SubscriberType;
    subscriberId?: string;
    planCode: string;
  }) => { ok: boolean; message: string };
  cancelSubscription: (subscriptionId: string) => { ok: boolean; message: string };
  resumeSubscription: (subscriptionId: string) => { ok: boolean; message: string };
  failPayment: (subscriptionId: string) => { ok: boolean; message: string };
  advance: (subscriptionId: string) => { ok: boolean; message: string };
};

function apply(
  set: (partial: Partial<Store> | ((s: Store) => Partial<Store>)) => void,
  result: { state: SubscriptionPreviewState; error?: string },
): { ok: boolean; message: string } {
  if (result.error) return { ok: false, message: result.error };
  set({ ...result.state });
  return { ok: true, message: result.state.notice ?? "Updated (local preview)." };
}

export const useSubscriptionPreviewStore = create<Store>((set, get) => ({
  ...buildInitialPreviewState("user-plus-active"),
  reset: () => set({ ...buildInitialPreviewState(get().userScenario) }),
  setUserScenario: (id) => set({ ...buildInitialPreviewState(id) }),
  setCanManageCommunityBilling: (v) => set({ canManageCommunityBilling: v }),
  setScenarioClock: (iso) => set({ scenarioClock: iso }),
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
}));

export { DEMO_USER_ID, COMMUNITY_PRO_ID };
