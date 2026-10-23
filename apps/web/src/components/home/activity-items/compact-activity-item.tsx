"use client";

import Image from "next/image";

import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import type { CompactActivity, CommunityPreview } from "@/data/home/types";
import { HOME_FIXTURE_NOW } from "@/data/home/home-fixtures";
import { formatRelativeActivity } from "@/lib/home/relative-time";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function CompactActivityItem({
  item,
  community,
}: {
  item: CompactActivity;
  community: CommunityPreview;
}) {
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);

  return (
    <button
      type="button"
      onClick={() => setDiscussionId(item.id)}
      className={cn(
        "flex w-full items-start gap-3 rounded-xl border border-transparent px-2 py-2.5 text-left transition-colors",
        "hover:border-glitch-border/60 hover:bg-glitch-surface/40",
        "outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
        item.unread && "bg-glitch-surface/25",
      )}
    >
      <span className="relative mt-0.5 shrink-0">
        <Image
          src={item.author.avatar}
          alt=""
          width={32}
          height={32}
          className="size-8 rounded-full bg-glitch-surface"
        />
        {item.unread ? (
          <span
            aria-hidden
            className="absolute -top-0.5 -right-0.5 size-2 rounded-full bg-glitch-accent"
          />
        ) : null}
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-sm leading-snug text-glitch-text/90">
          {item.description}
        </p>
        <p className="mt-1 flex flex-wrap items-center gap-2 text-xs text-glitch-muted">
          <CommunityBrandBadge
            community={community}
            size="sm"
            className="!size-5 !rounded-md !text-[0.55rem]"
          />
          <span>
            {community.name} · #{item.channelName}
          </span>
          <time dateTime={item.createdAt}>
            {formatRelativeActivity(item.createdAt, HOME_FIXTURE_NOW)}
          </time>
        </p>
      </div>
    </button>
  );
}
