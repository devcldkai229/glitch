"use client";

import Link from "next/link";

import { InterestCollection } from "@/components/profile/interest-collection";
import { ProfileCover } from "@/components/profile/profile-cover";
import { buttonVariants } from "@/components/ui/button";
import { visibilityLabel } from "@/lib/profile/validation";
import { cn } from "@/lib/utils";
import { useCommittedProfile } from "@/stores/profile-demo-store";

/**
 * Public-facing preview: only fields that would be visible to others.
 * Hides email, consents, blocks, sessions, OIDC, deletion, preference flags.
 */
export function PublicProfilePreview() {
  const { identity } = useCommittedProfile();

  if (identity.visibility === "PRIVATE") {
    return (
      <div className="space-y-4 pb-10">
        <div className="rounded-2xl border border-glitch-border bg-glitch-surface/40 p-8 text-center">
          <h2 className="font-display text-xl font-semibold text-glitch-text">
            This profile is private
          </h2>
          <p className="mt-2 text-sm text-glitch-muted">
            Only you can see full details while visibility is set to Private.
            Public visitors would see a limited placeholder.
          </p>
        </div>
        <Link
          href="/app/profile"
          className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
        >
          Back to overview
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-6 pb-10">
      <p className="text-sm text-glitch-muted">
        Public preview · {visibilityLabel(identity.visibility)} · private
        account settings are hidden
      </p>
      <section className="overflow-hidden rounded-2xl border border-glitch-border bg-glitch-surface/40">
        <ProfileCover />
        <div className="relative px-4 pb-6 sm:px-6">
          <div className="-mt-12 flex items-end gap-4">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={identity.avatar.previewUrl}
              alt={`${identity.displayName}'s avatar`}
              className="size-24 rounded-full object-cover ring-4 ring-glitch-bg"
            />
            <div className="pb-1">
              <h2 className="font-display text-2xl font-semibold text-glitch-text">
                {identity.displayName}
              </h2>
              <p className="font-mono text-sm text-glitch-accent">
                @{identity.handle}
              </p>
            </div>
          </div>
          <p className="mt-5 max-w-2xl whitespace-pre-wrap text-base leading-relaxed text-glitch-text/90">
            {identity.bio}
          </p>
        </div>
      </section>

      <section className="space-y-3">
        <h3 className="font-display text-lg font-semibold text-glitch-text">
          Interests
        </h3>
        <InterestCollection interests={identity.interests} />
      </section>

      <Link
        href="/app/profile"
        className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
      >
        Back to overview
      </Link>
    </div>
  );
}
