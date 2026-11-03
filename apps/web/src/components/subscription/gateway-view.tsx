"use client";

import Link from "next/link";

import { MembershipDevLab } from "@/components/subscription/dev-lab";
import { MembershipEditorialHero } from "@/components/subscription/membership-editorial-hero";
import { PreviewBanner } from "@/components/subscription/preview-banner";
import { buttonVariants } from "@/components/ui/button";
import {
  COMMUNITY_FREE_NEAR_CAP_ID,
  COMMUNITY_PRO_ID,
} from "@/data/subscription/fixtures";
import { COMMUNITY_WORLDS } from "@/data/community/fixtures";
import { cn } from "@/lib/utils";
import { displayPlanName } from "@/lib/subscription/selectors";
import { DEMO_USER_ID } from "@/data/subscription/types";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function MembershipGatewayView() {
  const state = useSubscriptionPreviewStore();
  const personalName = displayPlanName(state, "USER", DEMO_USER_ID);
  const owned = COMMUNITY_WORLDS.filter((c) =>
    [COMMUNITY_PRO_ID, COMMUNITY_FREE_NEAR_CAP_ID, "cw-orbit-ai"].includes(
      c.id,
    ),
  );

  return (
    <div className="space-y-10">
      <PreviewBanner />
      <MembershipEditorialHero
        eyebrow="Membership Studio"
        title="Make room for what matters."
        lead="Grow the communities you host and the space you keep for yourself — without mixing personal Plus with Community Pro. This is a local product preview; nothing is billed."
      />

      <div className="grid gap-6 lg:grid-cols-[1.35fr_1fr]">
        <section className="rounded-2xl border border-glitch-border/80 bg-[#12151c] p-6 sm:p-8">
          <p className="text-[11px] tracking-[0.12em] text-glitch-accent uppercase">
            For you
          </p>
          <h2 className="font-display mt-2 text-2xl font-semibold text-glitch-text">
            Personal room to host
          </h2>
          <p className="mt-3 max-w-md text-sm leading-relaxed text-glitch-muted">
            Free lets you start. Plus raises how many communities you can own.
            AI credits stay marked planned until that surface ships.
          </p>
          <p className="mt-4 text-sm text-glitch-text">
            Current: <strong>{personalName}</strong>
          </p>
          <div className="mt-6 flex flex-wrap gap-2">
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
              Account membership
            </Link>
          </div>
        </section>

        <section className="rounded-2xl border border-glitch-border/50 bg-glitch-surface/20 p-6">
          <p className="text-[11px] tracking-[0.12em] text-glitch-muted uppercase">
            For your community
          </p>
          <h2 className="font-display mt-2 text-xl font-semibold text-glitch-text">
            Grow a place people return to
          </h2>
          <p className="mt-2 text-sm text-glitch-muted">
            Community Pro expands members, channels, attachments and storage for
            one community — never your personal owned-community limit.
          </p>
          <ul className="mt-4 space-y-2">
            {owned.map((c) => (
              <li key={c.id}>
                <Link
                  href={`/app/communities/${c.slug}/settings/membership`}
                  className="flex items-center justify-between rounded-lg border border-glitch-border/40 px-3 py-2 text-sm transition hover:border-glitch-accent/40"
                >
                  <span className="text-glitch-text">{c.name}</span>
                  <span className="text-[11px] text-glitch-muted">
                    {displayPlanName(state, "COMMUNITY", c.id)}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      </div>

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
