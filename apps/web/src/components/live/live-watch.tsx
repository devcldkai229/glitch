"use client";

import Link from "next/link";
import { useState } from "react";
import { Radio } from "lucide-react";

import { EmptyState, ErrorState, PageSkeleton } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { LiveChat, type LaneFrame } from "@/components/live/live-chat";
import { LivePlayer } from "@/components/live/live-player";
import { buttonVariants } from "@/components/ui/button";
import { useBroadcast } from "@/hooks/live/use-live";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { watchable, type BroadcastDetail } from "@/lib/live/types";

/** Extra layers above the player (gift overlay, M6) receive live-lane frames. */
export type WatchOverlay = (props: { broadcastId: string; frames: LaneFrame[]; giftsEnabled: boolean }) => React.ReactNode;

/** /app/live/{id}: player + live chat. Broadcast Control decides who may watch. */
export function LiveWatch({
  id,
  overlay: Overlay,
  footer,
}: {
  id: string;
  overlay?: WatchOverlay;
  footer?: (b: BroadcastDetail["broadcast"]) => React.ReactNode;
}) {
  const t = useT();
  const q = useBroadcast(id);
  const [ended, setEnded] = useState(false);
  const [frames, setFrames] = useState<LaneFrame[]>([]);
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
  const isLive = watchable(b.state) && !ended;
  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_22rem]">
      <div className="space-y-3">
        {isLive ? (
          <div className="relative">
            <LivePlayer broadcastId={b.id} portrait={b.orientation === "PORTRAIT"} />
            {Overlay ? <Overlay broadcastId={b.id} frames={frames} giftsEnabled={b.gifts_enabled} /> : null}
          </div>
        ) : (
          <EmptyState
            icon={Radio}
            title={b.state === "STARTING" || b.state === "DRAFT" ? t(`live.state.${b.state}`) : t("live.ended")}
            description={b.state === "FAILED" ? t("live.failedBody") : t("live.endedBody")}
          />
        )}
        <div className="flex flex-wrap items-center gap-3">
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
            </p>
          </div>
          {isLive ? <span className="rounded-full bg-glitch-danger px-2 py-0.5 text-xs font-semibold text-white">{t("live.state.LIVE")}</span> : null}
          {b.role === "HOST" ? (
            <Link href={`/app/live/studio?id=${b.id}`} className={buttonVariants({ size: "sm", variant: "outline" })}>
              {t("live.studio")}
            </Link>
          ) : null}
        </div>
        {isLive && footer ? footer(b) : null}
      </div>
      {isLive ? (
        <LiveChat
          broadcastId={b.id}
          onFrame={Overlay ? (f) => setFrames((fs) => [...fs.slice(-40), f]) : undefined}
          onEnded={() => {
            setEnded(true);
            void q.refetch();
          }}
        />
      ) : null}
    </div>
  );
}
