/**
 * One-click Membership Scenario Lab scripts (DEV preview only).
 */

import {
  COMMUNITY_DOWNGRADE_ID,
  COMMUNITY_FREE_NEAR_CAP_ID,
  COMMUNITY_PRO_ID,
} from "@/data/subscription/fixtures";
import type { SubscriptionScenarioId } from "@/data/subscription/types";
import { DEMO_USER_ID } from "@/data/subscription/types";

export type LabScenarioGroup =
  | "Free"
  | "Trial"
  | "Upgrade"
  | "Community Pro"
  | "Billing trouble"
  | "Quota"
  | "All";

export type LabScenarioScript = {
  id: string;
  n: number;
  /** Human-first label for the lab list */
  title: string;
  blurb: string;
  /** Internal / advanced inspector name */
  technicalTitle: string;
  group: LabScenarioGroup;
  previewPath: string;
  previewKind: "personal-hub" | "personal-explore" | "community-hub" | "community-plans";
};

export const LAB_SCENARIOS: LabScenarioScript[] = [
  {
    id: "free-rowless",
    n: 1,
    title: "Start on Free",
    technicalTitle: "FREE rowless",
    blurb: "No personal subscription — Free defaults apply.",
    group: "Free",
    previewPath: "/app/profile/settings/membership",
    previewKind: "personal-hub",
  },
  {
    id: "plus-trial",
    n: 2,
    title: "Try Plus",
    technicalTitle: "PLUS trial",
    blurb: "Personal Plus in trial with an end date.",
    group: "Trial",
    previewPath: "/app/profile/settings/membership",
    previewKind: "personal-hub",
  },
  {
    id: "free-to-plus",
    n: 3,
    title: "Upgrade to Plus",
    technicalTitle: "FREE → PLUS",
    blurb: "From Free into a Plus preview activation.",
    group: "Upgrade",
    previewPath: "/app/membership/personal",
    previewKind: "personal-explore",
  },
  {
    id: "community-pro",
    n: 4,
    title: "Upgrade a community",
    technicalTitle: "COMMUNITY_PRO",
    blurb: "Pixel Forge Free → Community Pro with higher caps.",
    group: "Community Pro",
    previewPath: `/app/communities/pixel-forge/settings/membership/plans`,
    previewKind: "community-plans",
  },
  {
    id: "scheduled-downgrade",
    n: 5,
    title: "Schedule a downgrade",
    technicalTitle: "Scheduled downgrade",
    blurb: "Orbit AI Pro schedules Free at period end.",
    group: "Community Pro",
    previewPath: `/app/communities/orbit-ai/settings/membership`,
    previewKind: "community-hub",
  },
  {
    id: "cancel-resume",
    n: 6,
    title: "Cancel then resume",
    technicalTitle: "Cancel / resume",
    blurb: "Schedule cancel, then clear it before period end.",
    group: "Upgrade",
    previewPath: "/app/profile/settings/membership",
    previewKind: "personal-hub",
  },
  {
    id: "past-due-grace-expired",
    n: 7,
    title: "Payment not completed",
    technicalTitle: "PAST_DUE → GRACE → EXPIRED",
    blurb: "Simulated unpaid invoice through grace to Free defaults.",
    group: "Billing trouble",
    previewPath: "/app/profile/settings/membership",
    previewKind: "personal-hub",
  },
  {
    id: "quota-near-exhausted",
    n: 8,
    title: "Limit reached",
    technicalTitle: "Near / exhausted quota",
    blurb: "Near-cap community with reserve / commit / release.",
    group: "Quota",
    previewPath: `/app/communities/pixel-forge/settings/membership/usage`,
    previewKind: "community-hub",
  },
  {
    id: "duplicate-event",
    n: 9,
    title: "Repeated payment event",
    technicalTitle: "Duplicate / stale event",
    blurb: "Same event key and stale epoch are ignored safely.",
    group: "Billing trouble",
    previewPath: "/app/profile/settings/membership/invoices",
    previewKind: "personal-hub",
  },
  {
    id: "invoice-states",
    n: 10,
    title: "Invoice states",
    technicalTitle: "ISSUED / PAID / VOID",
    blurb: "Walk simulated invoice status changes.",
    group: "Billing trouble",
    previewPath: "/app/profile/settings/membership/invoices",
    previewKind: "personal-hub",
  },
  {
    id: "dual-community",
    n: 11,
    title: "Two communities, two plans",
    technicalTitle: "Dual-community isolation",
    blurb: "Signal Lab and Pixel Forge keep separate billing state.",
    group: "Community Pro",
    previewPath: `/app/communities/signal-lab/settings/membership`,
    previewKind: "community-hub",
  },
  {
    id: "forbidden-non-owner",
    n: 12,
    title: "Member without billing access",
    technicalTitle: "Forbidden non-owner",
    blurb: "Restricted member cannot manage community billing.",
    group: "Billing trouble",
    previewPath: `/app/communities/signal-lab/settings/membership`,
    previewKind: "community-hub",
  },
];

