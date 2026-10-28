"use client";

import Image from "next/image";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Hash, Megaphone, Radio } from "lucide-react";

import { JoinActionBar } from "@/components/community/join-action-bar";
import { StatusBadge } from "@/components/community/status-badge";
import type { CommunityWorld, MembershipStatus } from "@/data/community/types";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { getCommunityClient } from "@/lib/community/community-client";
import { isCommunityLive } from "@/lib/community/community-data-source";
import { communityPreviewToWorld } from "@/lib/community/mappers";
import { canShowPublicChannels } from "@/lib/community/membership";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { communityAccentClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

const channelIcon = {
  TEXT: Hash,
  ANNOUNCEMENT: Megaphone,
  LIVE: Radio,
} as const;

export function CommunityDetailView({ idOrSlug }: { idOrSlug: string }) {
  const live = isCommunityLive();
  if (live) {
    return <LiveCommunityDetailView idOrSlug={idOrSlug} />;
  }
  return <FixtureCommunityDetailView idOrSlug={idOrSlug} />;
}

function LiveCommunityDetailView({ idOrSlug }: { idOrSlug: string }) {
  const { accessToken, status } = useCommunityAccessToken();

  const previewQ = useQuery({
    queryKey: communityQueryKeys.preview(idOrSlug),
    queryFn: async () =>
      getCommunityClient().getCommunityPreview(accessToken ?? "", idOrSlug),
    enabled: status !== "loading",
  });

  if (status === "loading" || previewQ.isLoading) {
    return (
      <div className="flex min-h-[50vh] items-center justify-center text-sm text-glitch-muted">
        Loading preview…
      </div>
    );
  }

  if (previewQ.isError || !previewQ.data) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Community not found
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          {previewQ.error instanceof Error
            ? previewQ.error.message
            : `No preview for “${idOrSlug}”.`}
        </p>
        <Link
          href="/app/discover/communities"
          className="mt-4 text-sm text-glitch-accent hover:underline"
        >
          Back to Discover
        </Link>
      </div>
    );
  }

  const community = communityPreviewToWorld(previewQ.data);
  // Preview tree is already public-only; treat as non-member for channel gate.
  const membership: MembershipStatus = "NONE";

  return <DetailBody community={community} membership={membership} live />;
}

function FixtureCommunityDetailView({ idOrSlug }: { idOrSlug: string }) {
  const getBySlug = useCommunityPreviewStore((s) => s.getBySlug);
  const getById = useCommunityPreviewStore((s) => s.getById);
  const membershipOf = useCommunityPreviewStore((s) => s.membershipOf);

  const community = getBySlug(idOrSlug) ?? getById(idOrSlug);
  if (!community) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Community not found
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          No preview community matches “{idOrSlug}”.
        </p>
        <Link
          href="/app/discover/communities"
          className="mt-4 text-sm text-glitch-accent hover:underline"
        >
          Back to Discover
        </Link>
      </div>
    );
  }

  const membership = membershipOf(community.id);
  return (
    <DetailBody community={community} membership={membership} live={false} />
  );
}

function DetailBody({
  community,
  membership,
  live,
}: {
  community: CommunityWorld;
  membership: MembershipStatus;
  live: boolean;
}) {
  const showChannels = canShowPublicChannels(community, membership);

  return (
    <div className="min-h-full">
      <div className="relative h-56 w-full sm:h-72 lg:h-80">
        {community.coverImage ? (
          <Image
            src={community.coverImage}
            alt=""
            fill
            priority
            className="object-cover"
            sizes="100vw"
          />
        ) : (
          <div
            className={cn(
              "absolute inset-0",
              communityAccentClass(community.accent),
            )}
            aria-hidden
          />
        )}
        <div className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/50 to-glitch-bg/10" />
        <Link
          href="/app/discover/communities"
          className="absolute top-4 left-4 inline-flex items-center gap-1.5 rounded-lg bg-glitch-bg/70 px-3 py-1.5 text-xs text-glitch-muted backdrop-blur-sm ring-1 ring-glitch-border hover:text-glitch-text"
        >
          <ArrowLeft className="size-3.5" aria-hidden />
          Discover
        </Link>
      </div>

      <div className="mx-auto max-w-3xl px-4 pb-16 sm:px-6">
        <div className="-mt-12 mb-6 flex items-end gap-4">
          <div
            className={cn(
              "relative flex size-20 shrink-0 items-center justify-center overflow-hidden rounded-2xl font-display text-2xl font-bold ring-2 ring-glitch-bg",
              communityAccentClass(community.accent),
            )}
          >
            {community.iconImage ? (
              <Image
                src={community.iconImage}
                alt=""
                fill
                className="object-cover"
              />
            ) : (
              community.lettermark
            )}
          </div>
          <div className="min-w-0 pb-1">
            <h1 className="font-display text-2xl font-semibold tracking-tight text-glitch-text sm:text-3xl">
              {community.name}
            </h1>
            <p className="text-sm text-glitch-muted">
              @{community.slug} · {community.memberCount.toLocaleString()} members
              {community.memberLimit != null
                ? ` / ${community.memberLimit}`
                : ""}
              {live ? " · live #8" : ""}
            </p>
          </div>
        </div>

        <JoinActionBar
          community={community}
          liveMembership={live ? membership : undefined}
        />

        <p className="mt-8 text-base leading-relaxed text-glitch-text/90">
          {community.description}
        </p>

        <div className="mt-4 flex flex-wrap gap-2">
          {community.topicKeys.map((key) => (
            <StatusBadge key={key}>{key}</StatusBadge>
          ))}
        </div>

        <section className="mt-10">
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            Rules
          </h2>
          {community.rules.length === 0 ? (
            <p className="mt-3 text-sm text-glitch-muted">
              {live
                ? "Rules are not returned by preview #8 yet."
                : "No rules listed."}
            </p>
          ) : (
            <ol className="mt-3 list-decimal space-y-2 pl-5 text-sm text-glitch-muted">
              {community.rules.map((rule) => (
                <li key={rule}>{rule}</li>
              ))}
            </ol>
          )}
        </section>

        <section className="mt-10">
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            Channel preview
          </h2>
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
                    <StatusBadge className="ml-auto">{ch.channelType}</StatusBadge>
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className="mt-3 text-sm text-glitch-muted">
              {community.visibility === "PRIVATE"
                ? "Private communities hide channel names until you are an active member."
                : "No public channels listed for this preview."}
            </p>
          )}
        </section>

        {community.demoCreated ? (
          <p className="mt-8 text-xs text-glitch-muted">
            Demo-created in this session — not saved to any database.
          </p>
        ) : null}
      </div>
    </div>
  );
}
