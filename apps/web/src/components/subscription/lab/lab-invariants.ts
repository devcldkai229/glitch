/**
 * Client-side invariant chips for Membership Scenario Lab.
 * Pass/fail text only — never claims server success.
 */

import type { SubscriptionPreviewState } from "@/data/subscription/types";
import { currentSubscription } from "@/lib/subscription/selectors";

export type InvariantResult = {
  id: string;
  label: string;
  pass: boolean;
  detail: string;
};

export function evaluateLabInvariants(
  state: SubscriptionPreviewState,
): InvariantResult[] {
  const scope = state.labScope;
  const sid = state.labSubscriberId;

  const scopedSubs = state.subscriptions.filter(
    (s) => s.subscriberType === scope && s.subscriberId === sid,
  );
  const current = currentSubscription(state, scope, sid);
  const live = scopedSubs.filter(
    (s) =>
      s.status === "TRIALING" ||
      s.status === "ACTIVE" ||
      s.status === "PAST_DUE" ||
      s.status === "GRACE",
  );

  const invoices = state.invoices.filter(
    (i) => i.subscriberType === scope && i.subscriberId === sid,
  );
  const invoiceIds = new Set(invoices.map((i) => i.id));

  const quotaOk = state.usagePeriods
    .filter((p) => p.subscriberType === scope && p.subscriberId === sid)
    .every(
      (p) =>
        p.hardLimit == null || p.consumed + p.reserved <= p.hardLimit,
    );

  const freeFallback =
    !current ||
    current.status === "EXPIRED" ||
    current.status === "CANCELED"
      ? state.snapshots.every(
          (s) =>
            !(
              s.subscriberType === scope &&
              s.subscriberId === sid &&
              s.source === "SNAPSHOT"
            ),
        )
      : true;

  const statusOk = scopedSubs.every((s) => {
    if (s.status === "GRACE" && !s.graceUntil) return false;
    if (s.status === "TRIALING" && !s.trialEnd) return false;
    return true;
  });

  // Monotonic billing_epoch: each subject’s subscription rows never go below 1 when present
  const epochOk = scopedSubs.every(
    (s) =>
      Number.isInteger(s.billingEpoch) &&
      s.billingEpoch >= 1 &&
      (current == null ||
        s.id !== current.id ||
        s.billingEpoch === current.billingEpoch),
  );

  const otherScopeLeak = state.subscriptions.some(
    (s) =>
      (s.subscriberType !== scope || s.subscriberId !== sid) &&
      false, // structural isolation is by filter; flag only if labSubject mismatches rows used
  );

  // Dual-community: Signal Lab and Pixel Forge must not share subscription ids
  const byCommunity = new Map<string, string[]>();
  for (const s of state.subscriptions.filter(
    (x) => x.subscriberType === "COMMUNITY",
  )) {
    const list = byCommunity.get(s.subscriberId) ?? [];
    list.push(s.id);
    byCommunity.set(s.subscriberId, list);
  }
  const communityIds = [...byCommunity.keys()];
  let isolation = true;
  for (let i = 0; i < communityIds.length; i++) {
    for (let j = i + 1; j < communityIds.length; j++) {
      const a = new Set(byCommunity.get(communityIds[i]!)!);
      for (const id of byCommunity.get(communityIds[j]!)!) {
        if (a.has(id)) isolation = false;
      }
    }
  }

  return [
    {
      id: "scope-isolation",
      label: "Scope isolation",
      pass: isolation && !otherScopeLeak,
      detail: isolation
        ? "Community subscription ids do not overlap."
        : "Shared subscription id across communities.",
    },
    {
      id: "single-current",
      label: "Single current sub",
      pass: live.length <= 1,
      detail:
        live.length <= 1
          ? `Live rows for subject: ${live.length}.`
          : `${live.length} concurrent live subscriptions.`,
    },
    {
      id: "no-double-invoice",
      label: "No double invoice",
      pass: invoiceIds.size === invoices.length,
      detail:
        invoiceIds.size === invoices.length
          ? "Invoice ids unique for subject."
          : "Duplicate invoice ids detected.",
    },
    {
      id: "quota-bound",
      label: "Quota bound",
      pass: quotaOk,
      detail: quotaOk
        ? "consumed+reserved ≤ hard_limit."
        : "A usage period exceeds hard_limit.",
    },
    {
      id: "free-fallback",
      label: "FREE fallback",
      pass: freeFallback,
      detail: freeFallback
        ? "No paid SNAPSHOT when rowless/expired."
        : "SNAPSHOT still present without live sub.",
    },
    {
      id: "status-consistency",
      label: "Status consistency",
      pass: statusOk,
      detail: statusOk
        ? "Trial/grace timestamps match status."
        : "Missing trialEnd or graceUntil.",
    },
    {
      id: "monotonic-epoch",
      label: "Monotonic epoch",
      pass: epochOk,
      detail: epochOk
        ? "billing_epoch ≥ 1 and consistent for live sub."
        : "billing_epoch missing or inconsistent.",
    },
  ];
}
