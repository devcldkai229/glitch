"use client";

import Image from "next/image";
import Link from "next/link";
import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Globe2, Hash, KeyRound, Layers, Lock, Megaphone, Radio, ScrollText, Users, Volume2 } from "lucide-react";

import { PageSkeleton } from "@/components/common/states";
import { JoinActionBar } from "@/components/community/join-action-bar";
import type { CommunityWorld, MembershipStatus, PublicChannelPreview } from "@/data/community/types";
import { useShell } from "@/hooks/bff/use-shell";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { useFormat, useT } from "@/i18n/provider";
import { getCommunityClient } from "@/lib/community/community-client";
import { communityPreviewToWorld } from "@/lib/community/mappers";
import { canShowPublicChannels } from "@/lib/community/membership";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { communityAccentClass, communityEdgeClass } from "@/lib/home/community-accent";
import { cn } from "@/lib/utils";

const channelIcon = {
  TEXT: Hash,
  ANNOUNCEMENT: Megaphone,
  LIVE: Radio,
  VOICE: Volume2,
} as const;

const RULES_PREVIEW = 3;

/** Public preview of a community (#8): its identity first, then what joining gets you. */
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

  return (
    <div className="min-h-full pb-28 sm:pb-16">
      <CommunityHero community={community} membership={membership} />
      <div className="mx-auto grid max-w-5xl gap-8 px-4 pt-8 sm:px-6 lg:grid-cols-[minmax(0,1fr)_300px] lg:gap-10">
        <main className="min-w-0 space-y-10">
          <section aria-labelledby="about-title">
            <h2 id="about-title" className="sr-only">
              {t("communityPage.about")}
            </h2>
            <p
              className={cn(
                "max-w-prose text-[17px] leading-[1.7] whitespace-pre-line",
                community.description ? "text-glitch-text/90" : "text-glitch-muted italic",
              )}
            >
              {community.description || t("communityPage.noDescription")}
            </p>
          </section>
          <ChannelShowcase community={community} membership={membership} />
        </main>
        <aside className="space-y-4 lg:sticky lg:top-6 lg:self-start">
          <GlanceCard community={community} />
          <RulesCard rules={community.rules} />
        </aside>
      </div>
      {/* Phones: the CTA docks above the bottom nav. Rendered outside the hero so its
          stacking context cannot trap the fixed bar under the page content. */}
      <div className="sm:hidden">
        <JoinActionBar community={community} membership={membership} layout="hero" />
      </div>
    </div>
  );
}

function CommunityHero({ community, membership }: { community: CommunityWorld; membership: MembershipStatus }) {
  const t = useT();
  const fmt = useFormat();
  const art = community.coverImage || community.artwork;
  return (
    <section className="relative isolate overflow-hidden">
      <div className="absolute inset-0 -z-10">
        {art ? (
          <Image src={art} alt="" fill priority sizes="100vw" className="object-cover object-center" />
        ) : (
          <div className={cn("absolute inset-0", communityAccentClass(community.accent))} aria-hidden />
        )}
        {/* Readable text over any artwork: a bottom fade into the page, a soft left vignette. */}
        <div className="absolute inset-0 bg-linear-to-t from-glitch-bg via-glitch-bg/75 to-glitch-bg/15" />
        <div className="absolute inset-0 bg-linear-to-r from-glitch-bg/70 via-transparent to-transparent" />
      </div>

      <div className="mx-auto flex min-h-[300px] max-w-5xl flex-col px-4 pt-4 pb-7 sm:min-h-[360px] sm:px-6">
        <Link
          href="/app/discover/communities"
          className="inline-flex w-fit items-center gap-1.5 rounded-lg bg-glitch-bg/60 px-3 py-1.5 text-xs text-glitch-text/80 ring-1 ring-white/10 backdrop-blur-sm transition-colors hover:text-glitch-text"
        >
          <ArrowLeft className="size-3.5" aria-hidden />
          {t("communityPage.back")}
        </Link>

        <div className="mt-auto flex flex-col gap-5 sm:flex-row sm:items-end">
          <div
            className={cn(
              "relative grid size-20 shrink-0 place-items-center rounded-3xl font-display text-2xl font-bold shadow-2xl ring-4 ring-glitch-bg sm:size-24 sm:text-3xl",
              communityAccentClass(community.accent),
            )}
            aria-hidden
          >
            {community.lettermark}
          </div>
          <div className="min-w-0 flex-1">
            {community.topicKeys.length > 0 ? (
              <ul className="mb-2.5 flex flex-wrap gap-1.5" aria-label={t("communityPage.topics")}>
                {community.topicKeys.map((key) => (
                  <li
                    key={key}
                    className="rounded-full bg-black/35 px-2.5 py-0.5 text-[12px] font-medium text-white/90 ring-1 ring-white/15 backdrop-blur-sm"
                  >
                    {t(`topics.labels.${key}`)}
                  </li>
                ))}
              </ul>
            ) : null}
            <h1 className="font-display text-3xl leading-tight font-semibold tracking-tight text-glitch-text text-balance sm:text-5xl">
              {community.name}
            </h1>
            <p className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-glitch-text/75">
              <span className="inline-flex items-center gap-1.5">
                <Users className="size-4" aria-hidden />
                {t("nav.membersCount", { count: community.memberCount, n: fmt.number(community.memberCount) })}
              </span>
              <span aria-hidden className="text-glitch-text/30">
                •
              </span>
              <span className="font-mono text-[13px]">@{community.slug}</span>
            </p>
          </div>
          <div className="shrink-0 max-sm:hidden">
            <JoinActionBar community={community} membership={membership} layout="hero" />
          </div>
        </div>
      </div>
    </section>
  );
}

