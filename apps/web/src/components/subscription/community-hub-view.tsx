"use client";

import { useState } from "react";
import Link from "next/link";
import Image from "next/image";

import { CancellationDialog } from "@/components/subscription/cancellation-dialog";
import { CurrentPlanRail } from "@/components/subscription/current-plan-rail";
import { MembershipDevLab } from "@/components/subscription/dev-lab";
import { PlanChangeSheet } from "@/components/subscription/plan-change-sheet";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { StatusTimeline } from "@/components/subscription/status-timeline";
import { UsageMeter } from "@/components/subscription/usage-meter";
import { Button, buttonVariants } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import {
  currentSubscription,
  displayPlanName,
  entitlementFor,
  planForVersion,
  usageFor,
} from "@/lib/subscription/selectors";
import { formatIsoDate } from "@/lib/subscription/format";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function CommunityHubView({ community }: { community: CommunityWorld }) {
  const state = useSubscriptionPreviewStore();
  const canManage = useSubscriptionPreviewStore(
    (s) => s.canManageCommunityBilling,
  );
  const resume = useSubscriptionPreviewStore((s) => s.resumeSubscription);
  const advance = useSubscriptionPreviewStore((s) => s.advance);
  const notice = useSubscriptionPreviewStore((s) => s.notice);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [upgradeOpen, setUpgradeOpen] = useState(false);

  const sub = currentSubscription(state, "COMMUNITY", community.id);
  const planName = displayPlanName(state, "COMMUNITY", community.id);
  const plan = sub ? planForVersion(state, sub.planVersionId) : undefined;
  const pro = state.plans.find((p) => p.code === "COMMUNITY_PRO")!;
  const expiredRow = state.subscriptions.find(
    (s) =>
      s.subscriberType === "COMMUNITY" &&
      s.subscriberId === community.id &&
      s.status === "EXPIRED",
  );
  const status =
    expiredRow && !sub
      ? ("EXPIRED" as const)
      : !sub || sub.status === "CANCELED"
        ? ("FREE" as const)
        : sub.status;

  const meters: Array<{
    key: Parameters<typeof entitlementFor>[3];
    label: string;
    unit: "count" | "mb";
    availability?: "ACTIVE" | "PLANNED";
  }> = [
    { key: "community.member_limit", label: "Members", unit: "count" },
    { key: "community.channel_max", label: "Channels", unit: "count" },
    {
      key: "message.attachment_max_mb",
      label: "Attachment max",
      unit: "mb",
    },
    {
      key: "upload.storage_mb_month",
      label: "Storage / month",
      unit: "mb",
    },
    {
      key: "media.live_minutes_month",
      label: "Live minutes",
      unit: "count",
      availability: "PLANNED",
    },
    {
      key: "ai.tokens_month",
      label: "Community AI pool",
      unit: "count",
      availability: "PLANNED",
    },
  ];

  const base = `/app/communities/${community.slug}/settings/membership`;
  const transitions = state.transitions.filter(
    (t) => sub && t.subscriptionId === sub.id,
  );
  const pendingDowngrade = Boolean(sub?.scheduledPlanVersionId);

  if (!canManage) {
    return (
      <div className="space-y-4 p-6">
        <PreviewBanner />
        <h1 className="font-display text-2xl text-glitch-text">
          {community.name} membership
        </h1>
        <p className="max-w-md text-sm text-glitch-muted">
          Only community owners see billing details in this preview. Ask an
          owner if you need capacity changes — roles alone cannot unlock paid
          entitlements.
        </p>
        <MembershipDevLab />
      </div>
    );
  }

  return (
    <div className="space-y-6 p-6">
      <PreviewBanner />
      {notice ? (
        <p className="text-xs text-glitch-accent" role="status">
          {notice}
        </p>
      ) : null}

      <div className="relative overflow-hidden rounded-2xl border border-glitch-border/70">
        <div className="relative h-28 w-full bg-glitch-surface">
          {community.coverImage ? (
            <Image
              src={community.coverImage}
              alt=""
              fill
              className="object-cover opacity-80"
              sizes="800px"
            />
          ) : null}
        </div>
        <div className="space-y-1 px-5 py-4">
          <p className="text-[11px] tracking-wide text-glitch-muted uppercase">
            Grow {community.name}
          </p>
          <h1 className="font-display text-2xl font-semibold text-glitch-text">
            Community membership
          </h1>
        </div>
      </div>

      <CurrentPlanRail
        planName={planName}
        status={status}
        priceMinor={plan?.priceMinor}
        currency={plan?.currency}
        periodEnd={sub?.currentPeriodEnd}
        cancelAtPeriodEnd={sub?.cancelAtPeriodEnd}
      />

      {pendingDowngrade ? (
        <p className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-100/90">
          Downgrade to Community Free is scheduled for{" "}
          {formatIsoDate(sub?.nextTransitionAt ?? sub?.currentPeriodEnd)}.
          Current usage may exceed Free caps — decision preview only.
        </p>
      ) : null}

      <div className="grid gap-3 sm:grid-cols-2">
        {meters.map((m) => {
          const ent = entitlementFor(state, "COMMUNITY", community.id, m.key);
          const u = usageFor(state, "COMMUNITY", community.id, m.key);
          return (
            <UsageMeter
              key={m.key}
              label={m.label}
              unit={m.unit}
              consumed={u?.consumed ?? 0}
              reserved={u?.reserved ?? 0}
              hardLimit={ent?.hardLimit ?? null}
              availability={m.availability ?? ent?.availability}
              resetLabel={u ? formatIsoDate(u.periodEnd) : undefined}
            />
          );
        })}
      </div>

      <div className="flex flex-wrap gap-2">
        <Link
          href={`${base}/plans`}
          className={cn(buttonVariants({ variant: "outline" }), "h-9")}
        >
          Compare plans
        </Link>
        <Link
          href={`${base}/usage`}
          className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
        >
          Usage
        </Link>
        <Link
          href={`${base}/activity`}
          className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
        >
          Activity
        </Link>
        <Link
          href={`${base}/invoices`}
          className={cn(buttonVariants({ variant: "ghost" }), "h-9")}
        >
          Invoices
        </Link>
        {planName !== "Community Pro" ? (
          <Button type="button" className="h-9" onClick={() => setUpgradeOpen(true)}>
            Explore Community Pro
          </Button>
        ) : null}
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
          <Button type="button" className="h-9" onClick={() => resume(sub.id)}>
            Resume
          </Button>
        ) : null}
        {sub?.scheduledPlanVersionId || sub?.cancelAtPeriodEnd ? (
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

      <PlanChangeSheet
        open={upgradeOpen}
        onOpenChange={setUpgradeOpen}
        subscriberType="COMMUNITY"
        subscriberId={community.id}
        fromPlanName={planName}
        toPlanCode="COMMUNITY_PRO"
        toPlanName={pro.name}
        toPriceMinor={pro.priceMinor}
        mode={sub ? "upgrade" : "subscribe"}
        targetLabel={community.name}
        thumbSrc={community.coverImage}
      />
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
