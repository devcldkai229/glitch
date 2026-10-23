/**
 * Re-exports activity fixtures for gradual migration.
 * Prefer importing from `@/data/home/activity-fixtures`.
 */
export {
  ACTIVITY_FILTERS,
  activityForTab,
  activityForTab as feedForTab,
  allActivityItems,
  discoverFeed,
  featuredSpotlights,
  highlightsFeed,
  highlightsFeed as forYouFeed,
  myCommunitiesFeed,
  myCommunitiesFeed as communitiesFeed,
  discoverFeed as followingFeed,
} from "./activity-fixtures";

export const TRENDING_TOPICS = [
  { key: "tech", label: "Technology" },
  { key: "gaming", label: "Gaming" },
  { key: "tech.ai", label: "Artificial Intelligence" },
] as const;