/** Public channels grouped by category: a picture of what conversations happen here. */
function ChannelShowcase({ community, membership }: { community: CommunityWorld; membership: MembershipStatus }) {
  const t = useT();
  const groups = useMemo(() => {
    const m = new Map<string, PublicChannelPreview[]>();
    for (const ch of community.publicChannels) {
      const key = ch.categoryName ?? "";
      m.set(key, [...(m.get(key) ?? []), ch]);
    }
    return [...m.entries()];
  }, [community.publicChannels]);

  if (!canShowPublicChannels(community, membership) || community.publicChannels.length === 0) {
    return (
      <section>
        <h2 className="font-display text-xl font-semibold text-glitch-text">{t("communityPage.inside")}</h2>
        <p className="mt-2 text-sm text-glitch-muted">
          {community.visibility === "PRIVATE" ? t("communityPage.privateChannels") : t("communityPage.noChannels")}
        </p>
      </section>
    );
  }

  return (
    <section aria-labelledby="inside-title">
      <h2 id="inside-title" className="font-display text-xl font-semibold text-glitch-text">
        {t("communityPage.inside")}
      </h2>
      <p className="mt-1 text-sm text-glitch-muted">{t("communityPage.insideHint")}</p>
      <div className="mt-5 space-y-6">
        {groups.map(([category, channels]) => (
          <div key={category || "_"}>
            {category ? (
              <h3 className="mb-2 text-[11px] font-semibold tracking-[0.08em] text-glitch-muted uppercase">{category}</h3>
            ) : null}
            <ul className="grid gap-2 sm:grid-cols-2">
              {channels.map((ch) => {
                const Icon = channelIcon[ch.channelType] ?? Hash;
                return (
                  <li
                    key={ch.id}
                    className="group relative flex gap-3 overflow-hidden rounded-xl bg-glitch-surface/50 p-3 ring-1 ring-glitch-border/70 transition-colors hover:bg-glitch-surface/80"
                  >
                    <span
                      aria-hidden
                      className={cn("absolute inset-y-3 left-0 w-0.5 rounded-r-full opacity-60", communityEdgeClass(community.accent))}
                    />
                    <span className="grid size-9 shrink-0 place-items-center rounded-lg bg-glitch-bg/70 text-glitch-muted ring-1 ring-glitch-border/60">
                      <Icon className="size-4" aria-hidden />
                    </span>
                    <span className="min-w-0">
                      <span className="block truncate text-[15px] font-medium text-glitch-text">{ch.name}</span>
                      <span className="line-clamp-2 text-[13px] leading-snug text-glitch-muted">
                        {ch.topic || t(`manage.types.${ch.channelType}`)}
                      </span>
                    </span>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </div>
    </section>
  );
}

function GlanceCard({ community }: { community: CommunityWorld }) {
  const t = useT();
  const fmt = useFormat();
  const VisIcon = community.visibility === "PRIVATE" ? Lock : Globe2;
  const rows: { icon: typeof Users; label: string; value: string }[] = [
    { icon: Users, label: t("communityPage.glanceMembers"), value: fmt.number(community.memberCount) },
    { icon: Layers, label: t("communityPage.glanceChannels"), value: fmt.number(community.publicChannels.length) },
    { icon: KeyRound, label: t("communityPage.glanceAccess"), value: t(`communityPage.policy.${community.joinPolicy}`) },
    { icon: VisIcon, label: t("communityPage.glanceVisibility"), value: t(`communityPage.visibility.${community.visibility}`) },
  ];
  return (
    <section className="rounded-2xl bg-glitch-surface/50 p-4 ring-1 ring-glitch-border/70">
      <h2 className="text-[11px] font-semibold tracking-[0.08em] text-glitch-muted uppercase">{t("communityPage.glance")}</h2>
      <dl className="mt-3 space-y-2.5">
        {rows.map(({ icon: Icon, label, value }) => (
          <div key={label} className="flex items-center gap-3 text-sm">
            <Icon className="size-4 shrink-0 text-glitch-muted" aria-hidden />
            <dt className="text-glitch-muted">{label}</dt>
            <dd className="ml-auto font-medium text-glitch-text">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function RulesCard({ rules }: { rules: string[] }) {
  const t = useT();
  const [all, setAll] = useState(false);
  const shown = all ? rules : rules.slice(0, RULES_PREVIEW);
  return (
    <section className="rounded-2xl bg-glitch-surface/50 p-4 ring-1 ring-glitch-border/70">
      <h2 className="flex items-center gap-2 text-[11px] font-semibold tracking-[0.08em] text-glitch-muted uppercase">
        <ScrollText className="size-3.5" aria-hidden />
        {t("communityPage.rules")}
      </h2>
      {rules.length === 0 ? (
        <p className="mt-3 text-sm text-glitch-muted">{t("communityPage.noRules")}</p>
      ) : (
        <ol className="mt-3 space-y-2.5">
          {shown.map((rule, i) => (
            <li key={`${i}-${rule}`} className="flex gap-2.5 text-sm leading-snug text-glitch-text/85">
              <span className="grid size-5 shrink-0 place-items-center rounded-md bg-glitch-bg/70 font-mono text-[11px] text-glitch-muted ring-1 ring-glitch-border/60">
                {i + 1}
              </span>
              <span>{rule}</span>
            </li>
          ))}
        </ol>
      )}
      {rules.length > RULES_PREVIEW ? (
        <button
          type="button"
          onClick={() => setAll((v) => !v)}
          aria-expanded={all}
          className="mt-3 text-xs font-medium text-glitch-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          {all ? t("communityPage.rulesLess") : t("communityPage.rulesMore", { n: rules.length })}
        </button>
      ) : null}
    </section>
  );
}
