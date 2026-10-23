"use client";

import Image from "next/image";

import { ActivityReactions } from "@/components/home/activity-reactions";
import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import type {
  AttachmentActivity,
  CommunityPreview,
} from "@/data/home/types";
import { HOME_FIXTURE_NOW } from "@/data/home/home-fixtures";
import { communityTintClass } from "@/lib/home/community-accent";
import { formatRelativeActivity } from "@/lib/home/relative-time";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function AttachmentHighlight({
  item,
  community,
}: {
  item: AttachmentActivity;
  community: CommunityPreview;
}) {
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);
  const setLightbox = useFeedUiStore((s) => s.setLightbox);
  const dual = item.images.length >= 2;

  return (
    <article
      className={cn(
        "overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface/30 transition-colors",
        communityTintClass(community.accent),
      )}
    >
      <div className="flex items-start gap-3 p-4 pb-3">
        <CommunityBrandBadge community={community} size="sm" />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-baseline gap-x-2">
            <p className="text-xs text-glitch-muted">
              {community.name} · #{item.channelName}
            </p>
            <time
              className="ml-auto text-xs text-glitch-muted"
              dateTime={item.createdAt}
            >
              {formatRelativeActivity(item.createdAt, HOME_FIXTURE_NOW)}
            </time>
          </div>
          <h3 className="mt-1 font-display text-base font-semibold tracking-tight text-glitch-text">
            {item.title}
          </h3>
          <p className="mt-1 text-sm text-glitch-muted">
            <span className="font-medium text-glitch-text/85">
              {item.author.displayName}
            </span>{" "}
            {item.body}
          </p>
        </div>
      </div>

      <div
        className={cn(
          "grid gap-0.5 px-1",
          dual ? "grid-cols-2" : "grid-cols-1",
        )}
      >
        {item.images.slice(0, 2).map((img) => (
          <button
            key={img.src}
            type="button"
            className={cn(
              "relative overflow-hidden outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
              dual ? "aspect-[4/3]" : "aspect-[16/10]",
            )}
            onClick={() => setLightbox({ src: img.src, alt: img.alt })}
          >
            <Image
              src={img.src}
              alt={img.alt}
              fill
              sizes={dual ? "400px" : "(max-width: 900px) 100vw, 800px"}
              className="pointer-events-none object-cover transition-transform duration-300 hover:scale-[1.03]"
            />
          </button>
        ))}
      </div>

      <div className="flex flex-wrap items-center gap-3 p-4 pt-3">
        <ActivityReactions activityId={item.id} reactions={item.reactions} />
        <button
          type="button"
          onClick={() => setDiscussionId(item.id)}
          className="ml-auto text-xs font-medium text-glitch-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          Open discussion · {item.replyCount}
        </button>
      </div>
    </article>
  );
}
