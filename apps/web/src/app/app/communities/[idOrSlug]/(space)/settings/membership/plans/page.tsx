"use client";

import { Users } from "lucide-react";
import { use } from "react";

import { EmptyState, ListSkeleton } from "@/components/common/states";
import { LiveBillingView } from "@/components/subscription/live-billing-view";
import { useShell } from "@/hooks/bff/use-shell";

/** Community plan (owner manages; moderators see it read-only, Subscription decides). */
export default function CommunityMembershipPlansPage({ params }: { params: Promise<{ idOrSlug: string }> }) {
  const { idOrSlug } = use(params);
  const shell = useShell();
  const community = shell.data?.communities?.find((c) => c.slug === idOrSlug || c.id === idOrSlug);
  if (shell.isPending) {
    return (
      <div className="p-6">
        <ListSkeleton rows={3} avatar={false} />
      </div>
    );
  }
  if (!community) {
    return <EmptyState icon={Users} title="Community not found" description="You may no longer be a member." />;
  }
  return (
    <div className="mx-auto w-full max-w-5xl px-4 py-6 sm:px-6">
      <LiveBillingView scope="COMMUNITY" communityId={community.id} title={`${community.name} plan`} />
    </div>
  );
}
