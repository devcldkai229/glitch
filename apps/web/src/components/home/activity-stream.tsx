"use client";

import { useMemo } from "react";

import { AnnouncementHighlight } from "@/components/home/activity-items/announcement-highlight";
import { AttachmentHighlight } from "@/components/home/activity-items/attachment-highlight";
import { CompactActivityItem } from "@/components/home/activity-items/compact-activity-item";
import { CommunityDiscoveryInterlude } from "@/components/home/activity-items/community-discovery-interlude";
import { DiscussionHighlightCard } from "@/components/home/activity-items/discussion-highlight";
import { activityForTab } from "@/data/home/activity-fixtures";
import { communityById } from "@/data/home/home-fixtures";
import type { HomeDataset } from "@/data/home/types";
import { filterFeedByInterests } from "@/lib/home/feed-filter";
import { useFeedUiStore } from "@/stores/feed-ui-store";

export function ActivityStream({ dataset }: { dataset: HomeDataset }) {
  const tab = useFeedUiStore((s) => s.tab);
  const interestFilter = useFeedUiStore((s) => s.interestFilter);

  const items = useMemo(() => {
    const raw = activityForTab(tab);
    if (tab === "highlights") {
      return filterFeedByInterests(
        raw,
        dataset.user.interests,
        interestFilter,
      );
    }
    if (interestFilter && tab === "my-communities") {
      return filterFeedByInterests(raw, dataset.user.interests, interestFilter);
    }
    return raw;
  }, [tab, interestFilter, dataset.user.interests]);

  if (items.length === 0) {
    return (
      <p className="rounded-2xl border border-dashed border-glitch-border px-4 py-10 text-center text-sm text-glitch-muted">
        No sample activity matches this filter. Try another topic or tab.
      </p>
    );
  }

  return (
    <div
      className="flex flex-col gap-4"
      role="tabpanel"
      id={`activity-panel-${tab}`}
      aria-labelledby={`activity-tab-${tab}`}
    >
      {items.map((item) => {
        if (item.type === "discovery") {
          return (
            <CommunityDiscoveryInterlude
              key={item.id}
              item={item}
              dataset={dataset}
            />
          );
        }

        const community = communityById(dataset, item.communityId);
        if (!community) return null;

        switch (item.type) {
          case "announcement":
            return (
              <AnnouncementHighlight
                key={item.id}
                item={item}
                community={community}
              />
            );
          case "discussion":
            return (
              <DiscussionHighlightCard
                key={item.id}
                item={item}
                community={community}
              />
            );
          case "attachment":
            return (
              <AttachmentHighlight
                key={item.id}
                item={item}
                community={community}
              />
            );
          case "compact":
            return (
              <CompactActivityItem
                key={item.id}
                item={item}
                community={community}
              />
            );
          default:
            return null;
        }
      })}
    </div>
  );
}
