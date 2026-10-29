"use client";

import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import { useShell } from "@/components/app-shell/shell-context";
import {
  allActivityItems,
  featuredSpotlights,
} from "@/data/home/activity-fixtures";
import { communityById, HOME_FIXTURE_NOW } from "@/data/home/home-fixtures";
import type { HomeDataset } from "@/data/home/types";
import { formatRelativeActivity } from "@/lib/home/relative-time";
import { useFeedUiStore } from "@/stores/feed-ui-store";

export function DiscussionPreviewSheet({
  dataset,
}: {
  dataset: HomeDataset;
}) {
  const discussionId = useFeedUiStore((s) => s.discussionId);
  const setDiscussionId = useFeedUiStore((s) => s.setDiscussionId);
  const { showNotice } = useShell();

  const fromActivity = allActivityItems().find((i) => i.id === discussionId);
  const fromSpotlight = featuredSpotlights.find((i) => i.id === discussionId);
  const fromConv = dataset.conversations.find((c) => c.id === discussionId);

  const communityId =
    fromActivity?.communityId ??
    fromSpotlight?.communityId ??
    fromConv?.communityId ??
    null;
  const community = communityId
    ? communityById(dataset, communityId)
    : undefined;

  const channelName =
    (fromActivity && "channelName" in fromActivity
      ? fromActivity.channelName
      : undefined) ??
    fromSpotlight?.channelName ??
    fromConv?.channelName;

  const title = channelName ? `#${channelName}` : "Discussion";

  const body =
    fromActivity?.type === "discussion"
      ? fromActivity.excerpt
      : fromActivity?.type === "announcement"
        ? fromActivity.body
        : fromActivity?.type === "attachment"
          ? fromActivity.body
          : fromActivity?.type === "compact"
            ? fromActivity.description
            : fromSpotlight?.body ?? fromConv?.messagePreview;

  const author =
    fromActivity && "author" in fromActivity
      ? fromActivity.author.displayName
      : fromConv?.authorName;

  const createdAt =
    fromActivity?.createdAt ??
    fromSpotlight?.createdAt ??
    fromConv?.lastActivityAt;

  return (
    <Sheet
      open={Boolean(discussionId)}
      onOpenChange={(open) => {
        if (!open) setDiscussionId(null);
      }}
    >
      <SheetContent side="right" className="w-full sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{title}</SheetTitle>
          <SheetDescription>
            {community?.name ?? "Community"} · local preview
          </SheetDescription>
        </SheetHeader>
        <div className="flex flex-1 flex-col gap-4 overflow-y-auto px-4 pb-4">
          {fromSpotlight ? (
            <h3 className="font-display text-lg font-semibold text-glitch-text">
              {fromSpotlight.headline}
            </h3>
          ) : null}
          {author ? (
            <p className="text-sm text-glitch-muted">
              {author}
              {createdAt
                ? ` · ${formatRelativeActivity(createdAt, HOME_FIXTURE_NOW)}`
                : ""}
            </p>
          ) : null}
          {body ? (
            <p className="text-sm leading-relaxed text-glitch-text/90">{body}</p>
          ) : (
            <p className="text-sm text-glitch-muted">
              No preview content for this item.
            </p>
          )}
          <p className="text-xs text-glitch-muted">
            Opening the real channel requires Messaging + Community ACL. This
            drawer is a fixture-only preview.
          </p>
          <Button
            type="button"
            variant="outline"
            className="mt-auto"
            onClick={() =>
              showNotice(
                "Channel view coming soon",
                "Full channel and thread UI will arrive with the Messaging service.",
              )
            }
          >
            Open in channel (soon)
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  );
}
