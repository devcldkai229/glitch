"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import {
  ChevronDown,
  ChevronUp,
  Clock,
  Eye,
  Gift,
  Maximize,
  Minimize,
  PanelsLeftBottom,
  PenTool,
  PictureInPicture2,
  Radio,
  Share2,
  Users,
  WifiOff,
  X,
} from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import { EmptyState, ErrorState, PageSkeleton } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate } from "@/components/cosmetics/decorations";
import { useTopicLabel } from "@/components/live/discover/live-card";
import { LiveGoalBar, TopSupporters } from "@/components/live/engagement";
import { LiveSidebar } from "@/components/live/discover/live-sidebar";
import { LegendaryBanner } from "@/components/live/legendary-banner";
import { LiveBannerEditor } from "@/components/live/live-banner-editor";
import { LiveChat, type LaneFrame } from "@/components/live/live-chat";
import { LivePlayer } from "@/components/live/live-player";
import { FollowPill } from "@/components/live/live-side";
import { buttonVariants } from "@/components/ui/button";
import { useDesignerMe } from "@/hooks/cosmetics/use-designer";
import { engagementKeys, useLiveBoard } from "@/hooks/live/use-engagement";
import { useBroadcast, useLiveDiscover, useShareBroadcast } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { liveFor, rank, topicArt } from "@/lib/live/discovery";
import { thumbnailUrl, watchable, type BroadcastDetail } from "@/lib/live/types";
import { cn } from "@/lib/utils";

/** Extra layers above the player (gift overlay, M6) receive live-lane frames. */
export type WatchOverlay = (props: { broadcastId: string; frames: LaneFrame[]; giftsEnabled: boolean }) => React.ReactNode;

type B = BroadcastDetail["broadcast"];

const CONTROL =
  "grid size-9 place-items-center rounded-full bg-black/60 text-white ring-1 ring-white/15 outline-none backdrop-blur-sm transition hover:bg-black/80 focus-visible:ring-2 focus-visible:ring-glitch-accent";

/** Invite friends: native share sheet when the device has one, else copy the link. Every share is counted. */
function ShareButton({ b, className }: { b: B; className?: string }) {
  const t = useT();
  const share = useShareBroadcast();
  const onShare = async () => {
    const url = `${window.location.origin}/app/live/${b.id}`;
    try {
      if (typeof navigator.share === "function") {
        await navigator.share({ title: b.title, text: t("live.share.text", { title: b.title }), url });
        share.mutate({ id: b.id, channel: "NATIVE" });
        return;
      }
      await navigator.clipboard.writeText(url);
      toast.success(t("live.share.copied"), { description: url });
      share.mutate({ id: b.id, channel: "COPY_LINK" });
    } catch (e) {
      // The user closed the share sheet: nothing was shared.
      if (e instanceof DOMException && e.name === "AbortError") return;
      toast.error(t("live.share.failed"));
    }
  };
  return (
    <button type="button" onClick={() => void onShare()} aria-label={t("live.share.button")} title={t("live.share.button")} className={className} data-testid="live-share">
      <Share2 className="size-4" aria-hidden />
    </button>
  );
}

/** Now, ticking every second while `on` (live duration). */
function useNow(on: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!on) return;
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [on]);
  return now;
}

/** The browser is offline (player and chat recover by themselves when it is back). */
function useOffline(): boolean {
  const [off, setOff] = useState(false);
  useEffect(() => {
    const on = () => setOff(!navigator.onLine);
    on();
    window.addEventListener("online", on);
    window.addEventListener("offline", on);
    return () => {
      window.removeEventListener("online", on);
      window.removeEventListener("offline", on);
    };
  }, []);
  return off;
}

/**
 * /app/live/{id}: watching one live (GL-ADR-044). Adaptive: the live sidebar
 * (collapsible) on the left, the stage in the middle at the video's own shape
 * (vertical, horizontal, shared screen, several hosts) over an ambient
 * backdrop, the realtime chat on the right. Theater mode drops the sidebar;
 * full screen keeps the chat. Broadcast Control decides who may watch.
 */
