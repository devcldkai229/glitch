"use client";

import { useState } from "react";
import Link from "next/link";

import { EntitlementComparison } from "@/components/subscription/entitlement-comparison";
import { PlanChangeSheet } from "@/components/subscription/plan-change-sheet";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { Button, buttonVariants } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import {
  PV_COMMUNITY_FREE,
  PV_COMMUNITY_PRO,
} from "@/data/subscription/catalog";
import { formatMinorCurrency } from "@/lib/subscription/format";
import {
  displayPlanName,
  usageFor,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function CommunityPlansView({
  community,
}: {
  community: CommunityWorld;
}) {
  const state = useSubscriptionPreviewStore();
  const canManage = useSubscriptionPreviewStore(
    (s) => s.canManageCommunityBilling,
  );
  const [open, setOpen] = useState(false);
  const [target, setTarget] = useState<"COMMUNITY_PRO" | "COMMUNITY_FREE">(
    "COMMUNITY_PRO",
  );
  const current = displayPlanName(state, "COMMUNITY", community.id);
  const free = state.plans.find((p) => p.code === "COMMUNITY_FREE")!;
  const pro = state.plans.find((p) => p.code === "COMMUNITY_PRO")!;
  const left = state.planEntitlements.filter(
    (e) => e.planVersionId === PV_COMMUNITY_FREE,
  );
  const right = state.planEntitlements.filter(
    (e) => e.planVersionId === PV_COMMUNITY_PRO,
  );
  const channels = usageFor(
    state,
    "COMMUNITY",
    community.id,
    "community.channel_max",
  );
  const members = usageFor(
    state,
    "COMMUNITY",
    community.id,
    "community.member_limit",
  );
  const overFree =
    (channels?.consumed ?? 0) > 100 || (members?.consumed ?? 0) > 500;

  return (
    <div className="space-y-6 p-6">
      <PreviewBanner />
      <div>
        <p className="text-[11px] text-glitch-muted uppercase tracking-wide">
          {community.name}
        </p>
        <h1 className="font-display mt-1 text-2xl font-semibold text-glitch-text">
          Give this community room to grow
        </h1>
        <p className="mt-2 max-w-xl text-sm text-glitch-muted">
          Free vs Community Pro for this place only. Stories: more rooms for
          discussion, keep shared visual work organized, go live when that
          capability ships.
        </p>
      </div>

      <div className="rounded-2xl border border-glitch-accent/30 bg-[#141820] px-5 py-6">
        <p className="text-[11px] text-glitch-muted">Featured · Community Pro</p>
        <p className="font-display mt-1 text-3xl text-glitch-text">{pro.name}</p>
        <p className="mt-2 text-sm text-amber-100/90">
          {formatMinorCurrency(pro.priceMinor)} / mo · DEMO — NOT FINAL
        </p>
        {canManage ? (
          <Button
            type="button"
            className="mt-4"
            onClick={() => {
              setTarget("COMMUNITY_PRO");
              setOpen(true);
            }}
          >
            Preview change to Pro
          </Button>
        ) : (
          <p className="mt-4 text-xs text-glitch-muted">
            Owner-only change in this preview.
          </p>
        )}
      </div>

      {overFree ? (
        <p className="text-xs text-amber-200/90">
          Current usage may exceed Free caps if you schedule a downgrade —
          shown as a decision preview, not enforcement.
        </p>
      ) : null}

      <EntitlementComparison
        leftName={free.name}
        rightName={pro.name}
        left={left}
        right={right}
        selected="right"
      />

      {canManage && current === "Community Pro" ? (
        <Button
          type="button"
          variant="outline"
          onClick={() => {
            setTarget("COMMUNITY_FREE");
            setOpen(true);
          }}
        >
          Schedule downgrade to Free
        </Button>
      ) : null}

      <Link
        href={`/app/communities/${community.slug}/settings/membership`}
        className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
      >
        Back to membership
      </Link>

      <PlanChangeSheet
        open={open}
        onOpenChange={setOpen}
        subscriberType="COMMUNITY"
        subscriberId={community.id}
        fromPlanName={current}
        toPlanCode={target}
        toPlanName={target === "COMMUNITY_PRO" ? pro.name : free.name}
        toPriceMinor={target === "COMMUNITY_PRO" ? pro.priceMinor : 0}
        mode={target === "COMMUNITY_PRO" ? "upgrade" : "downgrade"}
      />
    </div>
  );
}
