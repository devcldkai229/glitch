"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Gift, Maximize, Minimize, PenTool, Radio, Share2, X } from "lucide-react";
import { toast } from "sonner";

import { EmptyState, ErrorState, PageSkeleton } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { LegendaryBanner } from "@/components/live/legendary-banner";
import { LiveBannerEditor } from "@/components/live/live-banner-editor";
import { LiveChat, type LaneFrame } from "@/components/live/live-chat";
import { LivePlayer } from "@/components/live/live-player";
import { FollowPill, SuggestedLives } from "@/components/live/live-side";
import { buttonVariants } from "@/components/ui/button";
import { useDesignerMe } from "@/hooks/cosmetics/use-designer";
import { useBroadcast, useShareBroadcast } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { liveStage, watchable, type BroadcastDetail } from "@/lib/live/types";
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

/**
 * /app/live/{id}: player + live chat. Broadcast Control decides who may watch.
 * The gift tray opens from the gift button on the player; full screen keeps
 * the realtime chat on the right.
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
  /** Show the "Suggested LIVE" column on wide screens (the watch page; not inside Glint Flow). */
  side?: boolean;
}) {
  const t = useT();
  const fmt = useFormat();
  const q = useBroadcast(id);
  const [ended, setEnded] = useState(false);
  const [removed, setRemoved] = useState(false);
  const [frames, setFrames] = useState<LaneFrame[]>([]);
  const [trayOpen, setTrayOpen] = useState(false);
  const [full, setFull] = useState(false);
  // Designers lay out LEGENDARY banners on the real player (GL-ADR-043).
  const designer = useDesignerMe().data === true;
  const [editing, setEditing] = useState(false);
  const stage = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const onChange = () => setFull(Boolean(stage.current) && document.fullscreenElement === stage.current);
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);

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
  const stageClass = liveStage(b.orientation);
  const toggleFull = () => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void stage.current?.requestFullscreen?.().catch(() => toast.error(t("live.fullscreen.failed")));
  };

  return (
    <div
      ref={stage}
      className={cn(
        "grid justify-center gap-4",
        // A landscape live takes the whole column (a big screen); a vertical one keeps its phone frame.
        wide ? "lg:grid-cols-[minmax(0,1fr)_22rem]" : "lg:grid-cols-[auto_22rem]",
        // The suggested column sits beside phone lives only; a landscape live keeps the width for the screen.
        side && !full && !wide && "xl:grid-cols-[15rem_auto_22rem]",
        full && "h-dvh w-screen grid-cols-[minmax(0,1fr)_minmax(16rem,22rem)] justify-normal gap-0 bg-black lg:grid-cols-[minmax(0,1fr)_22rem]",
      )}
      data-testid="live-stage"
      data-fullscreen={full ? "true" : "false"}
    >
      {side && !full && !wide ? <SuggestedLives current={b.id} className="hidden xl:block" /> : null}
      <div className={cn("min-w-0 space-y-3", full && "relative flex min-h-0 items-center justify-center space-y-0")}>
        {isLive ? (
          <div className={cn("relative overflow-hidden", full ? (wide ? "mx-auto aspect-video w-[min(100%,calc(100dvh*16/9))]" : "mx-auto aspect-[9/16] h-full max-w-full") : cn(stageClass, "rounded-2xl"))}
            data-testid="live-frame"
            data-orientation={b.orientation}
          >
            <LivePlayer broadcastId={b.id} />
            {Overlay ? <Overlay broadcastId={b.id} frames={frames} giftsEnabled={b.gifts_enabled} /> : null}
            {/* The host, as on a phone live: avatar, name and a quick Follow. */}
            <div className="absolute top-3 left-3 z-20 flex max-w-[70%] items-center gap-2 rounded-full bg-black/45 py-1 pr-1.5 pl-1 backdrop-blur-sm" data-testid="live-host-chip">
              <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="sm" />
              <span className="min-w-0">
                {host ? (
                  <Link href={`/app/u/${host.handle}`} className="block truncate text-sm font-semibold text-white hover:underline">
                    {host.displayName}
                  </Link>
                ) : null}
                {b.share_count > 0 ? (
                  <span className="block truncate text-[10px] text-white/70">{t("live.share.count", { count: b.share_count, n: fmt.number(b.share_count) })}</span>
                ) : null}
              </span>
              {b.role !== "HOST" ? <FollowPill userId={b.host_user_id} /> : null}
            </div>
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
              <div id="live-gift-panel" className="scroll-quiet absolute inset-x-2 bottom-2 z-30 max-h-[calc(100%-4rem)] overflow-y-auto rounded-2xl motion-safe:animate-[legendary-in_200ms_ease-out]">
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
          <EmptyState
            icon={Radio}
            title={removed ? t("live.removed.title") : b.state === "STARTING" || b.state === "DRAFT" ? t(`live.state.${b.state}`) : t("live.ended")}
            description={removed ? t("live.removed.body") : b.state === "FAILED" ? t("live.failedBody") : t("live.endedBody")}
          />
        )}
        {!full ? (
          <div className={cn("flex flex-wrap items-center gap-3", stageClass, "aspect-auto")}>
            <UserAvatar name={host?.displayName ?? "?"} dicebearSeed={host?.avatarSeed ?? null} size="md" />
            <div className="min-w-0 flex-1">
              <h1 className="truncate font-display text-lg font-semibold text-glitch-text">{b.title}</h1>
              <p className="text-xs text-glitch-muted">
                {host ? (
                  <Link href={`/app/u/${host.handle}`} className="hover:text-glitch-text">
                    {host.displayName}
                  </Link>
                ) : null}
                {community ? <> · {community.name}</> : null}
                {b.share_count > 0 ? <span data-testid="live-share-count"> · {t("live.share.count", { count: b.share_count, n: fmt.number(b.share_count) })}</span> : null}
              </p>
            </div>
            {isLive ? <span className="rounded-full bg-glitch-danger px-2 py-0.5 text-xs font-semibold text-white">{t("live.state.LIVE")}</span> : null}
            {b.role === "HOST" ? (
              <Link href={`/app/live/studio?id=${b.id}`} className={buttonVariants({ size: "sm", variant: "outline" })}>
                {t("live.studio")}
              </Link>
            ) : null}
          </div>
        ) : null}
      </div>
      {isLive ? (
        <LiveChat
          broadcastId={b.id}
          className={full ? "h-dvh min-h-0 rounded-none border-0 border-l border-white/10 bg-black/80" : "lg:h-[min(calc(100dvh-8.5rem),861px)] lg:min-h-0"}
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
      ) : null}
    </div>
  );
}
