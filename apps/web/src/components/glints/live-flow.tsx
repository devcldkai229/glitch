"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, ChevronUp, Radio } from "lucide-react";

import { EmptyState, ErrorState } from "@/components/common/states";
import { GiftOverlay } from "@/components/live/gift-overlay";
import { GiftTray } from "@/components/live/gift-tray";
import { LiveTile } from "@/components/live/live-now";
import { LiveWatch } from "@/components/live/live-watch";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useLiveList } from "@/hooks/live/use-live";
import { useT } from "@/i18n/provider";

/**
 * The Flow's Live tab: every broadcast the viewer may watch, one per screen,
 * swiped vertically like Glints. Only the slide on screen joins its room
 * (player, chat, gifts); the others show their card.
 */
export function LiveFlow() {
  const t = useT();
  const q = useLiveList("broadcasts/live", { limit: 50, refetchMs: 15_000 });
  const [index, setIndex] = useState(0);
  const scroller = useRef<HTMLDivElement>(null);
  const items = q.data?.items ?? [];

  const go = useCallback((to: number) => {
    const el = scroller.current?.children[to] as HTMLElement | undefined;
    el?.scrollIntoView({ behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
  }, []);

  useEffect(() => {
    const root = scroller.current;
    if (!root) return;
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting && e.intersectionRatio > 0.6) setIndex(Number((e.target as HTMLElement).dataset.index));
        }
      },
      { root, threshold: [0.6] },
    );
    Array.from(root.children).forEach((c) => io.observe(c));
    return () => io.disconnect();
  }, [items.length]);

  if (q.isPending) {
    return (
      <div className="mx-auto w-full max-w-xl space-y-3 p-4">
        <Skeleton className="h-[70svh] w-full rounded-2xl" />
      </div>
    );
  }
  if (q.isError) return <ErrorState onRetry={() => void q.refetch()} />;
  if (items.length === 0) return <EmptyState icon={Radio} title={t("live.empty")} description={t("live.emptyBody")} />;

  return (
    <div className="relative min-h-0 flex-1">
      <div ref={scroller} className="h-full snap-y snap-mandatory overflow-y-auto overscroll-contain [scrollbar-width:none]" aria-label={t("glints.flow.mode.live")}>
        {items.map((b, i) => (
          <section
            key={b.id}
            data-index={i}
            aria-roledescription="slide"
            aria-label={t("glints.flow.livePosition", { n: i + 1, total: items.length })}
            className={i === index ? "flex h-full snap-start items-start justify-center px-3 pt-2" : "flex h-full snap-start items-center justify-center px-3 py-4"}
            data-testid="live-slide"
          >
            {i === index ? (
              <div className="w-full max-w-6xl">
                <LiveWatch id={b.id} overlay={GiftOverlay} tray={(x, close) => <GiftTray broadcast={x} onSent={close} />} />
              </div>
            ) : (
              <div className="w-full max-w-sm">
                <LiveTile b={b} refs={q.data} />
              </div>
            )}
          </section>
        ))}
      </div>
      <div className="absolute top-1/2 right-3 hidden -translate-y-1/2 flex-col gap-2 md:flex">
        <Button variant="outline" size="icon" aria-label={t("glints.flow.prevLive")} disabled={index === 0} onClick={() => go(index - 1)}>
          <ChevronUp aria-hidden />
        </Button>
        <Button variant="outline" size="icon" aria-label={t("glints.flow.nextLive")} disabled={index >= items.length - 1} onClick={() => go(index + 1)}>
          <ChevronDown aria-hidden />
        </Button>
      </div>
    </div>
  );
}
