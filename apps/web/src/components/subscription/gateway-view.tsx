"use client";

import { useState } from "react";
import Image from "next/image";
import Link from "next/link";

import { MembershipDevLab } from "@/components/subscription/dev-lab";
import { MembershipEditorialHero } from "@/components/subscription/membership-editorial-hero";
import { MembershipPass } from "@/components/subscription/membership-pass";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { buttonVariants } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { COMMUNITY_WORLDS } from "@/data/community/fixtures";
import {
  COMMUNITY_FREE_NEAR_CAP_ID,
  COMMUNITY_PRO_ID,
} from "@/data/subscription/fixtures";
import { communityAccentClass } from "@/lib/home/community-accent";
import {
  displayPlanName,
  usageFor,
} from "@/lib/subscription/selectors";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { cn } from "@/lib/utils";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function MembershipGatewayView() {
  const state = useSubscriptionPreviewStore();
  const canManage = useSubscriptionPreviewStore(
    (s) => s.canManageCommunityBilling,
  );
  const personalName = displayPlanName(state, "USER", DEMO_USER_ID);
  const owned = COMMUNITY_WORLDS.filter((c) =>
    [COMMUNITY_PRO_ID, COMMUNITY_FREE_NEAR_CAP_ID, "cw-orbit-ai"].includes(
      c.id,
    ),
  );
  const [scope, setScope] = useState<"you" | "community">("you");
  const [selectedId, setSelectedId] = useState(owned[0]?.id ?? COMMUNITY_PRO_ID);
  const selected =
    owned.find((c) => c.id === selectedId) ?? owned[0] ?? null;
  const communityPlan = selected
    ? displayPlanName(state, "COMMUNITY", selected.id)
    : "—";
  const members = selected
    ? usageFor(state, "COMMUNITY", selected.id, "community.member_limit")
    : null;
  const channels = selected
    ? usageFor(state, "COMMUNITY", selected.id, "community.channel_max")
    : null;

  return (
    <div className="space-y-8">
      <PreviewBanner />
      <MembershipEditorialHero
        eyebrow="Membership Studio"
        title="Make more of your space."
        lead="A membership for you. More possibilities for your community. Personal Plus never unlocks Community Pro — and the reverse is also true."
      />

      <Tabs
        value={scope}
        defaultValue="you"
        onValueChange={(v) => setScope(v as "you" | "community")}
        className="space-y-6"
      >
        <TabsList className="w-full max-w-md sm:w-auto">
          <TabsTrigger value="you" className="flex-1 sm:flex-none">
            For You
          </TabsTrigger>
          <TabsTrigger value="community" className="flex-1 sm:flex-none">
            For Your Community
          </TabsTrigger>
        </TabsList>

        <TabsContent
          value="you"
          className="motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-200"
        >
          <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,0.9fr)]">
            <div className="space-y-5">
              <div>
                <p className="text-[11px] tracking-[0.12em] text-glitch-accent uppercase">
                  Personal expression
                </p>
                <h2 className="font-display mt-2 text-2xl font-semibold text-glitch-text sm:text-3xl">
                  More room for what matters.
                </h2>
                <p className="mt-3 max-w-md text-sm leading-relaxed text-glitch-muted">
                  Make more space for the communities, ideas, and people you
                  care about. Free lets you start; Plus raises how many
                  communities you can own.
                </p>
                <p className="mt-4 text-sm text-glitch-text">
                  Current plan: <strong>{personalName}</strong>
                </p>
              </div>
              <ul className="space-y-2 text-sm text-glitch-muted">
                <li className="flex gap-2">
                  <span className="text-glitch-accent" aria-hidden>
                    ·
                  </span>
                  Owned communities: Free 5 → Plus 50
                </li>
                <li className="flex gap-2">
                  <span className="text-glitch-accent" aria-hidden>
                    ·
                  </span>
                  AI tokens stay Planned until that surface ships
                </li>
                <li className="flex gap-2">
                  <span className="text-glitch-accent" aria-hidden>
                    ·
                  </span>
                  Never grants Community Pro capacity
                </li>
              </ul>
              <div className="flex flex-wrap gap-2">
                <Link
                  href="/app/membership/personal"
                  className={cn(buttonVariants({}), "h-9")}
                >
                  Explore personal plans
                </Link>
                <Link
                  href="/app/profile/settings/membership"
                  className={cn(buttonVariants({ variant: "outline" }), "h-9")}
                >
                  My membership
                </Link>
              </div>
            </div>
            <MembershipPass planName={personalName} />
          </div>
        </TabsContent>

        <TabsContent
          value="community"
          className="motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-200"
        >
          <div className="space-y-5">
            <div>
              <p className="text-[11px] tracking-[0.12em] text-glitch-muted uppercase">
                Community growth
              </p>
              <h2 className="font-display mt-2 text-2xl font-semibold text-glitch-text sm:text-3xl">
                Built for communities going further.
              </h2>
              <p className="mt-3 max-w-xl text-sm leading-relaxed text-glitch-muted">
                More room for your members. More ways to bring ideas together.
                Community Pro expands capacity for one community — not your
                personal owned-community limit.
              </p>
            </div>

            <div className="flex flex-wrap gap-2">
              {owned.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  onClick={() => setSelectedId(c.id)}
                  className={cn(
                    "inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs motion-safe:transition-colors",
                    selectedId === c.id
                      ? "border-glitch-accent/50 bg-glitch-accent/15 text-glitch-text"
                      : "border-glitch-border/60 text-glitch-muted hover:border-glitch-border hover:text-glitch-text",
                  )}
                >
                  <span
                    className={cn(
                      "flex size-5 items-center justify-center rounded-full text-[9px] font-semibold",
                      communityAccentClass(c.accent),
                    )}
                  >
                    {c.lettermark}
                  </span>
                  {c.name}
                </button>
              ))}
            </div>

            {selected ? (
              <div className="overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface">
                <div className="relative h-36 w-full sm:h-44">
                  {selected.coverImage ? (
                    <Image
                      src={selected.coverImage}
                      alt=""
                      fill
                      className="object-cover"
                      sizes="800px"
                      priority
                    />
                  ) : (
                    <div
                      className={cn(
                        "size-full",
                        communityAccentClass(selected.accent),
                      )}
                    />
                  )}
                  <div className="absolute inset-0 bg-gradient-to-t from-glitch-surface via-glitch-surface/50 to-transparent" />
                  <div className="absolute bottom-4 left-4 flex items-end gap-3">
                    <span
                      className={cn(
                        "flex size-12 items-center justify-center rounded-xl font-display text-lg font-semibold ring-1 ring-white/10",
                        communityAccentClass(selected.accent),
                      )}
                    >
                      {selected.lettermark}
                    </span>
                    <div>
                      <p className="font-display text-xl font-semibold text-glitch-text">
                        {selected.name}
                      </p>
                      <p className="text-xs text-glitch-muted">
                        Current: {communityPlan}
                      </p>
                    </div>
                  </div>
                </div>
                <div className="grid gap-3 px-5 py-4 sm:grid-cols-3">
                  <CapacityChip
                    label="Members"
                    value={
                      members
                        ? `${members.consumed.toLocaleString()} / ${members.hardLimit?.toLocaleString() ?? "—"}`
                        : `${selected.memberCount.toLocaleString()}`
                    }
                  />
                  <CapacityChip
                    label="Channels"
                    value={
                      channels
                        ? `${channels.consumed} / ${channels.hardLimit ?? "—"}`
                        : String(selected.publicChannels.length)
                    }
                  />
                  <CapacityChip label="Plan" value={communityPlan} />
                </div>
                <div className="flex flex-wrap gap-2 border-t border-glitch-border/50 px-5 py-4">
                  {canManage ? (
                    <>
                      <Link
                        href={`/app/communities/${selected.slug}/settings/membership`}
                        className={cn(buttonVariants({}), "h-9")}
                      >
                        Community billing
                      </Link>
                      <Link
                        href={`/app/communities/${selected.slug}/settings/membership/plans`}
                        className={cn(
                          buttonVariants({ variant: "outline" }),
                          "h-9",
                        )}
                      >
                        Compare Free vs Pro
                      </Link>
                    </>
                  ) : (
                    <p className="text-sm text-glitch-muted">
                      Billing actions require community owner permission in this
                      preview.
                    </p>
                  )}
                </div>
              </div>
            ) : null}
          </div>
        </TabsContent>
      </Tabs>

      <section className="grid gap-4 border-t border-glitch-border/50 pt-8 sm:grid-cols-2">
        <div>
          <h3 className="font-display text-lg text-glitch-text">
            How membership works
          </h3>
          <ul className="mt-3 space-y-2 text-sm text-glitch-muted">
            <li>Personal Plus and Community Pro are separate billable scopes.</li>
            <li>Free means no subscription row — benefits still apply.</li>
            <li>Community roles do not override an expired paid entitlement.</li>
          </ul>
        </div>
        <div>
          <h3 className="font-display text-lg text-glitch-text">Honest limits</h3>
          <p className="mt-3 text-sm text-glitch-muted">
            Demo prices and quotas are placeholders from the Subscription API
            plan. Live streaming and AI pools show as Planned until those
            products exist.
          </p>
        </div>
      </section>

      <MembershipDevLab />
    </div>
  );
}

function CapacityChip({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-glitch-border/40 bg-glitch-bg/40 px-3 py-2">
      <p className="text-[10px] tracking-wide text-glitch-muted uppercase">
        {label}
      </p>
      <p className="mt-0.5 text-sm font-medium tabular-nums text-glitch-text">
        {value}
      </p>
    </div>
  );
}
