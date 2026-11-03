"use client";

import { useState } from "react";
import Link from "next/link";

import { CancellationDialog } from "@/components/subscription/cancellation-dialog";
import { CurrentPlanRail } from "@/components/subscription/current-plan-rail";
import { MembershipDevLab } from "@/components/subscription/dev-lab";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { StatusTimeline } from "@/components/subscription/status-timeline";
import { UsageMeter } from "@/components/subscription/usage-meter";
import { Button, buttonVariants } from "@/components/ui/button";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { formatIsoDate } from "@/lib/subscription/format";
import {
  currentSubscription,
  displayPlanName,
  entitlementFor,
  planForVersion,
  usageFor,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function PersonalHubView() {
  const state = useSubscriptionPreviewStore();
  const resume = useSubscriptionPreviewStore((s) => s.resumeSubscription);
  const failPayment = useSubscriptionPreviewStore((s) => s.failPayment);
  const advance = useSubscriptionPreviewStore((s) => s.advance);
  const notice = useSubscriptionPreviewStore((s) => s.notice);
  const [cancelOpen, setCancelOpen] = useState(false);

  const sub = currentSubscription(state, "USER", DEMO_USER_ID);
  const planName = displayPlanName(state, "USER", DEMO_USER_ID);
  const plan = sub ? planForVersion(state, sub.planVersionId) : undefined;
  const ownedEnt = entitlementFor(
    state,
    "USER",
    DEMO_USER_ID,
    "community.owned_max",
  );
  const ownedUsage = usageFor(
    state,
    "USER",
    DEMO_USER_ID,
    "community.owned_max",
  );
  const transitions = state.transitions.filter(
    (t) => sub && t.subscriptionId === sub.id,
  );
  const expiredRow = state.subscriptions.find(
    (s) =>
      s.subscriberType === "USER" &&
      s.subscriberId === DEMO_USER_ID &&
      s.status === "EXPIRED",
  );
  const status =
    expiredRow && !sub
      ? ("EXPIRED" as const)
      : !sub || sub.status === "CANCELED"
        ? ("FREE" as const)
        : sub.status;

  return (
    <div className="space-y-6">
      <PreviewBanner />
      {notice ? (
        <p className="text-xs text-glitch-accent" role="status">
          {notice}
        </p>
      ) : null}

      <CurrentPlanRail
        planName={planName}
        status={status}
        priceMinor={plan?.priceMinor}
        currency={plan?.currency}
        periodEnd={sub?.currentPeriodEnd ?? expiredRow?.currentPeriodEnd}
        trialEnd={sub?.trialEnd}
        cancelAtPeriodEnd={sub?.cancelAtPeriodEnd}
        source={ownedEnt?.source}
      />

      <UsageMeter
        label="Owned communities"
        unit="count"
        consumed={ownedUsage?.consumed ?? state.ownedCommunityCount}
        hardLimit={ownedEnt?.hardLimit ?? 5}
        resetLabel={
          ownedUsage ? formatIsoDate(ownedUsage.periodEnd) : undefined
        }
      />

      <UsageMeter
        label="AI tokens / month"
        unit="tokens"
        consumed={0}
        hardLimit={ownedEnt ? 200_000 : 0}
        availability="PLANNED"
      />

      <div className="flex flex-wrap gap-2">
        <Link
          href="/app/membership/personal"
          className={cn(buttonVariants({ variant: "outline" }), "h-9")}
        >
          Explore plans
        </Link>
        <Link
          href="/app/profile/settings/membership/usage"
          className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
        >
          Usage
        </Link>
        <Link
          href="/app/profile/settings/membership/activity"
          className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
        >
          Activity
        </Link>
        <Link
          href="/app/profile/settings/membership/invoices"
          className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
        >
          Invoices
        </Link>
        {sub &&
        (sub.status === "ACTIVE" || sub.status === "TRIALING") &&
        !sub.cancelAtPeriodEnd ? (
          <Button
            type="button"
            variant="outline"
            className="h-9"
            onClick={() => setCancelOpen(true)}
          >
            Cancel at period end
          </Button>
        ) : null}
        {sub?.cancelAtPeriodEnd ? (
          <Button
            type="button"
            className="h-9"
            onClick={() => resume(sub.id)}
          >
            Resume
          </Button>
        ) : null}
        {sub?.status === "ACTIVE" ? (
          <Button
            type="button"
            variant="ghost"
            className="h-9 text-[11px]"
            onClick={() => failPayment(sub.id)}
          >
            Simulate payment fail
          </Button>
        ) : null}
        {sub &&
        (sub.status === "PAST_DUE" ||
          sub.status === "GRACE" ||
          sub.cancelAtPeriodEnd) ? (
          <Button
            type="button"
            variant="ghost"
            className="h-9 text-[11px]"
            onClick={() => advance(sub.id)}
          >
            Advance lifecycle
          </Button>
        ) : null}
      </div>

      <section>
        <h2 className="font-display text-lg text-glitch-text">Timeline</h2>
        <div className="mt-3">
          <StatusTimeline transitions={transitions} />
        </div>
      </section>

      <MembershipDevLab />

      {sub ? (
        <CancellationDialog
          open={cancelOpen}
          onOpenChange={setCancelOpen}
          subscriptionId={sub.id}
          periodEnd={sub.currentPeriodEnd}
        />
      ) : null}
    </div>
  );
}
