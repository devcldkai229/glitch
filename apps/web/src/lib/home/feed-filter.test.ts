/**
 * Run via: node --test --experimental-strip-types src/lib/home/feed-filter.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import {
  filterFeedByInterests,
  scoreFeedItem,
} from "./feed-filter.ts";
import type { CommunityActivity } from "../../data/home/types.ts";

const gamingItem = {
  id: "a",
  type: "compact",
  communityId: "c1",
  channelName: "game-room",
  topicKeys: ["gaming"],
  visibility: "public",
  createdAt: "2026-10-23T10:00:00.000Z",
  author: {
    id: "u1",
    displayName: "Noah",
    username: "noah",
    avatar: "/x.png",
  },
  description: "Co-op tonight",
} satisfies CommunityActivity;

const designItem = {
  id: "b",
  type: "compact",
  communityId: "c2",
  channelName: "critique",
  topicKeys: ["design"],
  visibility: "public",
  createdAt: "2026-10-23T09:00:00.000Z",
  author: {
    id: "u2",
    displayName: "Sam",
    username: "sam",
    avatar: "/y.png",
  },
  description: "Layout options",
} satisfies CommunityActivity;

const items: CommunityActivity[] = [gamingItem, designItem];

describe("feed-filter", () => {
  it("scores items that match interests higher", () => {
    assert.ok(
      scoreFeedItem(gamingItem, ["gaming"]) >
        scoreFeedItem(designItem, ["gaming"]),
    );
  });

  it("filters by interest chip", () => {
    const filtered = filterFeedByInterests(items, ["tech"], "gaming");
    assert.ok(
      filtered.every((i) =>
        i.topicKeys.some((k) => k.includes("gaming") || k === "gaming"),
      ),
    );
  });

  it("returns sorted list without dropping items when filter is null", () => {
    const sorted = filterFeedByInterests(items, ["tech", "gaming"], null);
    assert.equal(sorted.length, items.length);
  });
});
