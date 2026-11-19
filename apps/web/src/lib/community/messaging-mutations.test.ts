/**
 * Run: node --test --experimental-strip-types src/lib/community/messaging-mutations.test.ts
 *
 * messaging-mutations.ts / messaging-normalize.ts are leaf modules (type-only imports).
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { CommunityWorkspaceBundle } from "../../data/community/types.ts";
import {
  deleteMessage,
  editMessage,
  markRead,
  sendMessage,
  toggleReactionCap,
  validateAttachmentDraft,
} from "./messaging-mutations.ts";
import {
  approximateUnread,
  channelLastSeq,
  mainTimelineMessages,
  normalizeWorkspaceBundle,
  unreadBadgeLabel,
} from "./messaging-normalize.ts";

function baseBundle(): CommunityWorkspaceBundle {
  return normalizeWorkspaceBundle({
    communityId: "cw-test",
    categories: [],
    channels: [
      {
        id: "ch-1",
        communityId: "cw-test",
        categoryId: null,
        name: "general",
        slug: "general",
        channelType: "TEXT",
        topic: "",
        position: 1,
        slowmodeSeconds: 0,
        nsfw: false,
        retentionDays: null,
        state: "ACTIVE",
        visibility: "INHERIT",
        unread: true,
        version: 1,
      },
    ],
    members: [
      {
        id: "wm-a",
        communityId: "cw-test",
        displayName: "Ada",
        handle: "ada",
        roleLabel: "Member",
        lettermark: "A",
      },
    ],
    messages: [
      {
        id: "m1",
        channelId: "ch-1",
        authorId: "wm-a",
        body: "Hello",
        createdAt: "2026-10-26T12:00:00.000Z",
        reactions: [],
        attachments: [],
        isUnreadBoundary: true,
      },
      {
        id: "m2",
        channelId: "ch-1",
        authorId: "wm-a",
        body: "World",
        createdAt: "2026-10-26T12:01:00.000Z",
        reactions: [],
        attachments: [],
      },
      {
        id: "m-thread",
        channelId: "ch-1",
        authorId: "wm-a",
        body: "thread reply",
        createdAt: "2026-10-26T12:02:00.000Z",
        reactions: [],
        attachments: [],
        threadRootId: "m1",
      },
    ],
    threadReplies: [],
  });
}

describe("messaging-mutations", () => {
  it("sends with stable clientMessageId idempotency", () => {
    const b = baseBundle();
    const first = sendMessage(b, {
      channelId: "ch-1",
      authorId: "wm-a",
      body: "Ping",
      clientMessageId: "cli-stable-1",
    });
    assert.ok(first.message);
    const second = sendMessage(first.bundle, {
      channelId: "ch-1",
      authorId: "wm-a",
      body: "Ping again ignored",
      clientMessageId: "cli-stable-1",
    });
    assert.equal(second.message?.id, first.message?.id);
    assert.equal(
      second.bundle.messages.filter((m) => m.clientMessageId === "cli-stable-1")
        .length,
      1,
    );
  });

  it("tombstones delete while keeping seq", () => {
    const b = baseBundle();
    const seq = b.messages.find((m) => m.id === "m1")?.seq;
    const next = deleteMessage(b, "m1");
    const tomb = next.messages.find((m) => m.id === "m1");
    assert.equal(tomb?.status, "DELETED");
    assert.equal(tomb?.seq, seq);
    assert.equal(tomb?.body, "");
  });

  it("edit conflict when version mismatches", () => {
    const b = baseBundle();
    const res = editMessage(b, "m1", "edited", 99);
    assert.equal(res.conflict, true);
  });

  it("caps reactions at 20 emoji keys", () => {
    let b = baseBundle();
    for (let i = 0; i < 20; i++) {
      const r = toggleReactionCap(b, "m1", `e${i}`);
      b = r.bundle;
      assert.equal(r.error, undefined);
    }
    const overflow = toggleReactionCap(b, "m1", "overflow");
    assert.ok(overflow.error);
  });

  it("markRead updates approximate unread", () => {
    const b = baseBundle();
    const last = channelLastSeq(b.messages, "ch-1");
    const unreadBefore = approximateUnread(
      last,
      b.lastReadSeq?.["ch-1"] ?? 0,
    );
    assert.ok(unreadBefore > 0);
    const next = markRead(b, "ch-1", last);
    assert.equal(approximateUnread(last, next.lastReadSeq?.["ch-1"] ?? 0), 0);
    assert.equal(unreadBadgeLabel(100), "99+");
  });

  it("main timeline excludes thread replies", () => {
    const b = baseBundle();
    const main = mainTimelineMessages(b.messages, "ch-1");
    assert.ok(main.every((m) => !m.threadRootId));
    assert.ok(!main.some((m) => m.id === "m-thread"));
  });

  it("rejects oversized attachment drafts", () => {
    const b = baseBundle();
    const err = validateAttachmentDraft(
      b,
      { sizeBytes: 50 * 1024 * 1024 },
      0,
    );
    assert.ok(err);
  });
});
