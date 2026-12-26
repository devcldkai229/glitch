"use client";

import Link from "next/link";
import type { CSSProperties } from "react";
import { Lock, TrendingUp, Users } from "lucide-react";

import { CommunityArtwork, CommunityMark } from "@/components/discovery/artwork";
import { useFormat, useT } from "@/i18n/provider";
import type { CommunityCard } from "@/lib/discovery/types";
import { catVar, primaryCategory } from "@/lib/discovery/visual";
import { cn } from "@/lib/utils";

export function communityHref(c: Pick<CommunityCard, "slug">, joined: boolean): string {
  return joined ? `/app/communities/${encodeURIComponent(c.slug)}/workspace` : `/app/communities/${encodeURIComponent(c.slug)}`;
}

/** Real activity facts only: members, people active this week (≥3), growth. */
export function CommunityStats({ c, className, light = false }: { c: CommunityCard; className?: string; light?: boolean }) {
  const t = useT();
  const fmt = useFormat();
  const growth = c.stats.growthPct;
  return (
    <p className={cn("flex flex-wrap items-center gap-x-3 gap-y-1 text-xs", light ? "text-white/80" : "text-glitch-muted", className)}>
      <span className="inline-flex items-center gap-1">
        <Users className="size-3.5" aria-hidden />
        {t("discovery.members", { count: c.memberCount, n: fmt.number(c.memberCount) })}
      </span>
      {c.stats.authors7d ? (
        <span>{t("discovery.activeWeek", { count: c.stats.authors7d, n: fmt.number(c.stats.authors7d) })}</span>
      ) : null}
      {growth !== null && growth >= 10 ? (
        <span className={cn("inline-flex items-center gap-1 font-medium", light ? "text-white" : "text-glitch-success")}>
          <TrendingUp className="size-3.5" aria-hidden />
          {t("discovery.growth", { n: fmt.number(Math.round(growth)) })}
        </span>
      ) : null}
    </p>
  );
}

export function TopicChips({ keys, max = 2, light = false }: { keys: string[]; max?: number; light?: boolean }) {
  const t = useT();
  const shown = keys.filter((k) => k.includes(".")).slice(0, max);
  if (shown.length === 0) return null;
  return (
    <span className="flex flex-wrap gap-1.5">
      {shown.map((k) => (
        <span
          key={k}
          className={cn(
            "rounded-full px-2 py-0.5 text-[11px] font-medium",
            light ? "bg-white/15 text-white backdrop-blur-sm" : "bg-glitch-surface-2 text-glitch-text/85",
          )}
        >
          {t(`topics.labels.${k}`)}
        </span>
      ))}
    </span>
  );
}

/** Large editorial card (Featured worlds / Spotlight). */
export function FeatureCard({ c, joined, priority = false, className }: { c: CommunityCard; joined: boolean; priority?: boolean; className?: string }) {
  const t = useT();
  return (
    <Link
      href={communityHref(c, joined)}
      className={cn(
        "group relative isolate flex min-h-72 flex-col justify-end overflow-hidden rounded-3xl p-5 ring-1 ring-white/10 transition focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none sm:p-7",
        className,
      )}
    >
      <CommunityArtwork community={c} className="absolute inset-0 -z-10" sizes="(max-width: 1024px) 100vw, 900px" priority={priority} />
      <div className="flex items-center gap-3">
        <CommunityMark community={c} size="lg" className="ring-2 ring-white/20" />
        <div className="min-w-0">
          <TopicChips keys={c.topicKeys} light />
          <p className="mt-1.5 line-clamp-2 font-display text-2xl leading-tight font-bold tracking-tight text-white sm:text-3xl">{c.name}</p>
        </div>
      </div>
      {c.description ? <p className="mt-3 line-clamp-2 max-w-xl text-sm text-white/85 sm:text-[15px]">{c.description}</p> : null}
      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <CommunityStats c={c} light />
        <span className="rounded-full bg-white px-3.5 py-1.5 text-xs font-semibold text-black transition group-hover:bg-white/90">
          {joined ? t("discovery.open") : c.joinPolicy === "INVITE_ONLY" ? t("discovery.view") : t("discovery.explore")}
        </span>
      </div>
    </Link>
  );
}

/** Standard card: artwork band, mark, name, topic, description, facts. */
export function CommunityTile({ c, joined, className }: { c: CommunityCard; joined: boolean; className?: string }) {
  const t = useT();
  const cat = catVar(primaryCategory(c.topicKeys));
  return (
    <Link
      href={communityHref(c, joined)}
      style={{ "--cat": cat } as CSSProperties}
      className={cn(
        "group flex h-full flex-col overflow-hidden rounded-2xl bg-glitch-surface ring-1 ring-glitch-border/70 transition duration-200 hover:ring-[color-mix(in_oklab,var(--cat)_55%,transparent)] focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none motion-safe:hover:-translate-y-0.5",
        className,
      )}
    >
      <div className="relative">
        <CommunityArtwork community={c} className="h-28" />
        {joined ? (
          <span className="absolute top-2.5 right-2.5 rounded-full bg-glitch-bg/80 px-2 py-0.5 text-[11px] font-medium text-glitch-text backdrop-blur">
            {t("discovery.joined")}
          </span>
        ) : c.joinPolicy === "INVITE_ONLY" || c.joinPolicy === "APPROVAL" ? (
          <span className="absolute top-2.5 right-2.5 inline-flex items-center gap-1 rounded-full bg-glitch-bg/80 px-2 py-0.5 text-[11px] font-medium text-glitch-text backdrop-blur">
            <Lock className="size-3" aria-hidden />
            {c.joinPolicy === "APPROVAL" ? t("discovery.approval") : t("discovery.inviteOnly")}
          </span>
        ) : null}
      </div>
      <div className="-mt-7 flex flex-1 flex-col px-4 pb-4">
        <CommunityMark community={c} className="relative ring-4 ring-glitch-surface" />
        <p className="mt-2 line-clamp-1 font-display text-[15px] font-semibold text-glitch-text">{c.name}</p>
        <div className="mt-1">
          <TopicChips keys={c.topicKeys} />
        </div>
        {c.description ? <p className="mt-2 line-clamp-2 text-[13px] leading-snug text-glitch-muted">{c.description}</p> : null}
        <CommunityStats c={c} className="mt-auto pt-3" />
      </div>
    </Link>
  );
}

/** Compact row (lists, gems, language shelves). */
export function CommunityRow({ c, joined, rank }: { c: CommunityCard; joined: boolean; rank?: number }) {
  return (
    <Link
      href={communityHref(c, joined)}
      className="group flex items-center gap-3 rounded-xl p-2 transition hover:bg-glitch-surface focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
    >
      {rank !== undefined ? <span className="w-5 shrink-0 text-center font-display text-sm font-bold text-glitch-muted tabular-nums">{rank}</span> : null}
      <CommunityMark community={c} />
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-semibold text-glitch-text">{c.name}</span>
        <CommunityStats c={c} className="mt-0.5" />
      </span>
    </Link>
  );
}
