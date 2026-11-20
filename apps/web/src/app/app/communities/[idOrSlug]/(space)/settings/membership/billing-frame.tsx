"use client";

import type { ReactNode } from "react";

import { PageSkeleton } from "@/components/common/states";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { BillingTabs } from "@/components/subscription/billing-tabs";
import { useT } from "@/i18n/provider";
import type { CommunityWorld } from "@/data/community/types";

/** Billing chrome for a community: resolves it, shows the tabs, then renders the section. */
export function CommunityBillingFrame({
  idOrSlug,
  children,
  showTabs = true,
}: {
  idOrSlug: string;
  children: (community: CommunityWorld, base: string) => ReactNode;
  showTabs?: boolean;
}) {
  const community = useCommunityFromSlug(idOrSlug);
  const t = useT();
  if (!community) {
    return (
      <div className="p-6">
        <PageSkeleton />
      </div>
    );
  }
  const base = `/app/communities/${community.slug}/settings/membership`;
  return (
    <div className="mx-auto w-full max-w-5xl px-4 py-6 sm:px-6">
      <h1 className="mb-1 font-display text-2xl font-semibold text-glitch-text">{t("billing.communityPlan")}</h1>
      <p className="mb-6 text-sm text-glitch-muted">{community.name}</p>
      {showTabs ? <BillingTabs base={base} /> : null}
      {children(community, base)}
    </div>
  );
}
