"use client";

import Link from "next/link";

import { PermissionSimulator } from "@/components/community/people/permission-simulator";
import { useCommunityFromSlug } from "@/components/community/people/use-community-from-slug";
import { buttonVariants } from "@/components/ui/button";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { cn } from "@/lib/utils";

export function SimulatorClient({ idOrSlug }: { idOrSlug: string }) {
  const community = useCommunityFromSlug(idOrSlug);
  if (!community) return null;

  if (isCommunityLive()) {
    return (
      <div className="mx-auto flex min-h-[40vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Simulator unavailable
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          Permission simulator is fixture-only. Live mode uses Community #15
          effective permissions.
        </p>
        <Link
          href={`/app/communities/${community.slug}/settings`}
          className={cn(buttonVariants({ variant: "outline" }), "mt-4")}
        >
          Back to settings
        </Link>
      </div>
    );
  }

  return <PermissionSimulator community={community} />;
}
