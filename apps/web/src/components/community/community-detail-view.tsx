"use client";

import Image from "next/image";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Hash, Megaphone, Radio } from "lucide-react";

import { PageSkeleton } from "@/components/common/states";
import { JoinActionBar } from "@/components/community/join-action-bar";
import { StatusBadge } from "@/components/community/status-badge";
import type { MembershipStatus } from "@/data/community/types";
import { useShell } from "@/hooks/bff/use-shell";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { useT } from "@/i18n/provider";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityPreviewToWorld } from "@/lib/community/mappers";
import { canShowPublicChannels } from "@/lib/community/membership";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { communityAccentClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";

const channelIcon = {
  TEXT: Hash,
  ANNOUNCEMENT: Megaphone,
  LIVE: Radio,
} as const;

/** Public preview of a community (#8) with the join action. */
export function CommunityDetailView({ idOrSlug }: { idOrSlug: string }) {
  const { accessToken, status } = useCommunityAccessToken();
  const shell = useShell();
  const t = useT();

  const previewQ = useQuery({
    queryKey: communityQueryKeys.preview(idOrSlug),
    queryFn: () => getCommunityClient().getCommunityPreview(accessToken ?? "", idOrSlug),
    enabled: status !== "loading",
  });

  if (status === "loading" || previewQ.isLoading) {
    return <PageSkeleton />;
  }

  if (previewQ.isError || !previewQ.data) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">{t("communityPage.notFound")}</h1>
        <p className="mt-2 text-sm text-glitch-muted">{t("communityPage.notFoundBody", { name: idOrSlug })}</p>
        <Link href="/app/discover/communities" className="mt-4 text-sm text-glitch-accent hover:underline">
          {t("communityPage.back")}
        </Link>
      </div>
    );
  }

  const community = communityPreviewToWorld(previewQ.data);
  const isMember = (shell.data?.communities ?? []).some((c) => c.id === community.id);
  const membership: MembershipStatus = isMember ? "ACTIVE" : "NONE";
  const showChannels = canShowPublicChannels(community, membership);

  return (
    <div className="min-h-full">
      <div className="relative h-40 w-full sm:h-56">
        {community.coverImage ? (
          <Image src={community.coverImage} alt="" fill priority className="object-cover" sizes="100vw" />
        ) : (
          <div className={cn("absolute inset-0", communityAccentClass(community.accent))} aria-hidden />
        )}
        <div className="absolute inset-0 bg-linear-to-t from-glitch-bg via-glitch-bg/50 to-glitch-bg/10" />
        <Link
          href="/app/discover/communities"
          className="absolute top-4 left-4 inline-flex items-center gap-1.5 rounded-lg bg-glitch-bg/70 px-3 py-1.5 text-xs text-glitch-muted ring-1 ring-glitch-border backdrop-blur-sm hover:text-glitch-text"
        >
          <ArrowLeft className="size-3.5" aria-hidden />
          {t("communityPage.back")}
        </Link>
      </div>

      <div className="mx-auto max-w-3xl px-4 pb-16 sm:px-6">
        {/* relative z-10: this row overlaps the cover, whose absolute gradient would otherwise paint over the name. */}
        <div className="relative z-10 -mt-12 mb-6 flex items-end gap-4">
          <div
            className={cn(
              "relative flex size-20 shrink-0 items-center justify-center overflow-hidden rounded-2xl font-display text-2xl font-bold ring-2 ring-glitch-bg",
              communityAccentClass(community.accent),
            )}
          >
            {community.lettermark}
          </div>
          <div className="min-w-0 pb-1">
            <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
              {community.name}
            </h1>
            <p className="text-sm text-glitch-muted">
              {t("communityPage.handle", {
                slug: community.slug,
                members: t("members.summary", { count: community.memberCount }),
              })}
            </p>
          </div>
        </div>

        <JoinActionBar community={community} membership={membership} />

        {community.description ? (
          <p className="mt-8 text-base leading-relaxed text-glitch-text/90">{community.description}</p>
        ) : null}

        <section className="mt-10">
          <h2 className="font-display text-lg font-semibold text-glitch-text">{t("communityPage.rules")}</h2>
          {community.rules.length === 0 ? (
            <p className="mt-3 text-sm text-glitch-muted">{t("communityPage.noRules")}</p>
          ) : (
            <ol className="mt-3 list-decimal space-y-2 pl-5 text-sm text-glitch-muted">
              {community.rules.map((rule) => (
                <li key={rule}>{rule}</li>
              ))}
            </ol>
          )}
        </section>

        <section className="mt-10">
          <h2 className="font-display text-lg font-semibold text-glitch-text">{t("communityPage.channels")}</h2>
          {showChannels ? (
            <ul className="mt-3 space-y-2">
              {community.publicChannels.map((ch) => {
                const Icon = channelIcon[ch.channelType] ?? Hash;
                return (
                  <li
                    key={ch.id}
                    className="flex items-center gap-3 rounded-lg bg-glitch-surface/60 px-3 py-2.5 ring-1 ring-glitch-border"
                  >
                    <Icon className="size-4 text-glitch-muted" aria-hidden />
                    <span className="text-sm text-glitch-text">#{ch.name}</span>
                    <StatusBadge className="ml-auto">{t(`manage.types.${ch.channelType}`)}</StatusBadge>
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className="mt-3 text-sm text-glitch-muted">
              {community.visibility === "PRIVATE" ? t("communityPage.privateChannels") : t("communityPage.noChannels")}
            </p>
          )}
        </section>
      </div>
    </div>
  );
}
