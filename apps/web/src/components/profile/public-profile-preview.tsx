"use client";

import Link from "next/link";

import { DecoratedAvatar, ProfileDecor } from "@/components/cosmetics/decorations";
import { InterestCollection } from "@/components/profile/interest-collection";
import { ProfileCover } from "@/components/profile/profile-cover";
import { buttonVariants } from "@/components/ui/button";
import { useMyLoadout } from "@/hooks/cosmetics/use-cosmetics";
import { cn } from "@/lib/utils";
import { useCommittedProfile } from "@/stores/profile-store";
import { useT } from "@/i18n/provider";

/**
 * Public-facing preview: only fields that would be visible to others.
 * Hides email, consents, blocks, sessions, OIDC, deletion, preference flags.
 */
export function PublicProfilePreview() {
  const t = useT();
  const { identity } = useCommittedProfile();
  const look = useMyLoadout().data ?? null;
  const framed = Boolean(look?.slots?.["profile.frame"]);

  if (identity.visibility === "PRIVATE") {
    return (
      <div className="space-y-4 pb-10">
        <div className="rounded-2xl border border-glitch-border bg-glitch-surface/40 p-8 text-center">
          <h2 className="font-display text-xl font-semibold text-glitch-text">
            {t("profileView.privateTitle")}
          </h2>
          <p className="mt-2 text-sm text-glitch-muted">
            {t("profileView.privateBody")}
          </p>
        </div>
        <Link
          href="/app/profile"
          className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
        >
          {t("profileView.backToOverview")}
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-6 pb-10">
      <p className="text-sm text-glitch-muted">
        {t("profileView.publicNote", { value: t(`profileSettings.visibility.${identity.visibility}`) })}
      </p>
      <section className={cn(!framed && "overflow-hidden rounded-2xl border border-glitch-border bg-glitch-surface/40")}>
        <ProfileDecor loadout={look}>
        <ProfileCover />
        <div className="relative px-4 pb-6 sm:px-6">
          <div className="-mt-12 flex items-end gap-4">
            <DecoratedAvatar loadout={look} size={104} className="shrink-0">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={identity.avatar.previewUrl}
                alt={t("profileView.avatarAlt", { name: identity.displayName })}
                className="size-24 rounded-full object-cover ring-4 ring-glitch-bg"
              />
            </DecoratedAvatar>
            <div className="pb-1">
              <h2 className="font-display text-2xl font-semibold text-glitch-text">
                {identity.displayName}
              </h2>
              <p className="font-mono text-sm text-glitch-accent">
                @{identity.handle}
              </p>
            </div>
          </div>
          <p className={cn(look?.slots?.["avatar.frame"] ? "mt-8" : "mt-5", "max-w-2xl whitespace-pre-wrap text-base leading-relaxed text-glitch-text/90")}>
            {identity.bio}
          </p>
        </div>
        </ProfileDecor>
      </section>

      <section className="space-y-3">
        <h3 className="font-display text-lg font-semibold text-glitch-text">
          {t("profileView.interestsTitle")}
        </h3>
        <InterestCollection interests={identity.interests} />
      </section>

      <Link
        href="/app/profile"
        className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
      >
        {t("profileView.backToOverview")}
      </Link>
    </div>
  );
}