export function LiveWatch({
  id,
  overlay: Overlay,
  tray,
  side = false,
}: {
  id: string;
  overlay?: WatchOverlay;
  /** The gift tray; `close` hides it (after a gift is sent). */
  tray?: (b: B, close: () => void) => React.ReactNode;
  /** The full watch page: live sidebar, theater mode, previous / next live. */
  side?: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const topicLabel = useTopicLabel();
  const router = useRouter();
  const q = useBroadcast(id);
  const discover = useLiveDiscover();
  const [ended, setEnded] = useState(false);
  const [removed, setRemoved] = useState(false);
  const [frames, setFrames] = useState<LaneFrame[]>([]);
  const [trayOpen, setTrayOpen] = useState(false);
  const [full, setFull] = useState(false);
  const [theater, setTheater] = useState(false);
  // Designers lay out LEGENDARY banners on the real player (GL-ADR-043).
  const designer = useDesignerMe().data === true;
  const [editing, setEditing] = useState(false);
  const stage = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLDivElement>(null);
  const offline = useOffline();
  // Goal and top supporters (GL-ADR-046): refreshed when the lane reports a gift or a goal change.
  const qc = useQueryClient();
  const board = useLiveBoard(id);
  const lastFrame = frames[frames.length - 1];
  useEffect(() => {
    if (lastFrame && (lastFrame.type === "gift" || lastFrame.type === "goal")) {
      void qc.invalidateQueries({ queryKey: engagementKeys.board(id) });
    }
  }, [lastFrame, qc, id]);
  const now = useNow(q.data ? watchable(q.data.broadcast.state) : false);

  useEffect(() => {
    const onChange = () => setFull(Boolean(stage.current) && document.fullscreenElement === stage.current);
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);

  // Previous / next live in Discovery's order.
  const order = useMemo(() => {
    const d = discover.data;
    if (!d) return [] as string[];
    return rank(d.items, { interests: d.interests, following: new Set(d.following), now: 0 }).map((x) => x.id);
  }, [discover.data]);
  const at = order.indexOf(id);
  const prevId = at > 0 ? order[at - 1] : null;
  const nextId = at >= 0 ? (order[at + 1] ?? null) : (order[0] ?? null);

  if (q.isLoading) return <PageSkeleton />;
  if (q.isError || !q.data) {
    return q.error instanceof BffError && q.error.status === 404 ? (
      <EmptyState icon={Radio} title={t("live.notFound")} description={t("live.notFoundBody")} />
    ) : (
      <ErrorState onRetry={() => void q.refetch()} />
    );
  }
  const b = q.data.broadcast;
  const host = q.data.profiles[b.host_user_id];
  const community = b.community_id ? q.data.communities[b.community_id] : undefined;
  const isLive = watchable(b.state) && !ended && !removed;
  const canGift = Boolean(tray) && b.gifts_enabled && b.role !== "HOST";
  const wide = b.orientation === "LANDSCAPE";
  const cohosts = b.cohosts ?? 0;
  const topic = topicLabel(b.topic_key);
  const backdrop = thumbnailUrl(b) ?? topicArt(b.topic_key);
  const withSidebar = side && !full && !theater;
  const pipOK = typeof document !== "undefined" && document.pictureInPictureEnabled === true;
  const toggleFull = () => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void stage.current?.requestFullscreen?.().catch(() => toast.error(t("live.fullscreen.failed")));
  };
  const togglePip = () => {
    const v = frame.current?.querySelector("video");
    if (!v) return;
    if (document.pictureInPictureElement) void document.exitPictureInPicture();
    else void v.requestPictureInPicture().catch(() => toast.error(t("live.view.pipFailed")));
  };

  return (
    <div
      ref={stage}
      className={cn(
        "grid gap-4",
        full
          ? "h-dvh w-screen grid-cols-[minmax(0,1fr)_minmax(16rem,22rem)] gap-0 bg-black lg:grid-cols-[minmax(0,1fr)_22rem]"
          : cn("lg:h-[calc(100dvh-6.5rem)]", withSidebar ? "lg:grid-cols-[auto_minmax(0,1fr)_22rem]" : "lg:grid-cols-[minmax(0,1fr)_22rem]"),
      )}
      data-testid="live-stage"
      data-fullscreen={full ? "true" : "false"}
      data-theater={theater ? "true" : "false"}
    >
      {withSidebar ? <LiveSidebar current={b.id} className="hidden min-h-0 lg:flex" /> : null}

      <div className={cn("flex min-h-0 min-w-0 flex-col gap-3", full && "relative")}>
        {/* The stage over its ambient backdrop: no dead space around a vertical live. */}
        <div
          className={cn("relative isolate flex min-h-0 items-center justify-center overflow-hidden", full ? "h-full bg-black" : "rounded-3xl bg-[#07080c] lg:flex-1")}
          data-testid="live-center"
        >
          {!full ? (
            <div className="pointer-events-none absolute inset-0 -z-10" aria-hidden>
              {/* eslint-disable-next-line @next/next/no-img-element -- authenticated BFF image / shipped topic art */}
              <img src={backdrop} alt="" className="size-full scale-125 object-cover opacity-30 blur-3xl saturate-150" />
            </div>
          ) : null}
          {isLive ? (
            <div
              ref={frame}
              className={cn(
                "relative overflow-hidden bg-black",
                full
                  ? wide
                    ? "aspect-video w-[min(100%,calc(100dvh*16/9))]"
                    : "aspect-[9/16] h-full max-w-full"
                  : wide
                    ? "aspect-video w-full lg:w-[min(100%,calc((100dvh-14rem)*16/9))] lg:rounded-2xl"
                    : "aspect-[9/16] w-[min(100%,calc((100dvh-9rem)*9/16))] sm:rounded-2xl lg:my-3 lg:h-[calc(100%-1.5rem)] lg:w-auto lg:max-w-full",
              )}
              data-testid="live-frame"
              data-orientation={b.orientation}
            >
              <LivePlayer broadcastId={b.id} fit={wide ? "contain" : "cover"} />
              {Overlay ? <Overlay broadcastId={b.id} frames={frames} giftsEnabled={b.gifts_enabled} /> : null}
              {/* The host on the picture, as on a phone live (full screen and small screens). */}
              <div
                className={cn("absolute top-3 left-3 z-20 flex max-w-[70%] items-center gap-2 rounded-full bg-black/45 py-1 pr-1.5 pl-1 backdrop-blur-sm", !full && "lg:hidden")}
                data-testid="live-host-chip"
              >
                <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="sm" />
                <span className="min-w-0 truncate text-sm font-semibold text-white">{host?.displayName}</span>
                {b.role !== "HOST" ? <FollowPill userId={b.host_user_id} /> : null}
              </div>
              {board.data?.goal ? (
                // Below the LEGENDARY banner's default band (top 1.5–13%) so the two never overlap.
                <LiveGoalBar goal={board.data.goal} className="absolute top-[15%] right-3 left-3 z-20 max-w-sm lg:right-auto lg:w-[min(22rem,calc(100%-1.5rem))]" />
              ) : null}
              {b.state === "RECONNECTING" || offline ? (
                <div className="absolute inset-x-0 top-14 z-30 mx-auto flex w-fit items-center gap-2 rounded-full bg-black/70 px-3 py-1.5 text-xs text-white" role="status" data-testid="live-reconnecting">
                  <WifiOff className="size-3.5" aria-hidden />
                  {offline ? t("live.view.offline") : t("live.view.reconnecting")}
                </div>
              ) : null}
              {editing ? <LiveBannerEditor onClose={() => setEditing(false)} /> : <LegendaryBanner frames={frames} current={b.id} />}
              <div className="absolute right-3 bottom-3 z-20 flex items-center gap-2">
                <ShareButton b={b} className={CONTROL} />
                {designer && !editing ? (
                  <button
                    type="button"
                    onClick={() => {
                      setTrayOpen(false);
                      setEditing(true);
                    }}
                    aria-label={t("live.bannerEdit.open")}
                    title={t("live.bannerEdit.open")}
                    className={CONTROL}
                    data-testid="live-banner-edit"
                  >
                    <PenTool className="size-4" aria-hidden />
                  </button>
                ) : null}
                {canGift ? (
                  <button
                    type="button"
                    onClick={() => setTrayOpen((o) => !o)}
                    aria-expanded={trayOpen}
                    aria-controls="live-gift-panel"
                    aria-label={trayOpen ? t("live.flares.close") : t("live.flares.open")}
                    title={trayOpen ? t("live.flares.close") : t("live.flares.open")}
                    className={cn(CONTROL, trayOpen && "bg-glitch-accent text-white hover:bg-glitch-accent")}
                    data-testid="gift-toggle"
                  >
                    <Gift className="size-4" aria-hidden />
                  </button>
                ) : null}
                {pipOK ? (
                  <button type="button" onClick={togglePip} aria-label={t("live.view.pip")} title={t("live.view.pip")} className={CONTROL} data-testid="live-pip">
                    <PictureInPicture2 className="size-4" aria-hidden />
                  </button>
                ) : null}
                {side && !full ? (
                  <button
                    type="button"
                    onClick={() => setTheater((x) => !x)}
                    aria-pressed={theater}
                    aria-label={theater ? t("live.view.theaterOff") : t("live.view.theater")}
                    title={theater ? t("live.view.theaterOff") : t("live.view.theater")}
                    className={cn(CONTROL, "hidden lg:grid", theater && "bg-white/25")}
                    data-testid="live-theater"
                  >
                    <PanelsLeftBottom className="size-4" aria-hidden />
                  </button>
                ) : null}
                <button
                  type="button"
                  onClick={toggleFull}
                  aria-label={full ? t("live.fullscreen.exit") : t("live.fullscreen.enter")}
                  title={full ? t("live.fullscreen.exit") : t("live.fullscreen.enter")}
                  className={CONTROL}
                  data-testid="live-fullscreen"
                >
                  {full ? <Minimize className="size-4" aria-hidden /> : <Maximize className="size-4" aria-hidden />}
                </button>
              </div>
              {canGift && trayOpen && tray && !editing ? (
                <div
                  id="live-gift-panel"
                  className="scroll-quiet absolute inset-x-2 bottom-2 z-30 max-h-[calc(100%-4rem)] overflow-y-auto rounded-2xl motion-safe:animate-[legendary-in_200ms_ease-out]"
                >
                  <button
                    type="button"
                    onClick={() => setTrayOpen(false)}
                    aria-label={t("live.flares.close")}
                    className="absolute top-2.5 right-2.5 z-10 grid size-7 place-items-center rounded-full text-white/70 outline-none hover:bg-white/10 hover:text-white focus-visible:ring-2 focus-visible:ring-rose-300"
                  >
                    <X className="size-4" aria-hidden />
                  </button>
                  {tray(b, () => setTrayOpen(false))}
                </div>
              ) : null}
            </div>
          ) : (
            <div className="py-16">
              <EmptyState
                icon={Radio}
                title={removed ? t("live.removed.title") : b.state === "STARTING" || b.state === "DRAFT" ? t(`live.state.${b.state}`) : t("live.ended")}
                description={removed ? t("live.removed.body") : b.state === "FAILED" ? t("live.failedBody") : t("live.endedBody")}
              />
            </div>
          )}
          {/* Previous / next live on the stage's edge, wide screens. */}
          {side && !full && (prevId || nextId) ? (
            <div className="absolute top-1/2 right-3 z-20 hidden -translate-y-1/2 flex-col gap-2 lg:flex">
              <button
                type="button"
                disabled={!prevId}
                onClick={() => prevId && router.push(`/app/live/${prevId}`)}
                aria-label={t("live.view.prev")}
                title={t("live.view.prev")}
                className={cn(CONTROL, "size-10 disabled:opacity-30")}
                data-testid="live-prev"
              >
                <ChevronUp className="size-5" aria-hidden />
              </button>
              <button
                type="button"
                disabled={!nextId}
                onClick={() => nextId && router.push(`/app/live/${nextId}`)}
                aria-label={t("live.view.next")}
                title={t("live.view.next")}
                className={cn(CONTROL, "size-10 disabled:opacity-30")}
                data-testid="live-next"
              >
                <ChevronDown className="size-5" aria-hidden />
              </button>
            </div>
          ) : null}
        </div>

        {/* Streamer information. */}
        {!full ? (
          <div className="flex flex-wrap items-start gap-3 px-1" data-testid="live-info">
            <Link
              href={host ? `/app/u/${host.handle}` : "/app/live"}
              className="shrink-0 rounded-full outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              aria-label={host?.displayName ?? t("live.title")}
            >
              <DecoratedAvatar userId={b.host_user_id} size={56}>
                <span className={cn("block rounded-full p-0.5", isLive && "ring-2 ring-glitch-danger")}>
                  <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="lg" />
                </span>
              </DecoratedAvatar>
            </Link>
            <div className="min-w-0 flex-1 space-y-1">
              <h1 className="line-clamp-2 font-display text-lg leading-snug font-semibold text-glitch-text sm:text-xl">{b.title}</h1>
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                <Nameplate userId={b.host_user_id} className="px-2 py-0.5">
                  {host ? (
                    <Link href={`/app/u/${host.handle}`} className="text-sm font-semibold text-glitch-text hover:underline" data-testid="live-host-name">
                      {host.displayName}
                    </Link>
                  ) : (
                    <span className="text-sm text-glitch-muted">…</span>
                  )}
                </Nameplate>
                {/* Small screens already have Follow on the picture. */}
                {b.role !== "HOST" ? (
                  <span className="hidden lg:inline-flex">
                    <FollowPill userId={b.host_user_id} />
                  </span>
                ) : null}
              </div>
              <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-glitch-muted">
                {isLive ? <span className="rounded bg-glitch-danger px-1.5 py-0.5 text-[10px] leading-none font-bold text-white">{t("live.state.LIVE")}</span> : null}
                {isLive ? (
                  <span className="inline-flex items-center gap-1 tabular-nums" data-testid="live-viewers">
                    <Eye className="size-3.5" aria-hidden /> {t("live.discover.watching", { n: fmt.number(b.viewers) })}
                  </span>
                ) : null}
                {isLive && b.live_at ? (
                  <span className="inline-flex items-center gap-1 tabular-nums" data-testid="live-duration">
                    <Clock className="size-3.5" aria-hidden /> {liveFor(b.live_at, now)}
                  </span>
                ) : null}
                {topic ? (
                  <Link href="/app/live" className="rounded-full bg-glitch-surface-2 px-2 py-0.5 text-glitch-text hover:bg-glitch-surface" data-testid="live-topic">
                    {topic}
                  </Link>
                ) : null}
                {community ? (
                  <Link href={`/app/communities/${community.slug}`} className="inline-flex items-center gap-1 hover:text-glitch-text" data-testid="live-community">
                    <Users className="size-3.5" aria-hidden /> {community.name}
                  </Link>
                ) : null}
                {cohosts > 0 ? <span>{t("live.discover.multiHost", { n: cohosts + 1 })}</span> : null}
                {b.share_count > 0 ? <span data-testid="live-share-count">{t("live.share.count", { count: b.share_count, n: fmt.number(b.share_count) })}</span> : null}
              </p>
            </div>
            {b.role === "HOST" ? (
              <Link href={`/app/live/studio?id=${b.id}`} className={buttonVariants({ size: "sm", variant: "outline" })}>
                {t("live.studio")}
              </Link>
            ) : null}
          </div>
        ) : null}
      </div>

      {isLive ? (
        <div className={cn("flex min-h-0 flex-col gap-3", full && "h-dvh gap-0")}>
          {!full ? <TopSupporters broadcastId={b.id} /> : null}
          <LiveChat
          broadcastId={b.id}
          className={full ? "min-h-0 flex-1 rounded-none border-0 border-l border-white/10 bg-black/80" : "h-[28rem] lg:h-auto lg:min-h-0 lg:flex-1"}
          onFrame={(f) => setFrames((fs) => [...fs.slice(-40), f])}
          onRemoved={() => {
            setRemoved(true);
            if (document.fullscreenElement) void document.exitFullscreen();
          }}
          onEnded={() => {
            setEnded(true);
            if (document.fullscreenElement) void document.exitFullscreen();
            void q.refetch();
          }}
          />
        </div>
      ) : null}
    </div>
  );
}
