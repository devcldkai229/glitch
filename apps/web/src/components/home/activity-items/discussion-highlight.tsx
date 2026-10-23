"use client";

import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import { ActivityReactions } from "@/components/home/activity-reactions";
import type {
  CommunityPreview,
  DiscussionHighlightActivity,
} from "@/data/home/types";
import { HOME_FIXTURE_NOW } from "@/data/home/home-fixtures";
import { communityTintClass } from "@/lib/home/community-accent";
import { formatRelativeActivity } from "@/lib/home/relative-time";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function DiscussionHighlightCard({
  item,
  community,
}: {
  item: DiscussionHighlightActivity;
  community: CommunityPreview;
}) {
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);

  return (
    <article
      className={cn(
        "rounded-2xl border border-glitch-border/70 bg-glitch-surface/30 p-4 transition-colors",
        communityTintClass(community.accent),
        item.unread && "ring-1 ring-glitch-accent/15",
      )}
    >
      <div className="flex items-start gap-3">
        <CommunityBrandBadge community={community} size="sm" />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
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
          <h3 className="mt-1.5 font-display text-[1.05rem] font-semibold tracking-tight text-glitch-text">
            {item.title}
          </h3>
          <p className="mt-1.5 text-sm leading-relaxed text-glitch-muted">
            {item.excerpt}
          </p>

          {item.quotedReply ? (
            <blockquote className="mt-3 border-l-2 border-glitch-border pl-3 text-sm text-glitch-text/85">
              <span className="text-glitch-muted">
                {item.quotedAuthor ?? "Reply"}:{" "}
              </span>
              {item.quotedReply}
            </blockquote>
          ) : null}

          <div className="mt-3 flex flex-wrap items-center gap-3">
            <div className="flex -space-x-2" aria-hidden>
              {item.participantNames.slice(0, 4).map((name) => (
                <span
                  key={name}
                  className="flex size-6 items-center justify-center rounded-full border border-glitch-bg bg-glitch-surface text-[0.6rem] font-medium text-glitch-muted"
                  title={name}
                >
                  {name.slice(0, 1)}
                </span>
              ))}
            </div>
            <span className="text-xs text-glitch-muted">
              {item.replyCount} replies · with{" "}
              {item.participantNames.join(", ")}
            </span>
          </div>

          <div className="mt-3 flex flex-wrap items-center gap-3">
            <ActivityReactions
              activityId={item.id}
              reactions={item.reactions}
            />
            <button
              type="button"
              onClick={() => setDiscussionId(item.id)}
              className="ml-auto text-xs font-medium text-glitch-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              View thread →
            </button>
          </div>
        </div>
      </div>
    </article>
  );
}
