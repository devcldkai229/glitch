"use client";

import Image from "next/image";

import { CommunityBrandBadge } from "@/components/home/community-brand-badge";
import {
  communityById,
  HOME_FIXTURE_NOW,
} from "@/data/home/home-fixtures";
import type { HomeDataset } from "@/data/home/types";
import { communityUnreadDotClass } from "@/lib/home/community-accent";
import { formatRelativeActivity } from "@/lib/home/relative-time";
import { useFeedUiStore } from "@/stores/feed-ui-store";
import { cn } from "@/lib/utils";

export function ActivitySidebar({ dataset }: { dataset: HomeDataset }) {
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);
  const setCommunityPreviewId = useFeedUiStore(
    (s) => s.setCommunityPreviewId,
  );

  const conversations = dataset.conversations.slice(0, 3);
  const unreadTotal = dataset.communities.reduce(
    (n, c) => n + (c.unreadCount ?? 0),
    0,
  );
  const whatsNew = dataset.activity.slice(0, 3);
  const explore = dataset.discover.slice(0, 3);

  return (
    <aside
      className="hidden w-[300px] shrink-0 flex-col gap-6 overflow-y-auto border-l border-glitch-border/60 px-4 py-5 [scrollbar-width:none] xl:flex xl:w-[320px] [&::-webkit-scrollbar]:hidden"
      aria-label="Context"
    >
      <section aria-labelledby="continue-heading">
        <h2
          id="continue-heading"
          className="font-display text-sm font-semibold tracking-tight text-glitch-text"
        >
          Continue conversations
        </h2>
        <ul className="mt-3 flex flex-col gap-1">
          {conversations.map((c) => {
            const community = communityById(dataset, c.communityId);
            if (!community) return null;
            return (
              <li key={c.id}>
                <button
                  type="button"
                  onClick={() => setDiscussionId(c.id)}
                  className="flex w-full items-start gap-2.5 rounded-xl px-2 py-2 text-left outline-none hover:bg-glitch-surface/50 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                >
                  <span className="relative shrink-0">
                    <CommunityBrandBadge community={community} size="sm" />
                    {c.unreadCount > 0 ? (
                      <span
                        aria-hidden
                        className={cn(
                          "absolute -top-0.5 -right-0.5 size-2 rounded-full",
                          communityUnreadDotClass(community.accent),
                        )}
                      />
                    ) : null}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-xs font-medium text-glitch-text">
                      {community.name} · #{c.channelName}
                    </span>
                    <span className="mt-0.5 line-clamp-2 text-[0.7rem] text-glitch-muted">
                      {c.authorName}: {c.messagePreview}
                    </span>
                    <span className="mt-0.5 block text-[0.65rem] text-glitch-muted/80">
                      {formatRelativeActivity(
                        c.lastActivityAt,
                        HOME_FIXTURE_NOW,
                      )}
                      {c.unreadCount > 0
                        ? ` · ${c.unreadCount} unread`
                        : ""}
                    </span>
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </section>

      <section aria-labelledby="whats-new-heading">
        <div className="flex items-center gap-2">
          <h2
            id="whats-new-heading"
            className="font-display text-sm font-semibold tracking-tight text-glitch-text"
          >
            What&apos;s new
          </h2>
          {unreadTotal > 0 ? (
            <span
              className="rounded-full bg-glitch-accent/20 px-1.5 py-0.5 text-[0.65rem] font-medium text-glitch-accent"
              aria-label={`${unreadTotal} unread`}
            >
              {unreadTotal}
            </span>
          ) : null}
        </div>
        <p className="mt-1 text-[0.7rem] text-glitch-muted">
          Illustrative unread counts from fixtures — not live sync.
        </p>
        <ul className="mt-3 flex flex-col gap-2">
          {whatsNew.map((a) => (
            <li
              key={a.id}
              className="rounded-lg border border-glitch-border/50 bg-glitch-surface/30 px-3 py-2"
            >
              <p className="text-xs font-medium text-glitch-text">{a.title}</p>
              <p className="mt-0.5 text-[0.7rem] text-glitch-muted">
                {a.description}
              </p>
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="explore-heading">
        <h2
          id="explore-heading"
          className="font-display text-sm font-semibold tracking-tight text-glitch-text"
        >
          Communities worth exploring
        </h2>
        <ul className="mt-3 flex flex-col gap-2.5">
          {explore.map((c) => (
            <li key={c.id}>
              <button
                type="button"
                onClick={() => setCommunityPreviewId(c.id)}
                className="group flex w-full overflow-hidden rounded-xl border border-glitch-border/60 text-left outline-none hover:border-glitch-border focus-visible:ring-2 focus-visible:ring-glitch-accent"
              >
                <span className="relative h-[4.5rem] w-20 shrink-0">
                  {c.coverImage ? (
                    <Image
                      src={c.coverImage}
                      alt=""
                      fill
                      sizes="80px"
                      className="pointer-events-none object-cover transition-transform duration-300 group-hover:scale-105"
                    />
                  ) : (
                    <span className="absolute inset-0 bg-glitch-surface" />
                  )}
                </span>
                <span className="flex min-w-0 flex-1 flex-col justify-center gap-0.5 px-3 py-2">
                  <span className="truncate text-xs font-semibold text-glitch-text">
                    {c.name}
                  </span>
                  <span className="line-clamp-2 text-[0.7rem] text-glitch-muted">
                    {c.description}
                  </span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      </section>
    </aside>
  );
}
