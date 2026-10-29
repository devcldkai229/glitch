"use client";

import Image from "next/image";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useMemo } from "react";

import { ActivityReactions } from "@/components/home/activity-reactions";
import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import { featuredSpotlights } from "@/data/home/activity-fixtures";
import { communityById } from "@/data/home/home-fixtures";
import type { HomeDataset } from "@/data/home/types";
import {
  communityEdgeClass,
  communityTintClass,
} from "@/lib/home/community-accent";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function FeaturedCommunitySpotlight({
  dataset,
}: {
  dataset: HomeDataset;
}) {
  const reduced = useReducedMotion();
  const index = useFeedUiStore((s) => s.spotlightIndex);
  const setIndex = useFeedUiStore((s) => s.setSpotlightIndex);
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);
  const interestFilter = useFeedUiStore((s) => s.interestFilter);

  const spots = useMemo(() => {
    if (!interestFilter) return featuredSpotlights;
    return featuredSpotlights.filter(
      (s) =>
        s.topicKeys.includes(interestFilter) ||
        s.topicKeys.some(
          (k) =>
            k === interestFilter || k.startsWith(`${interestFilter}.`),
        ),
    );
  }, [interestFilter]);

  if (spots.length === 0) return null;

  const safeIndex = ((index % spots.length) + spots.length) % spots.length;
  const spot = spots[safeIndex]!;
  const community = communityById(dataset, spot.communityId);
  if (!community) return null;

  const go = (dir: -1 | 1) => {
    setIndex((safeIndex + dir + spots.length) % spots.length);
  };

  return (
    <section
      className={cn(
        "group relative mb-6 overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface/40",
        communityTintClass(community.accent),
      )}
      aria-roledescription="carousel"
      aria-label="Featured community spotlight"
    >
      <span
        aria-hidden
        className={cn(
          "absolute top-0 bottom-0 left-0 z-20 w-1",
          communityEdgeClass(community.accent),
        )}
      />

      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={spot.id}
          initial={reduced ? false : { opacity: 0.35 }}
          animate={{ opacity: 1 }}
          exit={reduced ? undefined : { opacity: 0 }}
          transition={{ duration: 0.28 }}
          className="relative"
        >
          <div className="relative aspect-[21/9] min-h-[11rem] w-full sm:aspect-[2.4/1] sm:min-h-[14rem]">
            <Image
              src={spot.coverImage}
              alt={spot.coverAlt}
              fill
              priority
              sizes="(max-width: 900px) 100vw, 880px"
              className="pointer-events-none object-cover transition-transform duration-500 group-hover:scale-[1.02]"
            />
            <div
              className="absolute inset-0 bg-gradient-to-t from-glitch-bg via-glitch-bg/55 to-transparent"
              aria-hidden
            />
            <div
              className="absolute inset-0 bg-gradient-to-r from-glitch-bg/80 via-transparent to-transparent"
              aria-hidden
            />
          </div>

          <div className="absolute inset-x-0 bottom-0 z-10 flex flex-col gap-3 p-4 sm:p-6">
            <div className="flex items-center gap-3">
              <CommunityBrandBadge community={community} size="md" />
              <div className="min-w-0">
                <p className="text-[0.65rem] tracking-[0.16em] text-glitch-muted">
                  {spot.eyebrow.toUpperCase()}
                </p>
                <p className="truncate text-sm text-glitch-text/90">
                  {community.name}
                  <span className="text-glitch-muted">
                    {" "}
                    · #{spot.channelName}
                  </span>
                </p>
              </div>
              <span className="ml-auto hidden rounded-full border border-amber-400/30 bg-amber-500/15 px-2 py-0.5 text-[0.65rem] font-medium tracking-wide text-amber-100 sm:inline">
                Announcement
              </span>
            </div>

            <div>
              <h2 className="font-display text-xl font-semibold tracking-tight text-glitch-text sm:text-2xl lg:text-[1.65rem]">
                {spot.headline}
              </h2>
              <p className="mt-1.5 max-w-2xl text-sm leading-relaxed text-glitch-muted sm:text-[0.95rem]">
                {spot.body}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-3">
              <ActivityReactions
                activityId={spot.id}
                reactions={spot.reactions}
              />
              <button
                type="button"
                onClick={() => setDiscussionId(spot.id)}
                className="ml-auto text-sm font-medium text-glitch-accent underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
              >
                View discussion →
              </button>
            </div>
          </div>
        </motion.div>
      </AnimatePresence>

      {spots.length > 1 ? (
        <div className="absolute top-3 right-3 z-20 flex gap-1">
          <button
            type="button"
            aria-label="Previous spotlight"
            onClick={() => go(-1)}
            className="flex size-8 items-center justify-center rounded-lg border border-white/15 bg-black/40 text-glitch-text backdrop-blur-sm outline-none hover:bg-black/55 focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            <ChevronLeft className="size-4" />
          </button>
          <button
            type="button"
            aria-label="Next spotlight"
            onClick={() => go(1)}
            className="flex size-8 items-center justify-center rounded-lg border border-white/15 bg-black/40 text-glitch-text backdrop-blur-sm outline-none hover:bg-black/55 focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            <ChevronRight className="size-4" />
          </button>
        </div>
      ) : null}
    </section>
  );
}
