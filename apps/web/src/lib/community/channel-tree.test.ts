/**
 * Run: node --test --experimental-strip-types src/lib/community/channel-tree.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { ChannelNode, CommunityWorkspaceBundle } from "../../data/community/types.ts";
import { buildVisibleTree, findChannel, overviewEntryPoints } from "./channel-tree.ts";

function ch(over: Partial<ChannelNode> & Pick<ChannelNode, "id" | "slug">): ChannelNode {
  return {
    communityId: "c1",
    categoryId: "cat1",
    name: over.slug,
    channelType: "TEXT",
    visibility: "INHERIT",
    topic: "",
    slowmodeSeconds: 0,
    nsfw: false,
    retentionDays: null,
    state: "ACTIVE",
    position: 1024,
    unread: false,
    version: 1,
    ...over,
  };
}

const bundle: CommunityWorkspaceBundle = {
  communityId: "c1",
  categories: [
    { id: "cat1", communityId: "c1", name: "Welcome", position: 1024 },
    { id: "cat2", communityId: "c1", name: "Old", position: 2048, archived: true },
  ],
  channels: [
    ch({ id: "g", slug: "general", position: 1024 }),
    ch({ id: "a", slug: "announcements", channelType: "ANNOUNCEMENT", position: 2048 }),
    ch({ id: "p", slug: "ops", visibility: "PRIVATE", position: 3072 }),
    ch({ id: "d", slug: "gone", state: "DELETED", position: 4096 }),
    ch({ id: "o", slug: "loose", categoryId: null, position: 5120 }),
  ],
  members: [],
  messages: [],
  threadReplies: [],
};

const everyoneButPrivate = (c: ChannelNode) => c.state !== "DELETED" && c.visibility !== "PRIVATE";

describe("buildVisibleTree", () => {
  it("filters channels, drops archived categories and groups loose channels last", () => {
    const tree = buildVisibleTree(bundle, everyoneButPrivate);
    assert.deepEqual(
      tree.map((g) => g.category?.id ?? null),
      ["cat1", null],
    );
    assert.deepEqual(
      tree[0]!.channels.map((c) => c.id),
      ["g", "a"],
    );
    assert.deepEqual(
      tree[1]!.channels.map((c) => c.id),
      ["o"],
    );
  });

  it("shows the private channel to someone allowed to see it", () => {
    const ids = buildVisibleTree(bundle, (c) => c.state !== "DELETED").flatMap((g) => g.channels.map((c) => c.id));
    assert.equal(ids.includes("p"), true);
  });
});

describe("findChannel", () => {
  it("returns undefined when the viewer may not see it", () => {
    assert.equal(findChannel(bundle, "p", everyoneButPrivate), undefined);
    assert.equal(findChannel(bundle, "g", everyoneButPrivate)?.slug, "general");
  });
});

describe("overviewEntryPoints", () => {
  it("resolves general and announcements", () => {
    const entries = overviewEntryPoints(bundle, everyoneButPrivate);
    assert.equal(entries.general?.slug, "general");
    assert.equal(entries.announcements?.channelType, "ANNOUNCEMENT");
  });
});
