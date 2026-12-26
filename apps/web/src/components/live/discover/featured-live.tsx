"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, Play, Users } from "lucide-react";

import { UserAvatar } from "@/components/common/user-avatar";
import { LiveBadge, LiveThumb, useTopicLabel } from "@/components/live/discover/live-card";
import { LivePlayer } from "@/components/live/live-player";
import { buttonVariants } from "@/components/ui/button";
import { useMotionBudget } from "@/hooks/use-motion-budget";
import { useFormat, useT } from "@/i18n/provider";
import { liveFor, topicArt } from "@/lib/live/discovery";
import { thumbnailUrl, type Broadcast, type LiveRefs } from "@/lib/live/types";
import { cn } from "@/lib/utils";

/** Muted previews need: on screen, a visible tab, full motion budget and no data saver. */
function usePreviewAllowed(el: React.RefObject<HTMLElement | null>): boolean {
  const budget = useMotionBudget();
  const [onScreen, setOnScreen] = useState(false);
  const [saveData] = useState(() => {
    if (typeof navigator === "undefined") return false;
    const c = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection;
    return Boolean(c?.saveData);
  });
  useEffect(() => {
    const node = el.current;
    if (!node || typeof IntersectionObserver === "undefined") return;
    const io = new IntersectionObserver((e) => setOnScreen(e.some((x) => x.isIntersecting && x.intersectionRatio > 0.4)), { threshold: [0, 0.4, 1] });
    io.observe(node);
    return () => io.disconnect();
  }, [el]);
  return onScreen && budget === "full" && !saveData;
}

/**
 * The Discover hero: one featured live at a time, its picture as an ambient
 * backdrop, and a muted LL-HLS preview of that one live only (a single media
 * connection for the whole page, never a WebRTC seat). Vertical, horizontal
 * and multi-host lives keep their shape; arrows and dots switch.
 */
