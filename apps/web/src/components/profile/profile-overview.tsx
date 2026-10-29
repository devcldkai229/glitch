"use client";

import Link from "next/link";
import { motion, useReducedMotion } from "motion/react";

import { InterestCollection } from "@/components/profile/interest-collection";
import { ProfileCover } from "@/components/profile/profile-cover";
import { buttonVariants } from "@/components/ui/button";
import {
  formatMemberSince,
  visibilityLabel,
} from "@/lib/profile/validation";
import { cn } from "@/lib/utils";
import { useCommittedProfile } from "@/stores/profile-demo-store";

const LOCALE_LABEL: Record<string, string> = {
  en: "English",
  vi: "Vietnamese",
};

export function ProfileOverview() {
  const { identity } = useCommittedProfile();
  const reduced = useReducedMotion();

  const editHref = "/app/profile/edit";
  const previewHref = "/app/profile/preview";

  return (
    <div className="space-y-8 pb-10">
      <motion.section
        initial={reduced ? false : { opacity: 0, y: 12 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.45 }}
        className="overflow-hidden rounded-2xl border border-glitch-border bg-glitch-surface/40"
      >
        <ProfileCover />
        <div className="relative px-4 pb-6 pt-0 sm:px-6">
          <div className="-mt-12 flex flex-col gap-4 sm:-mt-14 sm:flex-row sm:items-end sm:justify-between">
            <div className="flex items-end gap-4">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={identity.avatar.previewUrl}
                alt={`${identity.displayName}'s avatar`}
                className="size-24 rounded-full object-cover shadow-[0_12px_40px_rgba(0,0,0,0.5)] ring-4 ring-glitch-bg sm:size-28"
              />
              <div className="pb-1">
                <h2 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
                  {identity.displayName}
                </h2>
                <p className="font-mono text-sm text-glitch-accent">
                  @{identity.handle}
                </p>
              </div>
            </div>
            <div className="flex flex-wrap gap-2">
              <Link
                href={editHref}
                className={cn(buttonVariants({ variant: "default", size: "sm" }))}
              >
                Edit profile
              </Link>
              <Link
                href={previewHref}
                className={cn(buttonVariants({ variant: "outline", size: "sm" }))}
              >
                View public profile
              </Link>
            </div>
          </div>

          <p className="mt-5 max-w-2xl whitespace-pre-wrap text-base leading-relaxed text-glitch-text/90">
            {identity.bio}
          </p>

          <dl className="mt-5 flex flex-wrap gap-x-5 gap-y-2 text-sm text-glitch-muted">
            <div>
              <dt className="sr-only">Language</dt>
              <dd>{LOCALE_LABEL[identity.locale] ?? identity.locale}</dd>
            </div>
            <div>
              <dt className="sr-only">Timezone</dt>
              <dd>{identity.timezone}</dd>
            </div>
            <div>
              <dt className="sr-only">Member since</dt>
              <dd>Joined {formatMemberSince(identity.createdAt)}</dd>
            </div>
            <div>
              <dt className="sr-only">Visibility</dt>
              <dd>{visibilityLabel(identity.visibility)} profile</dd>
            </div>
          </dl>
        </div>
      </motion.section>

      <section className="space-y-3">
        <h3 className="font-display text-lg font-semibold text-glitch-text">
          About
        </h3>
        <p className="max-w-2xl text-sm leading-relaxed text-glitch-muted">
          This is how you show up on GLITCH — a personal space for interests and
          identity, separate from community feeds and messages.
        </p>
      </section>

      <section className="space-y-3">
        <div className="flex items-baseline justify-between gap-3">
          <h3 className="font-display text-lg font-semibold text-glitch-text">
            My interests
          </h3>
          <p className="text-xs text-glitch-muted">
            The things that make you, you.
          </p>
        </div>
        <InterestCollection interests={identity.interests} />
      </section>
    </div>
  );
}
