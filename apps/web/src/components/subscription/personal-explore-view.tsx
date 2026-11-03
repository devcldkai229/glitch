"use client";

import { useState } from "react";
import Link from "next/link";

import { EntitlementComparison } from "@/components/subscription/entitlement-comparison";
import { MembershipEditorialHero } from "@/components/subscription/membership-editorial-hero";
import { PlanChangeSheet } from "@/components/subscription/plan-change-sheet";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { Button, buttonVariants } from "@/components/ui/button";
import { PV_USER_FREE, PV_USER_PLUS } from "@/data/subscription/catalog";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { formatMinorCurrency } from "@/lib/subscription/format";
import {
  currentSubscription,
  displayPlanName,
  planForVersion,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function PersonalExploreView() {
  const state = useSubscriptionPreviewStore();
  const [open, setOpen] = useState(false);
  const sub = currentSubscription(state, "USER", DEMO_USER_ID);
  const currentName = displayPlanName(state, "USER", DEMO_USER_ID);
  const plus = state.plans.find((p) => p.code === "USER_PLUS")!;
  const free = state.plans.find((p) => p.code === "USER_FREE")!;
  const left = state.planEntitlements.filter((e) => e.planVersionId === PV_USER_FREE);
  const right = state.planEntitlements.filter((e) => e.planVersionId === PV_USER_PLUS);
  const onPlus =
    sub &&
    planForVersion(state, sub.planVersionId)?.code === "USER_PLUS" &&
    sub.status !== "EXPIRED";

  return (
    <div className="space-y-8">
      <PreviewBanner />
      <MembershipEditorialHero
        eyebrow="Personal"
        title="More communities you can call yours."
        lead="Free and Plus only. Community Pro never appears here — that lives on each community’s membership page."
      />

      <div className="rounded-2xl border border-glitch-accent/35 bg-gradient-to-r from-[#161b24] to-[#0f131a] px-6 py-7">
        <p className="text-[11px] text-glitch-muted">Selected · Plus</p>
        <h2 className="font-display mt-1 text-3xl font-semibold text-glitch-text">
          {plus.name}
        </h2>
        <p className="mt-2 max-w-xl text-sm text-glitch-muted">
          Raise owned-community capacity from 5 to 50. AI token pool is listed as
          Planned — not an active entitlement in this preview.
        </p>
        <p className="mt-4 text-sm text-amber-100/90">
          {formatMinorCurrency(plus.priceMinor)} / mo · DEMO PRICING — NOT FINAL
        </p>
        <div className="mt-5 flex flex-wrap gap-2">
          {!onPlus ? (
            <Button type="button" onClick={() => setOpen(true)}>
              {sub ? "Change to Plus" : "Start Plus preview"}
            </Button>
          ) : (
            <Link
              href="/app/profile/settings/membership"
              className={cn(buttonVariants({ variant: "outline" }))}
            >
              Manage in account hub
            </Link>
          )}
          <p className="self-center text-xs text-glitch-muted">
            You are on {currentName} · {free.name} stays available anytime.
          </p>
        </div>
      </div>

      <EntitlementComparison
        leftName={free.name}
        rightName={plus.name}
        left={left}
        right={right}
        selected="right"
      />

      <PlanChangeSheet
        open={open}
        onOpenChange={setOpen}
        subscriberType="USER"
        subscriberId={DEMO_USER_ID}
        fromPlanName={currentName}
        toPlanCode="USER_PLUS"
        toPlanName={plus.name}
        toPriceMinor={plus.priceMinor}
        mode={sub ? "upgrade" : "subscribe"}
      />
    </div>
  );
}
