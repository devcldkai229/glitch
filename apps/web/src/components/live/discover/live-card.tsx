"use client";

import Link from "next/link";
import { useState } from "react";
import { Eye, Users } from "lucide-react";

import { UserAvatar } from "@/components/common/user-avatar";
import { useFormat, useT } from "@/i18n/provider";
import { topicArt } from "@/lib/live/discovery";
import { thumbnailUrl, type Broadcast, type LiveRefs } from "@/lib/live/types";
import { cn } from "@/lib/utils";

/** The localised label of a topic key (taxonomy), or null. */
export function useTopicLabel() {
  const t = useT();
  return (topic?: string | null) => {
    if (!topic) return null;
    const label = t(`topics.labels.${topic}`);
    return label === `topics.labels.${topic}` ? null : label;
  };
}

/**
 * The picture of a live: the latest frame Broadcast grabbed (refreshed every
 * ~30 s, no media connection), else its "Live Aura": the topic's artwork,
 * softened, with the host in the middle. Never a blank box.
 */
export function LiveThumb({ b, refs, className, sizes = "small" }: { b: Broadcast; refs: LiveRefs; className?: string; sizes?: "small" | "large" }) {
  const [broken, setBroken] = useState(false);
  const src = broken ? null : thumbnailUrl(b);
  const host = refs.profiles[b.host_user_id];
  return (
    <div className={cn("relative overflow-hidden bg-glitch-surface-2", className)}>
      {src ? (
        <>
          {/* A blurred copy fills the box so a portrait frame in a wide card has no bars. */}
          {/* eslint-disable-next-line @next/next/no-img-element -- authenticated BFF image, changes every 30 s */}
          <img src={src} alt="" aria-hidden className="absolute inset-0 size-full scale-110 object-cover opacity-60 blur-xl" />
          {/* eslint-disable-next-line @next/next/no-img-element -- authenticated BFF image, changes every 30 s */}
          <img
            src={src}
            alt=""
            loading="lazy"
            decoding="async"
            onError={() => setBroken(true)}
            className="relative size-full object-contain"
            data-testid="live-thumb"
          />
        </>
      ) : (
        <div className="absolute inset-0" data-testid="live-aura">
          {/* eslint-disable-next-line @next/next/no-img-element -- shipped topic artwork */}
          <img src={topicArt(b.topic_key)} alt="" aria-hidden className="size-full scale-110 object-cover opacity-70 blur-[2px] saturate-125" />
          <div className="absolute inset-0 bg-[radial-gradient(60%_60%_at_50%_45%,transparent,rgba(5,6,10,0.75))]" />
          <div className="absolute inset-0 grid place-items-center">
            <span className="rounded-full p-1 ring-2 ring-glitch-danger/80">
              <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size={sizes === "large" ? "lg" : "md"} />
            </span>
          </div>
        </div>
      )}
    </div>
  );
}

/** LIVE pill + viewers, on a picture. */
export function LiveBadge({ viewers, className }: { viewers: number; className?: string }) {
  const t = useT();
  const fmt = useFormat();
  return (
    <span className={cn("inline-flex items-center gap-1.5", className)}>
      <span className="rounded bg-glitch-danger px-1.5 py-0.5 text-[10px] leading-none font-bold tracking-wide text-white">{t("live.state.LIVE")}</span>
      <span className="inline-flex items-center gap-1 rounded bg-black/55 px-1.5 py-0.5 text-[11px] leading-none text-white tabular-nums backdrop-blur-sm">
        <Eye className="size-3" aria-hidden />
        {fmt.number(viewers)}
      </span>
    </span>
  );
}

/**
 * A live on a discovery page.
 * - "wide": 16:9 picture, the usual shelf / grid card.
 * - "tall": 9:16 picture for vertical lives (music & chill shelf).
 * - "row": compact list row (sidebars).
 */
export function LiveCard({ b, refs, variant = "wide", className }: { b: Broadcast; refs: LiveRefs; variant?: "wide" | "tall" | "row"; className?: string }) {
  const topicLabel = useTopicLabel();
  const fmt = useFormat();
  const host = refs.profiles[b.host_user_id];
  const community = b.community_id ? refs.communities[b.community_id] : undefined;
  const topic = topicLabel(b.topic_key);
  if (variant === "row") {
    return (
      <Link
        href={`/app/live/${b.id}`}
        className={cn("group flex items-center gap-2.5 rounded-xl px-2 py-1.5 outline-none transition hover:bg-glitch-surface focus-visible:ring-2 focus-visible:ring-glitch-accent", className)}
        data-testid="live-row"
      >
        <span className="relative shrink-0 rounded-full p-0.5 ring-2 ring-glitch-danger">
          <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="sm" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-semibold text-glitch-text">{host?.displayName ?? "…"}</span>
          <span className="block truncate text-xs text-glitch-muted">{topic ?? b.title}</span>
        </span>
        <span className="inline-flex shrink-0 items-center gap-1 text-xs text-glitch-muted tabular-nums">
          <span className="size-1.5 rounded-full bg-glitch-danger motion-safe:animate-pulse" aria-hidden />
          {fmt.number(b.viewers)}
        </span>
      </Link>
    );
  }
  return (
    <Link
      href={`/app/live/${b.id}`}
      className={cn("group block min-w-0 rounded-2xl outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent", className)}
      data-testid="live-card"
      data-orientation={b.orientation}
    >
      <div className={cn("relative overflow-hidden rounded-2xl ring-1 ring-white/5", variant === "tall" ? "aspect-[9/16]" : "aspect-video")}>
        <LiveThumb b={b} refs={refs} className="absolute inset-0 transition-transform duration-500 group-hover:scale-[1.03]" />
        <div className="absolute inset-x-0 bottom-0 h-1/2 bg-gradient-to-t from-black/70 to-transparent" aria-hidden />
        <LiveBadge viewers={b.viewers} className="absolute top-2 left-2" />
        {variant === "tall" ? (
          <p className="absolute inset-x-2.5 bottom-2.5 line-clamp-2 text-sm leading-snug font-semibold text-white drop-shadow">{b.title}</p>
        ) : null}
      </div>
      <div className="mt-2.5 flex gap-2.5">
        <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="sm" className="mt-0.5 shrink-0" />
        <div className="min-w-0 flex-1">
          {variant === "wide" ? <p className="truncate text-sm leading-snug font-semibold text-glitch-text">{b.title}</p> : null}
          <p className="truncate text-xs text-glitch-muted">{host?.displayName ?? "…"}</p>
          <p className="mt-1 flex flex-wrap items-center gap-1.5">
            {topic ? <span className="rounded-full bg-glitch-surface-2 px-2 py-0.5 text-[11px] text-glitch-muted">{topic}</span> : null}
            {community ? (
              <span className="inline-flex items-center gap-1 truncate text-[11px] text-glitch-muted">
                <Users className="size-3" aria-hidden />
                {community.name}
              </span>
            ) : null}
          </p>
        </div>
      </div>
    </Link>
  );
}