export const LAB_GROUP_FILTERS: LabScenarioGroup[] = [
  "Free",
  "Trial",
  "Upgrade",
  "Community Pro",
  "Billing trouble",
  "Quota",
  "All",
];

export type LabScenarioRunner = {
  setUserScenario: (id: SubscriptionScenarioId) => void;
  setCanManageCommunityBilling: (v: boolean) => void;
  setLabSubject: (
    scope: "USER" | "COMMUNITY",
    subscriberId: string,
  ) => void;
  changePlan: (input: {
    subscriberType: "USER" | "COMMUNITY";
    subscriberId?: string;
    planCode: string;
  }) => { ok: boolean; message: string };
  cancelSubscription: (id: string) => { ok: boolean; message: string };
  resumeSubscription: (id: string) => { ok: boolean; message: string };
  failPayment: (id: string) => { ok: boolean; message: string };
  advance: (id: string) => { ok: boolean; message: string };
  jumpGrace: (id?: string) => { ok: boolean; message: string };
  reserveQuotaUnits: (input: {
    operationKey: string;
    featureKey:
      | "community.owned_max"
      | "community.member_limit"
      | "community.channel_max";
    units: number;
    subscriberType?: "USER" | "COMMUNITY";
    subscriberId?: string;
  }) => { ok: boolean; message: string };
  commitQuotaUnits: (operationKey: string) => { ok: boolean; message: string };
  releaseQuotaUnits: (operationKey: string) => { ok: boolean; message: string };
  payInvoice: (
    invoiceId: string,
    eventKey: string,
    epoch?: number,
  ) => { ok: boolean; message: string };
  voidInvoiceById: (
    invoiceId: string,
    eventKey: string,
    epoch?: number,
  ) => { ok: boolean; message: string };
  getState: () => {
    subscriptions: Array<{
      id: string;
      subscriberType: string;
      subscriberId: string;
      status: string;
      billingEpoch: number;
    }>;
    invoices: Array<{
      id: string;
      status: string;
      subscriberType: string;
      subscriberId: string;
    }>;
  };
};