export function FeaturedLive({ items, refs }: { items: Broadcast[]; refs: LiveRefs }) {
  const t = useT();
  const fmt = useFormat();
  const topicLabel = useTopicLabel();
  const [index, setIndex] = useState(0);
  const root = useRef<HTMLElement>(null);
  const allowed = usePreviewAllowed(root);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);
  if (items.length === 0) return null;
  const i = Math.min(index, items.length - 1);
  const b = items[i];
  const host = refs.profiles[b.host_user_id];
  const community = b.community_id ? refs.communities[b.community_id] : undefined;
  const thumb = thumbnailUrl(b);
  const wide = b.orientation === "LANDSCAPE";
  const cohosts = b.cohosts ?? 0;
  const go = (d: number) => setIndex((x) => (x + d + items.length) % items.length);

  return (
    <section
      ref={root}
      aria-roledescription={t("live.discover.featured")}
      aria-label={t("live.discover.featured")}
      className="relative isolate overflow-hidden rounded-3xl bg-[#07080c] ring-1 ring-white/5"
      data-testid="live-featured"
      data-live={b.id}
    >
      {/* Ambient backdrop from the live's own picture (or its topic art). */}
      <div key={b.id} className="absolute inset-0 -z-10 motion-safe:animate-[uv-fade_700ms_ease-out]" aria-hidden>
        {/* eslint-disable-next-line @next/next/no-img-element -- authenticated BFF image / shipped topic art */}
        <img src={thumb ?? topicArt(b.topic_key)} alt="" className="size-full scale-125 object-cover opacity-45 blur-3xl saturate-150" />
        <div className="absolute inset-0 bg-[linear-gradient(90deg,#07080c_0%,rgba(7,8,12,0.85)_38%,rgba(7,8,12,0.35)_100%)]" />
      </div>

      <div className="grid items-center gap-6 p-5 sm:p-7 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:gap-10 lg:p-10">
        <div className="order-2 min-w-0 space-y-4 lg:order-1">
          <div className="flex flex-wrap items-center gap-2">
            <LiveBadge viewers={b.viewers} />
            {b.live_at ? <span className="text-xs text-white/60 tabular-nums">{liveFor(b.live_at, now)}</span> : null}
            {cohosts > 0 ? <span className="rounded-full bg-white/10 px-2 py-0.5 text-[11px] text-white/80">{t("live.discover.multiHost", { n: cohosts + 1 })}</span> : null}
          </div>
          <h2 className="line-clamp-2 font-display text-2xl leading-tight font-semibold text-balance text-white sm:text-3xl xl:text-4xl">{b.title}</h2>
          <div className="flex items-center gap-3">
            <span className="rounded-full p-0.5 ring-2 ring-glitch-danger">
              <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="md" />
            </span>
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-white">{host?.displayName ?? "…"}</p>
              <p className="flex flex-wrap items-center gap-x-2 text-xs text-white/60">
                {topicLabel(b.topic_key) ? <span>{topicLabel(b.topic_key)}</span> : null}
                {community ? (
                  <span className="inline-flex items-center gap-1">
                    <Users className="size-3" aria-hidden /> {community.name}
                  </span>
                ) : null}
                <span>{t("live.discover.watching", { n: fmt.number(b.viewers) })}</span>
              </p>
            </div>
          </div>
          <div className="flex items-center gap-3 pt-1">
            <Link href={`/app/live/${b.id}`} className={cn(buttonVariants({ size: "lg" }), "gap-2 rounded-full bg-glitch-danger px-6 text-white hover:bg-glitch-danger/90")} data-testid="live-featured-watch">
              <Play className="size-4 fill-current" aria-hidden /> {t("live.discover.watch")}
            </Link>
            {items.length > 1 ? (
              <div className="flex items-center gap-1">
                <button type="button" onClick={() => go(-1)} aria-label={t("live.discover.prev")} className="grid size-9 place-items-center rounded-full bg-white/10 text-white outline-none hover:bg-white/20 focus-visible:ring-2 focus-visible:ring-white" data-testid="live-featured-prev">
                  <ChevronLeft className="size-4" aria-hidden />
                </button>
                <button type="button" onClick={() => go(1)} aria-label={t("live.discover.next")} className="grid size-9 place-items-center rounded-full bg-white/10 text-white outline-none hover:bg-white/20 focus-visible:ring-2 focus-visible:ring-white" data-testid="live-featured-next">
                  <ChevronRight className="size-4" aria-hidden />
                </button>
              </div>
            ) : null}
          </div>
          {items.length > 1 ? (
            <div className="flex gap-1.5" role="tablist" aria-label={t("live.discover.featured")}>
              {items.map((x, k) => (
                <button
                  key={x.id}
                  type="button"
                  role="tab"
                  aria-selected={k === i}
                  aria-label={refs.profiles[x.host_user_id]?.displayName ?? x.title}
                  onClick={() => setIndex(k)}
                  className={cn("h-1.5 rounded-full transition-all outline-none focus-visible:ring-2 focus-visible:ring-white", k === i ? "w-6 bg-white" : "w-1.5 bg-white/35 hover:bg-white/60")}
                />
              ))}
            </div>
          ) : null}
        </div>

        {/* The stage: its real shape, a single muted preview while allowed. */}
        <Link
          href={`/app/live/${b.id}`}
          tabIndex={-1}
          aria-hidden
          className={cn(
            "relative order-1 mx-auto block overflow-hidden rounded-2xl bg-black shadow-[0_30px_80px_-20px_rgba(0,0,0,0.8)] ring-1 ring-white/10 lg:order-2",
            wide ? "aspect-video w-full" : "aspect-[9/16] h-[min(26rem,60vh)]",
          )}
        >
          <LiveThumb b={b} refs={refs} sizes="large" className="absolute inset-0" />
          {allowed ? (
            <div key={b.id} className="absolute inset-0" data-testid="live-featured-preview">
              <LivePlayer broadcastId={b.id} preview fit={wide ? "contain" : "cover"} />
            </div>
          ) : null}
          <LiveBadge viewers={b.viewers} className="absolute top-3 left-3 z-10" />
        </Link>
      </div>
    </section>
  );
}
