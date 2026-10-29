"use client";

import { ActivityFilters } from "@/components/home/activity-filters";
import { ActivityHeader } from "@/components/home/activity-header";
import { ActivitySidebar } from "@/components/home/activity-sidebar";
import { ActivityStream } from "@/components/home/activity-stream";
import { ActivityTabs } from "@/components/home/activity-tabs";
import { CommunityPreviewSheet } from "@/components/home/community-preview-sheet";
import { DiscussionPreviewSheet } from "@/components/home/discussion-preview-sheet";
import { FeaturedCommunitySpotlight } from "@/components/home/featured-community-spotlight";
import { HomeEmptyState } from "@/components/home/home-empty-state";
import { MediaLightbox } from "@/components/home/media-lightbox";
import type { HomeDataset } from "@/data/home/types";
import { useFeedUiStore } from "@/stores/feed-ui-store";

/**
 * Authenticated Home — Community Activity Hub (fixtures only).
 *
 * Future integration:
 * - Activity summaries from Community + Messaging + Notification via BFF,
 *   with ACL recheck before returning any channel content.
 * - No Social Post / follow graph — curated community activity only.
 */
export function HomePage({ dataset }: { dataset: HomeDataset }) {
  const tab = useFeedUiStore((s) => s.tab);
  const isNewUser =
    dataset.communities.length === 0 && dataset.conversations.length === 0;

  return (
    <div className="flex min-h-0 w-full flex-1">
      <main className="min-w-0 flex-1 overflow-y-auto px-4 py-5 [scrollbar-width:none] sm:px-6 lg:px-8 [&::-webkit-scrollbar]:hidden">
        {isNewUser ? (
          <HomeEmptyState dataset={dataset} />
        ) : (
          <div className="mx-auto w-full max-w-[880px]">
            <ActivityHeader displayName={dataset.user.displayName} />
            <ActivityTabs />
            {tab === "highlights" ? <ActivityFilters /> : null}
            {tab === "highlights" ? (
              <FeaturedCommunitySpotlight dataset={dataset} />
            ) : null}
            <ActivityStream dataset={dataset} />
          </div>
        )}
      </main>

      {!isNewUser ? <ActivitySidebar dataset={dataset} /> : null}

      <DiscussionPreviewSheet dataset={dataset} />
      <CommunityPreviewSheet dataset={dataset} />
      <MediaLightbox />
    </div>
  );
}
