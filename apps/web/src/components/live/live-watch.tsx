"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Gift, Maximize, Minimize, Radio, Share2, X } from "lucide-react";
import { toast } from "sonner";

import { EmptyState, ErrorState, PageSkeleton } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { LegendaryBanner } from "@/components/live/legendary-banner";
import { LiveChat, type LaneFrame } from "@/components/live/live-chat";
import { LivePlayer } from "@/components/live/live-player";
import { buttonVariants } from "@/components/ui/button";
import { useBroadcast, useShareBroadcast } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { LIVE_STAGE, watchable, type BroadcastDetail } from "@/lib/live/types";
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
export function LiveWatch({ id, overlay: Overlay, tray }: { id: string; overlay?: WatchOverlay; tray?: (b: B) => React.ReactNode }) {
  const t = useT();
  const fmt = useFormat();
  const q = useBroadcast(id);
  const [ended, setEnded] = useState(false);
  const [removed, setRemoved] = useState(false);
  const [frames, setFrames] = useState<LaneFrame[]>([]);
  const [trayOpen, setTrayOpen] = useState(false);
  const [full, setFull] = useState(false);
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
  const toggleFull = () => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void stage.current?.requestFullscreen?.().catch(() => toast.error(t("live.fullscreen.failed")));
  };

  return (
    <div
      ref={stage}
      className={cn(
        "grid justify-center gap-4 lg:grid-cols-[auto_22rem]",
        full && "h-dvh w-screen grid-cols-[minmax(0,1fr)_minmax(16rem,22rem)] justify-normal gap-0 bg-black lg:grid-cols-[minmax(0,1fr)_22rem]",
      )}
      data-testid="live-stage"
      data-fullscreen={full ? "true" : "false"}
    >
      <div className={cn("min-w-0 space-y-3", full && "relative flex min-h-0 items-center justify-center space-y-0")}>
        {isLive ? (
          <div className={cn("relative overflow-hidden", full ? "mx-auto aspect-[9/16] h-full max-w-full" : cn(LIVE_STAGE, "rounded-2xl"))} data-testid="live-frame">
            <LivePlayer broadcastId={b.id} />
            {Overlay ? <Overlay broadcastId={b.id} frames={frames} giftsEnabled={b.gifts_enabled} /> : null}
            <LegendaryBanner frames={frames} current={b.id} />
            <div className="absolute right-3 bottom-3 z-20 flex items-center gap-2">
              <ShareButton b={b} className={CONTROL} />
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
            {canGift && trayOpen && tray ? (
              <div id="live-gift-panel" className="absolute right-3 bottom-14 z-30 [&_header]:pr-9 max-h-[calc(100%-5rem)] w-[min(calc(100%-1.5rem),34rem)] overflow-y-auto rounded-2xl shadow-2xl">
                <button
                  type="button"
                  onClick={() => setTrayOpen(false)}
                  aria-label={t("live.flares.close")}
                  className="absolute top-3 right-3 z-10 grid size-7 place-items-center rounded-full text-glitch-muted outline-none hover:bg-glitch-surface-2 hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
                >
                  <X className="size-4" aria-hidden />
                </button>
                {tray(b)}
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
          <div className={cn("flex flex-wrap items-center gap-3", LIVE_STAGE, "aspect-auto")}>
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
