"use client";

import { useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { Sparkles } from "lucide-react";

import { CommunityCapacityPreview } from "@/components/subscription/community-capacity-preview";
import { EntitlementComparison } from "@/components/subscription/entitlement-comparison";
import { PlanChoiceDialog } from "@/components/subscription/plan-choice-dialog";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { Button, buttonVariants } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import {
  PV_COMMUNITY_FREE,
  PV_COMMUNITY_PRO,
} from "@/data/subscription/catalog";
import { formatMinorCurrency } from "@/lib/subscription/format";
import { communityAccentClass } from "@/lib/home/community-accent";
import {
  currentSubscription,
  displayPlanName,
  planForVersion,
  usageFor,
} from "@/lib/subscription/selectors";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

type PreviewTier = "FREE" | "PRO";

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

  const sub = currentSubscription(state, "COMMUNITY", community.id);
  const current = displayPlanName(state, "COMMUNITY", community.id);
  const free = state.plans.find((p) => p.code === "COMMUNITY_FREE")!;
  const pro = state.plans.find((p) => p.code === "COMMUNITY_PRO")!;
  const onPro =
    Boolean(sub) &&
    planForVersion(state, sub!.planVersionId)?.code === "COMMUNITY_PRO";

  const [preview, setPreview] = useState<PreviewTier>(onPro ? "PRO" : "FREE");

  const members = usageFor(
    state,
    "COMMUNITY",
    community.id,
    "community.member_limit",
  );
  const channels = usageFor(
    state,
    "COMMUNITY",
    community.id,
    "community.channel_max",
  );
  const storage = usageFor(
    state,
    "COMMUNITY",
    community.id,
    "upload.storage_mb_month",
  );

  const membersConsumed = members?.consumed ?? community.memberCount;
  const channelsConsumed =
    channels?.consumed ?? community.publicChannels.length;
  const storageConsumed = storage?.consumed ?? 0;

  if (!canManage) {
    return (
      <div className="space-y-4 p-6">
        <PreviewBanner />
        <h1 className="font-display text-2xl text-glitch-text">
          {community.name} plan
        </h1>
        <p className="max-w-md text-[15px] text-glitch-muted">
          Only community owners can change billing in this preview. You can
          still see high-level Free vs Pro benefits below.
        </p>
        <CommunityCapacityPreview
          selected="PRO"
          membersConsumed={membersConsumed}
          channelsConsumed={channelsConsumed}
          storageConsumed={storageConsumed}
        />
        <EntitlementComparison
          leftName={free.name}
          rightName={pro.name}
          left={state.planEntitlements.filter(
            (e) => e.planVersionId === PV_COMMUNITY_FREE,
          )}
          right={state.planEntitlements.filter(
            (e) => e.planVersionId === PV_COMMUNITY_PRO,
          )}
        />
        <Link
          href={`/app/communities/${community.slug}/settings/membership`}
          className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
        >
          Back to membership
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-6 p-6 pb-10">
      <PreviewBanner />

      <div className="relative overflow-hidden rounded-2xl border border-glitch-border/60">
        <div className="relative h-36 w-full bg-glitch-surface sm:h-48">
          {community.coverImage ? (
            <Image
              src={community.coverImage}
              alt=""
              fill
              className="object-cover"
              sizes="900px"
              priority
            />
          ) : (
            <div
              className={cn("size-full", communityAccentClass(community.accent))}
            />
          )}
          <div className="absolute inset-0 bg-gradient-to-t from-[#0a0b0d] via-[#0a0b0d]/55 to-transparent" />
          <div
            aria-hidden
            className={cn(
              "absolute top-4 right-4 size-16 rounded-2xl opacity-40 blur-2xl",
              communityAccentClass(community.accent),
            )}
          />
        </div>
        <div className="relative -mt-12 space-y-2 px-5 pb-5">
          <div className="flex items-end gap-3">
            <span
              className={cn(
                "flex size-12 shrink-0 items-center justify-center rounded-xl font-display text-lg font-semibold ring-1 ring-white/15",
                communityAccentClass(community.accent),
              )}
            >
              {community.lettermark}
            </span>
            <div className="min-w-0 pb-0.5">
              <p className="text-[13px] text-glitch-muted">
                Community membership · Current:{" "}
                <span className="text-glitch-text">{current}</span>
              </p>
              <h1 className="font-display text-[1.75rem] font-semibold tracking-tight text-glitch-text sm:text-[2.1rem]">
                Make more room for {community.name}.
              </h1>
            </div>
          </div>
          <p className="max-w-xl text-[15px] text-glitch-muted">
            More members, more channels, room to share — billed for this
            community only, never your personal Plus owned-community limit.
          </p>
        </div>
      </div>

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,0.42fr)_minmax(0,0.58fr)]">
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
              {!onPro ? (
                <span className="text-[11px] text-glitch-accent">Current</span>
              ) : null}
            </div>
            <p className="mt-1 text-[13px] text-glitch-muted">
              500 members · 100 channels · $0
            </p>
          </button>

          <button
            type="button"
            onClick={() => setPreview("PRO")}
            className={cn(
              "w-full rounded-xl border px-4 py-3.5 text-left transition-colors duration-200",
              preview === "PRO"
                ? "border-glitch-accent/45 bg-glitch-accent/10"
                : "border-glitch-border/60 hover:border-glitch-border",
            )}
          >
            <div className="flex items-baseline justify-between gap-2">
              <p className="text-[15px] font-medium text-glitch-text">
                {pro.name}
              </p>
              {onPro ? (
                <span className="text-[11px] text-glitch-accent">Current</span>
              ) : (
                <span className="text-[11px] text-glitch-muted">Explore Pro</span>
              )}
            </div>
            <p className="mt-1 text-[13px] text-glitch-muted">
              50,000 members · 500 channels ·{" "}
              {formatMinorCurrency(pro.priceMinor)} / mo
              <span className="text-glitch-muted"> · sample · not final</span>
            </p>
          </button>

          <div className="flex flex-wrap gap-2 pt-1">
            {preview === "PRO" && !onPro ? (
              <Button
                type="button"
                size="lg"
                className="h-10"
                onClick={() => {
                  setTarget("COMMUNITY_PRO");
                  setOpen(true);
                }}
              >
                Preview upgrade
              </Button>
            ) : null}
            {onPro ? (
              <>
                <Link
                  href={`/app/communities/${community.slug}/settings/membership`}
                  className={cn(buttonVariants({ size: "lg" }), "h-10")}
                >
                  Manage membership
                </Link>
                <Button
                  type="button"
                  size="lg"
                  variant="outline"
                  className="h-10"
                  onClick={() => {
                    setTarget("COMMUNITY_FREE");
                    setOpen(true);
                  }}
                >
                  Schedule Free
                </Button>
              </>
            ) : null}
            <Link
              href={`/app/communities/${community.slug}/settings/membership`}
              className={cn(
                buttonVariants({ variant: "ghost", size: "lg" }),
                "h-10",
              )}
            >
              See plan changes
            </Link>
          </div>
        </div>

        <CommunityCapacityPreview
          selected={preview}
          membersConsumed={membersConsumed}
          channelsConsumed={channelsConsumed}
          storageConsumed={storageConsumed}
        />
      </div>

      <section className="space-y-4 border-t border-glitch-border/40 pt-6">
        <p className="flex items-center gap-2 text-[13px] text-glitch-muted">
          <Sparkles className="size-3.5" aria-hidden />
          Coming later — community AI pool and live minutes stay Planned, not
          sold as live features here.
        </p>
        <div>
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            Free vs Community Pro
          </h2>
          <p className="mt-1 text-[13px] text-glitch-muted">
            Capacity preview above is primary. Catalog detail for this
            community scope:
          </p>
          <div className="mt-4">
            <EntitlementComparison
              leftName={free.name}
              rightName={pro.name}
              left={state.planEntitlements.filter(
                (e) => e.planVersionId === PV_COMMUNITY_FREE,
              )}
              right={state.planEntitlements.filter(
                (e) => e.planVersionId === PV_COMMUNITY_PRO,
              )}
              selected={preview === "PRO" ? "right" : "left"}
            />
          </div>
        </div>
      </section>

      <PlanChoiceDialog
        open={open}
        onOpenChange={setOpen}
        subscriberType="COMMUNITY"
        subscriberId={community.id}
        fromPlanName={current}
        toPlanCode={target}
        toPlanName={target === "COMMUNITY_PRO" ? pro.name : free.name}
        toPriceMinor={target === "COMMUNITY_PRO" ? pro.priceMinor : 0}
        mode={target === "COMMUNITY_PRO" ? (sub ? "upgrade" : "subscribe") : "downgrade"}
        targetLabel={community.name}
        thumbSrc={community.coverImage}
      />
    </div>
  );
}
