"use client";

import Image from "next/image";
import Link from "next/link";
import { Hash, Megaphone, Newspaper, Sparkles, Users } from "lucide-react";

import { LifecycleBadges } from "@/components/community/admin/lifecycle-badges";
import { StatusBadge } from "@/components/community/status-badge";
import { buttonVariants } from "@/components/ui/button";
import type { CommunityWorld } from "@/data/community/types";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { useWorkspaceMembers } from "@/hooks/use-workspace-members";
import { useT } from "@/i18n/provider";
import { overviewEntryPoints } from "@/lib/community/channel-tree";
import { canViewChannel } from "@/lib/community/permissions";
import { memberById } from "@/lib/community/workspace-selectors";
import { communityAccentClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function OverviewView({ community }: { community: CommunityWorld }) {
  const { can } = useLiveCommunityGate();
  const t = useT();
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const bundle = useCommunityWorkspaceStore((s) => s.bundles[community.id]) ?? ensureBundle(community.id);
  const membersQ = useWorkspaceMembers(community.slug, true);
  const entries = overviewEntryPoints(bundle, (ch) => canViewChannel(can, ch));
  const announceMsgs = entries.announcements
    ? (bundle.pinnedByChannel?.[entries.announcements.id] ?? []).filter((m) => m.status !== "DELETED")
    : [];

  const isManager = can("MANAGE_COMMUNITY");
  const canManageCh = can("MANAGE_CHANNELS");
  const canInvite = can("CREATE_INVITE") || can("MANAGE_INVITES");
  const isNew = bundle.messages.length === 0;
  const faces = (membersQ.data?.items ?? []).slice(0, 5);

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <div className="relative mb-6 aspect-[2.4/1] overflow-hidden rounded-2xl">
        {community.coverImage ? (
          <Image
            src={community.coverImage}
            alt=""
            fill
            priority
            className="object-cover"
            sizes="(max-width:768px) 100vw, 768px"
          />
        ) : (
          // No cover uploaded: the community accent gradient, never <Image src="">.
          <div className={cn("absolute inset-0", communityAccentClass(community.accent))} aria-hidden />
        )}
        <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/40 to-transparent" />
        <div className="absolute right-4 bottom-4 left-4">
          <div className="mb-2 flex flex-wrap gap-2">
            <StatusBadge tone="accent">{t(`manage.visibilities.${community.visibility}`)}</StatusBadge>
            <LifecycleBadges communityId={community.id} />
          </div>
          <h1 className="font-display text-3xl font-semibold tracking-tight text-glitch-text sm:text-4xl">
            {community.name}
          </h1>
          <p className="mt-2 max-w-xl text-sm text-glitch-muted sm:text-base">{community.description}</p>
        </div>
      </div>

      <section className="mb-8">
        <h2 className="font-display text-lg font-semibold text-glitch-text">{t("overview.rules")}</h2>
        {community.rules.length > 0 ? (
          <ul className="mt-3 space-y-2 text-sm text-glitch-muted">
            {community.rules.map((rule) => (
              <li key={rule} className="border-l-2 border-glitch-accent/40 pl-3 leading-relaxed">
                {rule}
              </li>
            ))}
          </ul>
        ) : (
          <p className="mt-3 text-sm text-glitch-muted">{t("overview.noRules")}</p>
        )}
      </section>

      {announceMsgs.length > 0 && entries.announcements ? (
        <section className="mb-8">
          <h2 className="mb-3 font-display text-lg font-semibold text-glitch-text">{t("overview.announcements")}</h2>
          <div className="space-y-3">
            {announceMsgs.map((msg) => {
              const author = memberById(bundle, msg.authorId);
              return (
                <article key={msg.id} className="rounded-xl border border-glitch-border/80 bg-glitch-surface/40 p-4">
                  <p className="text-xs text-glitch-muted">
                    {t("overview.pinnedBy", { name: author?.displayName ?? t("workspace.member") })}
                  </p>
                  <p className="mt-2 text-sm leading-relaxed text-glitch-text">{msg.body}</p>
                  <Link
                    href={`/app/communities/${community.slug}/channels/${entries.announcements!.id}`}
                    className="mt-3 inline-block text-xs text-glitch-accent hover:underline"
                  >
                    {t("overview.openChannel", { name: entries.announcements!.name })}
                  </Link>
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
              <span className="block font-medium text-glitch-text">#{entries.general.name}</span>
              <span className="text-xs text-glitch-muted">{entries.general.topic || t("overview.generalHint")}</span>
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
              <span className="block font-medium text-glitch-text">#{entries.announcements.name}</span>
              <span className="text-xs text-glitch-muted">
                {entries.announcements.topic || t("overview.announceHint")}
              </span>
            </span>
          </Link>
        ) : null}
        <Link
          href={`/app/communities/${community.slug}/glints`}
          className="flex items-start gap-3 rounded-xl border border-glitch-border/80 p-4 transition-colors hover:bg-glitch-surface/50"
        >
          <Newspaper className="mt-0.5 size-5 text-glitch-accent" aria-hidden />
          <span>
            <span className="block font-medium text-glitch-text">{t("glints.tabs.news")}</span>
            <span className="text-xs text-glitch-muted">{t("glints.overviewHint")}</span>
          </span>
        </Link>
      </section>

      <section className="mb-8">
        <h2 className="mb-3 flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <Users className="size-5 text-glitch-accent" aria-hidden />
          {t("overview.members")}
        </h2>
        <p className="mb-3 text-sm text-glitch-muted">{t("members.summary", { count: community.memberCount })}</p>
        <ul className="flex flex-wrap gap-2">
          {faces.map((m) => (
            <li
              key={m.id}
              className="flex items-center gap-2 rounded-full border border-glitch-border/70 px-2.5 py-1 text-xs text-glitch-text"
            >
              <span className="flex size-6 items-center justify-center rounded-full bg-glitch-surface font-display text-[10px]">
                {m.lettermark}
              </span>
              {m.nickname || m.displayName}
            </li>
          ))}
        </ul>
      </section>

      <section className="mb-8 rounded-2xl border border-dashed border-glitch-border/80 p-5">
        <h2 className="flex items-center gap-2 font-display text-lg font-semibold text-glitch-text">
          <Sparkles className="size-5 text-glitch-accent" aria-hidden />
          {isNew ? t("overview.setupTitle") : t("overview.startTitle")}
        </h2>
        <ul className="mt-3 space-y-2 text-sm text-glitch-muted">
          <li>✓ {t("overview.tipTree")}</li>
          <li>✓ {t("overview.tipPerms")}</li>
          {entries.general ? <li>✓ {t("overview.tipHello", { name: entries.general.name })}</li> : null}
          {isManager ? <li>✓ {t("overview.tipInvite")}</li> : null}
        </ul>
        <div className="mt-4 flex flex-wrap gap-2">
          {canManageCh ? (
            <Link
              href={`/app/communities/${community.slug}/manage`}
              className={cn(buttonVariants(), "bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90")}
            >
              {t("overview.manageChannels")}
            </Link>
          ) : null}
          {canInvite ? (
            <Link
              href={`/app/communities/${community.slug}/settings/invites`}
              className={cn(buttonVariants({ variant: "outline" }), "border-glitch-border")}
            >
              {t("overview.invite")}
            </Link>
          ) : null}
          {!canManageCh && entries.general ? (
            <Link
              href={`/app/communities/${community.slug}/channels/${entries.general.id}`}
              className={cn(buttonVariants({ variant: "outline" }), "border-glitch-border")}
            >
              {t("overview.browse")}
            </Link>
          ) : null}
        </div>
      </section>
    </div>
  );
}
