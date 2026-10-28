"use client";

import Image from "next/image";
import Link from "next/link";
import { Hash, Megaphone, Sparkles, Users } from "lucide-react";

import { LifecycleBadges } from "@/components/community/admin/lifecycle-badges";
import { StatusBadge } from "@/components/community/status-badge";
import { buttonVariants } from "@/components/ui/button";
import { memberById, messagesForChannel } from "@/data/community/workspace-fixtures";
import type { CommunityWorld } from "@/data/community/types";
import { overviewEntryPoints } from "@/lib/community/channel-tree";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import {
  canCreateInvite,
  canManageChannels,
  canManageCommunity,
  canViewChannel,
  hasEffectiveCapability,
} from "@/lib/community/permissions";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function OverviewView({ community }: { community: CommunityWorld }) {
  const { live, can, persona, liveBits } = useLiveCommunityGate();
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const bundle = ensureBundle(community.id);
  const entries = overviewEntryPoints(bundle, (ch) =>
    live
      ? hasEffectiveCapability(persona, liveBits, "VIEW_CHANNEL")
      : canViewChannel(persona, ch),
  );
  const announceMsgs = entries.announcements
    ? messagesForChannel(bundle, entries.announcements.id).filter((m) => m.pinned)
    : [];

  const isOwner = live ? can("MANAGE_COMMUNITY") : canManageCommunity(persona);
  const canManageCh = live
    ? can("MANAGE_CHANNELS")
    : canManageChannels(persona);
  const canInvite = live ? can("CREATE_INVITE") : canCreateInvite(persona);
  const isNew = community.demoCreated || bundle.messages.length === 0;

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <div className="relative mb-6 aspect-[2.4/1] overflow-hidden rounded-2xl">
        <Image
          src={community.coverImage}
          alt=""
          fill
          priority
          className="object-cover"
          sizes="(max-width:768px) 100vw, 768px"
        />
        <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/40 to-transparent" />
        <div className="absolute bottom-4 left-4 right-4">
          <div className="mb-2 flex flex-wrap gap-2">
            <StatusBadge tone="accent">{community.visibility}</StatusBadge>
            <LifecycleBadges communityId={community.id} />
            {!live ? (
              <StatusBadge>Preview persona: {persona}</StatusBadge>
            ) : null}
          </div>
          <h1 className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl">
            {community.name}
          </h1>
          <p className="mt-2 max-w-xl text-sm text-glitch-muted sm:text-base">
            {community.description}
          </p>
        </div>
      </div>

      <section className="mb-8">
        <h2 className="font-display text-lg font-semibold text-glitch-text">
          House rules
        </h2>
        <ul className="mt-3 space-y-2 text-sm text-glitch-muted">
          {community.rules.map((rule) => (
            <li
              key={rule}
              className="border-l-2 border-glitch-accent/40 pl-3 leading-relaxed"
            >
              {rule}
            </li>
          ))}
        </ul>
      </section>

      {announceMsgs.length > 0 ? (
        <section className="mb-8">
          <h2 className="mb-3 font-display text-lg font-semibold text-glitch-text">
            Featured announcements
          </h2>
          <div className="space-y-3">
            {announceMsgs.map((msg) => {
              const author = memberById(bundle, msg.authorId);
              return (
                <article
                  key={msg.id}
                  className="rounded-xl border border-glitch-border/80 bg-glitch-surface/40 p-4"
                >
                  <p className="text-xs text-glitch-muted">
                    {author?.displayName ?? "Member"} · pinned
                  </p>
                  <p className="mt-2 text-sm leading-relaxed text-glitch-text">
                    {msg.body}
                  </p>
                  {entries.announcements ? (
                    <Link
                      href={`/app/communities/${community.slug}/channels/${entries.announcements.id}`}
                      className="mt-3 inline-block text-xs text-glitch-accent hover:underline"
                    >
                      Open #announcements
                    </Link>
                  ) : null}
                </article>
              );
            })}
          </div>
        </section>
      ) : null}

      <section className="mb-8 grid gap-3 sm:grid-cols-2">
        {entries.general ? (
          <Link
            href={`/app/communities/${community.slug}/channels/${entries.general.id}`}
            className="flex items-start gap-3 rounded-xl border border-glitch-border/80 p-4 transition-colors hover:bg-glitch-surface/50"
          >
            <Hash className="mt-0.5 size-5 text-glitch-accent" aria-hidden />
            <span>
              <span className="block font-medium text-glitch-text">#general</span>
              <span className="text-xs text-glitch-muted">
                {entries.general.topic || "Jump into conversation"}
              </span>
            </span>
          </Link>
        ) : null}
        {entries.announcements ? (
          <Link
            href={`/app/communities/${community.slug}/channels/${entries.announcements.id}`}
            className="flex items-start gap-3 rounded-xl border border-glitch-border/80 p-4 transition-colors hover:bg-glitch-surface/50"
          >
            <Megaphone className="mt-0.5 size-5 text-glitch-accent" aria-hidden />
            <span>
              <span className="block font-medium text-glitch-text">
                #announcements
              </span>
              <span className="text-xs text-glitch-muted">
                Releases and important notes
              </span>
            </span>
          </Link>
        ) : null}
      </section>

      <section className="mb-8">
        <h2 className="mb-3 flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <Users className="size-5 text-glitch-accent" aria-hidden />
          Members
        </h2>
        <p className="mb-3 text-sm text-glitch-muted">
          {community.memberCount.toLocaleString()} members · showing sample faces
        </p>
        <ul className="flex flex-wrap gap-2">
          {bundle.members.slice(0, 5).map((m) => (
            <li
              key={m.id}
              className="flex items-center gap-2 rounded-full border border-glitch-border/70 px-2.5 py-1 text-xs text-glitch-text"
            >
              <span className="flex size-6 items-center justify-center rounded-full bg-glitch-surface font-display text-[10px]">
                {m.lettermark}
              </span>
              {m.displayName}
            </li>
          ))}
        </ul>
      </section>

      <section className="mb-8 rounded-2xl border border-dashed border-glitch-border/80 p-5">
        <h2 className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <Sparkles className="size-5 text-glitch-accent" aria-hidden />
          {isNew ? "Set up your space" : "Getting started"}
        </h2>
        <ul className="mt-3 space-y-2 text-sm text-glitch-muted">
          <li>✓ Browse the channel tree on the left</li>
          {!live ? (
            <li>✓ Switch preview persona to see gated actions</li>
          ) : (
            <li>✓ Actions follow your live Community permissions</li>
          )}
          {entries.general ? (
            <li>✓ Say hello conceptually in #general (local draft only)</li>
          ) : null}
          {isOwner ? <li>✓ Invite members and configure channels</li> : null}
        </ul>
        <div className="mt-4 flex flex-wrap gap-2">
          {isOwner || canManageCh ? (
            <Link
              href={`/app/communities/${community.slug}/manage`}
              className={cn(
                buttonVariants(),
                "bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90",
              )}
            >
              Manage channels
            </Link>
          ) : null}
          {canInvite ? (
            <Link
              href={
                live
                  ? `/app/communities/${community.slug}/settings/invites`
                  : "/invite/demo-open"
              }
              className={cn(
                buttonVariants({ variant: "outline" }),
                "border-glitch-border",
              )}
            >
              Invite friends
            </Link>
          ) : null}
          {!canManageCh ? (
            <Link
              href={
                entries.general
                  ? `/app/communities/${community.slug}/channels/${entries.general.id}`
                  : `/app/discover/communities`
              }
              className={cn(
                buttonVariants({ variant: "outline" }),
                "border-glitch-border",
              )}
            >
              Browse channels
            </Link>
          ) : null}
        </div>
      </section>
    </div>
  );
}
