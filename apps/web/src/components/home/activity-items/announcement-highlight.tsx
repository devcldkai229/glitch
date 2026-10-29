"use client";

import Image from "next/image";

import { ActivityReactions } from "@/components/home/activity-reactions";
import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import type {
  AnnouncementActivity,
  CommunityPreview,
} from "@/data/home/types";
import { HOME_FIXTURE_NOW } from "@/data/home/home-fixtures";
import {
  communityEdgeClass,
  communityTintClass,
} from "@/lib/home/community-accent";
import { formatRelativeActivity } from "@/lib/home/relative-time";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function AnnouncementHighlight({
  item,
  community,
}: {
  item: AnnouncementActivity;
  community: CommunityPreview;
}) {
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);
  const setLightbox = useFeedUiStore((s) => s.setLightbox);

  return (
    <article
      className={cn(
        "relative overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface/35 pl-4 transition-colors",
        communityTintClass(community.accent),
        item.unread && "ring-1 ring-glitch-accent/20",
      )}
    >
      <span
        aria-hidden
        className={cn(
          "absolute top-3 bottom-3 left-0 w-[3px] rounded-full",
          communityEdgeClass(community.accent),
        )}
      />
      {item.unread ? (
        <span className="sr-only">Unread</span>
      ) : null}

      <div className="flex flex-col gap-3 p-4 pl-3">
        <div className="flex items-start gap-3">
          <CommunityBrandBadge community={community} size="sm" />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded-full border border-amber-400/25 bg-amber-500/10 px-2 py-0.5 text-[0.65rem] font-medium text-amber-100">
                Announcement
              </span>
              <p className="truncate text-xs text-glitch-muted">
                {community.name} · #{item.channelName}
              </p>
              <time
                className="ml-auto shrink-0 text-xs text-glitch-muted"
                dateTime={item.createdAt}
              >
                {formatRelativeActivity(item.createdAt, HOME_FIXTURE_NOW)}
              </time>
            </div>
            <h3 className="mt-1.5 font-display text-base font-semibold tracking-tight text-glitch-text">
              {item.title}
            </h3>
            <p className="mt-1 text-sm leading-relaxed text-glitch-muted">
              <span className="font-medium text-glitch-text/85">
                {item.author.displayName}
              </span>{" "}
              {item.body}
            </p>
          </div>
        </div>

        {item.attachment ? (
          <button
            type="button"
            className="relative aspect-[16/9] w-full overflow-hidden rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
            onClick={() =>
              setLightbox({
                src: item.attachment!.src,
                alt: item.attachment!.alt,
              })
            }
          >
            <Image
              src={item.attachment.src}
              alt={item.attachment.alt}
              fill
              sizes="(max-width: 900px) 100vw, 800px"
              className="pointer-events-none object-cover transition-transform duration-300 hover:scale-[1.02]"
            />
          </button>
        ) : null}

        <div className="flex flex-wrap items-center gap-3">
          <ActivityReactions
            activityId={item.id}
            reactions={item.reactions}
          />
          <button
            type="button"
            onClick={() => setDiscussionId(item.id)}
            className="ml-auto text-xs font-medium text-glitch-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            Open channel · {item.replyCount} replies
          </button>
        </div>
      </div>
    </article>
  );
}
