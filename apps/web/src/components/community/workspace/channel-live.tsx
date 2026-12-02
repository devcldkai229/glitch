"use client";

import Link from "next/link";
import { Radio, RefreshCw, Video } from "lucide-react";

import { ErrorState } from "@/components/common/states";
import { LiveCard } from "@/components/live/discover/live-card";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { ChannelNode, CommunityWorld } from "@/data/community/types";
import { useLiveList } from "@/hooks/live/use-live";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

/**
 * A community LIVE channel (GL-ADR-040 origin CHANNEL): the broadcasts on air
 * in this channel, and "Go live here" for members Community lets start a
 * live (START_LIVE). Broadcast Control lists only lives the viewer may watch
 * (VIEW_CHANNEL on this channel), so the page never decides access itself.
 */
export function ChannelLive({
  community,
  channel,
  canStart,
}: {
  community: CommunityWorld;
  channel: ChannelNode;
  canStart: boolean;
}) {
  const t = useT();
  const q = useLiveList(`communities/${community.id}/broadcasts/live`, { limit: 50, refetchMs: 15_000 });
  const lives = (q.data?.items ?? []).filter((b) => b.channel_id === channel.id && b.state !== "ENDED");
  const studio = `/app/live/studio?community=${encodeURIComponent(community.id)}&channel=${encodeURIComponent(channel.id)}`;

  return (
    <div className="min-h-0 flex-1 overflow-y-auto" data-testid="channel-live">
      <div className="mx-auto w-full max-w-5xl px-4 py-6 sm:px-6">
        <header className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <p className="inline-flex items-center gap-1.5 text-xs font-semibold tracking-wide text-glitch-danger uppercase">
              <Radio className="size-3.5" aria-hidden />
              {t("workspace.liveChannel.kicker")}
            </p>
            <h2 className="mt-1 font-display text-2xl font-semibold text-glitch-text">
              {t("workspace.liveChannel.title", { channel: channel.name })}
            </h2>
            <p className="mt-1 max-w-xl text-sm text-glitch-muted">{t("workspace.liveChannel.subtitle")}</p>
          </div>
          {canStart ? (
            <Link
              href={studio}
              data-testid="channel-go-live"
              className={cn(buttonVariants({ size: "lg" }), "gap-2 bg-glitch-danger text-white hover:bg-glitch-danger/90")}
            >
              <Video className="size-4" aria-hidden />
              {t("workspace.liveChannel.goLive")}
            </Link>
          ) : null}
        </header>

        <div className="mt-6">
          {q.isPending ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {Array.from({ length: 3 }, (_, i) => (
                <Skeleton key={i} className="aspect-video w-full rounded-2xl" />
              ))}
            </div>
          ) : q.isError ? (
            <ErrorState compact onRetry={() => void q.refetch()} />
          ) : lives.length ? (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3" data-testid="channel-live-list">
              {lives.map((b) => (
                <LiveCard key={b.id} b={b} refs={q.data} />
              ))}
            </div>
          ) : (
            <div className="relative overflow-hidden rounded-3xl border border-glitch-border bg-glitch-surface/40 px-6 py-14 text-center">
              <div
                aria-hidden
                className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_top,var(--glitch-danger)_0%,transparent_60%)] opacity-[0.08]"
              />
              <span className="relative mx-auto flex size-14 items-center justify-center rounded-full bg-glitch-danger/15 ring-1 ring-glitch-danger/40">
                <Radio className="size-6 text-glitch-danger" aria-hidden />
              </span>
              <h3 className="relative mt-4 font-display text-lg font-semibold text-glitch-text">{t("workspace.liveChannel.emptyTitle")}</h3>
              <p className="relative mx-auto mt-2 max-w-md text-sm text-glitch-muted">
                {canStart ? t("workspace.liveChannel.emptyBodyHost") : t("workspace.liveChannel.emptyBody")}
              </p>
              <button
                type="button"
                onClick={() => void q.refetch()}
                className="relative mt-5 inline-flex items-center gap-1.5 text-xs text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              >
                <RefreshCw className={cn("size-3.5", q.isFetching && "animate-spin")} aria-hidden />
                {t("workspace.liveChannel.refresh")}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
