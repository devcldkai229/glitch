"use client";

import { useState } from "react";
import Link from "next/link";
import {
  CalendarClock,
  HardDrive,
  Sparkles,
  UsersRound,
} from "lucide-react";

import { EntitlementComparison } from "@/components/subscription/entitlement-comparison";
import { MembershipPass } from "@/components/subscription/membership-pass";
import { OwnedSpacesPreview } from "@/components/subscription/owned-spaces-preview";
import { PlanChoiceDialog } from "@/components/subscription/plan-choice-dialog";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { Button, buttonVariants } from "@/components/ui/button";
import { PV_USER_FREE, PV_USER_PLUS } from "@/data/subscription/catalog";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { formatMinorCurrency } from "@/lib/subscription/format";
import {
  currentSubscription,
  displayPlanName,
  planForVersion,
  usageFor,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

type PreviewPlan = "FREE" | "PLUS";

export function PersonalExploreView() {
  const state = useSubscriptionPreviewStore();
  const [open, setOpen] = useState(false);
  const sub = currentSubscription(state, "USER", DEMO_USER_ID);
  const currentName = displayPlanName(state, "USER", DEMO_USER_ID);
  const plus = state.plans.find((p) => p.code === "USER_PLUS")!;
  const free = state.plans.find((p) => p.code === "USER_FREE")!;
  const onPlus =
    Boolean(sub) &&
    planForVersion(state, sub!.planVersionId)?.code === "USER_PLUS" &&
    sub!.status !== "EXPIRED";

  const ownedUsage = usageFor(
    state,
    "USER",
    DEMO_USER_ID,
    "community.owned_max",
  );
  const ownedCount = ownedUsage?.consumed ?? state.ownedCommunityCount;

  const [preview, setPreview] = useState<PreviewPlan>(onPlus ? "PLUS" : "FREE");
  const previewLimit = preview === "PLUS" ? 50 : 5;

  return (
    <div className="space-y-8 pb-10">
      <PreviewBanner />

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,0.85fr)]">
        <div className="max-w-xl">
          <p className="text-[13px] text-glitch-muted">
            Personal membership · Current:{" "}
            <span className="text-glitch-text">{currentName}</span>
          </p>
          <h1 className="font-display mt-1 text-[2rem] font-semibold leading-tight tracking-tight text-glitch-text sm:text-[2.5rem]">
            Your communities. More room to grow.
          </h1>
          <p className="mt-2 text-[15px] leading-relaxed text-glitch-muted">
            Plus expands how many communities you can create — never Community
            Pro capacity.
          </p>
        </div>
        <MembershipPass planName={currentName} className="max-w-md lg:ml-auto" />
      </div>

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,0.42fr)_minmax(0,0.58fr)]">
        {/* Left: plan choice */}
        <div className="space-y-3">
          <button
            type="button"
            onClick={() => setPreview("FREE")}
            className={cn(
              "w-full rounded-xl border px-4 py-3.5 text-left transition-colors duration-200",
              preview === "FREE"
                ? "border-glitch-accent/45 bg-glitch-accent/10"
                : "border-glitch-border/60 hover:border-glitch-border",
            )}
          >
            <div className="flex items-baseline justify-between gap-2">
              <p className="text-[15px] font-medium text-glitch-text">
                {free.name}
              </p>
              {!onPlus ? (
                <span className="text-[11px] text-glitch-accent">
                  Your current plan
                </span>
              ) : null}
            </div>
            <p className="mt-1 text-[13px] text-glitch-muted">
              Own up to 5 communities · $0
            </p>
          </button>

          <button
            type="button"
            onClick={() => setPreview("PLUS")}
            className={cn(
              "w-full rounded-xl border px-4 py-3.5 text-left transition-colors duration-200",
              preview === "PLUS"
                ? "border-glitch-accent/45 bg-glitch-accent/10"
                : "border-glitch-border/60 hover:border-glitch-border",
            )}
          >
            <div className="flex items-baseline justify-between gap-2">
              <p className="text-[15px] font-medium text-glitch-text">
                {plus.name}
              </p>
              {onPlus ? (
                <span className="text-[11px] text-glitch-accent">
                  Your current plan
                </span>
              ) : (
                <span className="text-[11px] text-glitch-muted">Explore Plus</span>
              )}
            </div>
            <p className="mt-1 text-[13px] text-glitch-muted">
              Own up to 50 communities ·{" "}
              {formatMinorCurrency(plus.priceMinor)} / mo
              <span className="text-glitch-muted"> · sample · not final</span>
            </p>
          </button>

          <div className="flex flex-wrap gap-2 pt-1">
            {onPlus ? (
              <Link
                href="/app/profile/settings/membership"
                className={cn(buttonVariants({ size: "lg" }), "h-10")}
              >
                Manage membership
              </Link>
            ) : preview === "PLUS" ? (
              <Button type="button" size="lg" className="h-10" onClick={() => setOpen(true)}>
                Preview upgrade
              </Button>
            ) : (
              <Button
                type="button"
                size="lg"
                variant="outline"
                className="h-10"
                onClick={() => setPreview("PLUS")}
              >
                See Plus capacity
              </Button>
            )}
            <Link
              href="/app/profile/settings/membership"
              className={cn(
                buttonVariants({ variant: "ghost", size: "lg" }),
                "h-10",
              )}
            >
              How it works
            </Link>
          </div>
        </div>

        {/* Right: live preview */}
        <OwnedSpacesPreview
          ownedCount={ownedCount}
          previewLimit={previewLimit}
          planLabel={preview === "PLUS" ? plus.name : free.name}
        />
      </div>

      <section className="border-t border-glitch-border/40 pt-8">
        <h2 className="font-display text-[1.35rem] font-semibold text-glitch-text sm:text-[1.5rem]">
          What changes with Plus
        </h2>
        <p className="mt-1 text-[13px] text-glitch-muted">
          Visual capacity above is the primary story. The table below is the
          catalog detail — AI rows stay Planned.
        </p>
        <ul className="mt-4 space-y-3">
          <li className="flex gap-3">
            <UsersRound className="mt-0.5 size-4 shrink-0 text-glitch-accent" />
            <div>
              <p className="text-[15px] text-glitch-text">Owned communities</p>
              <p className="text-[13px] text-glitch-muted">
                Free 5 → Plus 50. Personal Plus never becomes Community Pro.
              </p>
            </div>
          </li>
          <li className="flex gap-3">
            <CalendarClock className="mt-0.5 size-4 shrink-0 text-glitch-accent" />
            <div>
              <p className="text-[15px] text-glitch-text">Billing cadence</p>
              <p className="text-[13px] text-glitch-muted">
                Monthly sample pricing in this preview. Cancel anytime before
                period end in Manage membership.
              </p>
            </div>
          </li>
          <li className="flex gap-3">
            <Sparkles className="mt-0.5 size-4 shrink-0 text-glitch-muted" />
            <div>
              <p className="text-[15px] text-glitch-text">
                Personal AI tokens{" "}
                <span className="text-[12px] text-glitch-muted">Coming later</span>
              </p>
              <p className="text-[13px] text-glitch-muted">
                Listed as Planned — not an active entitlement you can buy here.
              </p>
            </div>
          </li>
          <li className="flex gap-3 opacity-70">
            <HardDrive className="mt-0.5 size-4 shrink-0 text-glitch-muted" />
            <div>
              <p className="text-[15px] text-glitch-text">
                Community storage & Pro caps
              </p>
              <p className="text-[13px] text-glitch-muted">
                Live on each community’s Membership page — separate from Plus.
              </p>
            </div>
          </li>
        </ul>
        <div className="mt-6">
          <EntitlementComparison
            leftName={free.name}
            rightName={plus.name}
            left={state.planEntitlements.filter(
              (e) => e.planVersionId === PV_USER_FREE,
            )}
            right={state.planEntitlements.filter(
              (e) => e.planVersionId === PV_USER_PLUS,
            )}
            selected={preview === "PLUS" ? "right" : "left"}
          />
        </div>
      </section>

      <PlanChoiceDialog
        open={open}
        onOpenChange={setOpen}
        subscriberType="USER"
        subscriberId={DEMO_USER_ID}
        fromPlanName={currentName}
        toPlanCode="USER_PLUS"
        toPlanName={plus.name}
        toPriceMinor={plus.priceMinor}
        mode={sub ? "upgrade" : "subscribe"}
        targetLabel="You (personal)"
      />
    </div>
  );
}