export function runLabScenario(
  scriptId: string,
  api: LabScenarioRunner,
): string {
  switch (scriptId) {
    case "free-rowless": {
      api.setUserScenario("user-free");
      api.setLabSubject("USER", DEMO_USER_ID);
      api.setCanManageCommunityBilling(true);
      return "Loaded FREE rowless user.";
    }
    case "plus-trial": {
      api.setUserScenario("user-plus-trial");
      api.setLabSubject("USER", DEMO_USER_ID);
      return "Loaded PLUS trial.";
    }
    case "free-to-plus": {
      api.setUserScenario("user-free");
      api.setLabSubject("USER", DEMO_USER_ID);
      const r = api.changePlan({
        subscriberType: "USER",
        subscriberId: DEMO_USER_ID,
        planCode: "USER_PLUS",
      });
      return r.message;
    }
    case "community-pro": {
      // FREE (Pixel Forge, no row) → COMMUNITY_PRO; usage hardLimits sync locally.
      api.setUserScenario("community-free-near-cap");
      api.setLabSubject("COMMUNITY", COMMUNITY_FREE_NEAR_CAP_ID);
      api.setCanManageCommunityBilling(true);
      const r = api.changePlan({
        subscriberType: "COMMUNITY",
        subscriberId: COMMUNITY_FREE_NEAR_CAP_ID,
        planCode: "COMMUNITY_PRO",
      });
      return r.ok
        ? `Pixel Forge FREE → COMMUNITY_PRO. ${r.message}`
        : r.message;
    }
    case "scheduled-downgrade": {
      api.setUserScenario("community-pro-downgrade");
      api.setLabSubject("COMMUNITY", COMMUNITY_DOWNGRADE_ID);
      api.setCanManageCommunityBilling(true);
      return "Loaded scheduled Community Pro downgrade.";
    }
    case "cancel-resume": {
      api.setUserScenario("user-plus-active");
      api.setLabSubject("USER", DEMO_USER_ID);
      const sub = api
        .getState()
        .subscriptions.find(
          (s) =>
            s.subscriberType === "USER" && s.subscriberId === DEMO_USER_ID,
        );
      if (!sub) return "No user subscription.";
      api.cancelSubscription(sub.id);
      api.resumeSubscription(sub.id);
      return "Canceled then resumed at period end.";
    }
    case "past-due-grace-expired": {
      api.setUserScenario("user-past-due");
      api.setLabSubject("USER", DEMO_USER_ID);
      const sub = api
        .getState()
        .subscriptions.find(
          (s) =>
            s.subscriberType === "USER" && s.subscriberId === DEMO_USER_ID,
        );
      if (!sub) return "No user subscription.";
      api.advance(sub.id); // PAST_DUE → GRACE
      api.jumpGrace(sub.id);
      return "Advanced PAST_DUE → GRACE → EXPIRED.";
    }
    case "quota-near-exhausted": {
      api.setUserScenario("community-free-near-cap");
      api.setLabSubject("COMMUNITY", COMMUNITY_FREE_NEAR_CAP_ID);
      api.setCanManageCommunityBilling(true);
      const opCommit = "lab-quota-commit-1";
      const opRelease = "lab-quota-release-1";
      const opOver = "lab-quota-over-1";
      api.reserveQuotaUnits({
        operationKey: opCommit,
        featureKey: "community.member_limit",
        units: 1,
        subscriberType: "COMMUNITY",
        subscriberId: COMMUNITY_FREE_NEAR_CAP_ID,
      });
      api.commitQuotaUnits(opCommit);
      api.reserveQuotaUnits({
        operationKey: opRelease,
        featureKey: "community.channel_max",
        units: 1,
        subscriberType: "COMMUNITY",
        subscriberId: COMMUNITY_FREE_NEAR_CAP_ID,
      });
      api.releaseQuotaUnits(opRelease);
      const over = api.reserveQuotaUnits({
        operationKey: opOver,
        featureKey: "community.member_limit",
        units: 100,
        subscriberType: "COMMUNITY",
        subscriberId: COMMUNITY_FREE_NEAR_CAP_ID,
      });
      return over.ok
        ? "Near-cap: commit + release ran (over-limit unexpectedly ok)."
        : "Near-cap: reserved→commit, reserved→release, over-limit rejected.";
    }
    case "duplicate-event": {
      api.setUserScenario("user-plus-active");
      api.setLabSubject("USER", DEMO_USER_ID);
      const inv = api
        .getState()
        .invoices.find(
          (i) =>
            i.subscriberType === "USER" && i.subscriberId === DEMO_USER_ID,
        );
      if (!inv) return "No invoice to replay.";
      const sub = api
        .getState()
        .subscriptions.find(
          (s) =>
            s.subscriberType === "USER" && s.subscriberId === DEMO_USER_ID,
        );
      api.payInvoice(inv.id, "lab-dup-evt", sub?.billingEpoch);
      api.payInvoice(inv.id, "lab-dup-evt", sub?.billingEpoch);
      api.payInvoice(inv.id, "lab-stale-evt", 0);
      return "Replayed duplicate + stale payment events.";
    }
    case "invoice-states": {
      api.setUserScenario("user-plus-active");
      api.setLabSubject("USER", DEMO_USER_ID);
      // Ensure an ISSUED invoice via upgrade key path
      api.changePlan({
        subscriberType: "USER",
        subscriberId: DEMO_USER_ID,
        planCode: "USER_PLUS",
      });
      const issued = api
        .getState()
        .invoices.filter(
          (i) =>
            i.subscriberType === "USER" && i.subscriberId === DEMO_USER_ID,
        );
      const target = issued.find((i) => i.status === "ISSUED") ?? issued[0];
      if (target && target.status === "ISSUED") {
        api.payInvoice(target.id, `lab-paid-${target.id}`);
      }
      // Void a fresh simulated invoice if present after another key
      const voidTarget = api
        .getState()
        .invoices.find((i) => i.status === "ISSUED");
      if (voidTarget) {
        api.voidInvoiceById(voidTarget.id, `lab-void-${voidTarget.id}`);
      }
      return "Exercised ISSUED → PAID / VOID paths.";
    }
    case "dual-community": {
      api.setUserScenario("community-pro-active");
      api.setLabSubject("COMMUNITY", COMMUNITY_PRO_ID);
      api.setCanManageCommunityBilling(true);
      return `Dual isolation ready: ${COMMUNITY_PRO_ID} vs ${COMMUNITY_FREE_NEAR_CAP_ID}.`;
    }
    case "forbidden-non-owner": {
      api.setUserScenario("community-pro-active");
      api.setLabSubject("COMMUNITY", COMMUNITY_PRO_ID);
      api.setCanManageCommunityBilling(false);
      return "Restricted member — billing UI should deny manage.";
    }
    default:
      return "Unknown scenario.";
  }
}
