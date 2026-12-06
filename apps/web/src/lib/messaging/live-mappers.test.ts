/**
 * Run: node --test --experimental-strip-types src/lib/messaging/live-mappers.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { SampleMessage } from "../../data/community/types.ts";
import {
  emojiFromKey,
  mergeChannelMessages,
  mergeMembers,
  mergeThreadReplies,
  profilesToMembers,
  upsertThread,
  wireToSampleMessage,
  wireToSampleThread,
} from "./live-mappers.ts";
import type { MessageWire } from "./wire.ts";

function wire(partial: Partial<MessageWire> = {}): MessageWire {
  return {
    id: "m1",
    channel_id: "ch",
    seq: 1,
    author_id: "u1",
    kind: "USER",
    body: "hello",
    format: "PLAIN",
    reply_to: null,
    thread: null,
    attachments: [],
    reactions: [],
    edited_at: null,
    deleted: false,
    pinned: false,
    created_at: "2026-11-16T10:00:00Z",
    version: 1,
    ...partial,
  };
}

describe("wireToSampleMessage", () => {
  it("maps the server DTO to the presentation shape", () => {
    const m = wireToSampleMessage(
      wire({
        reactions: [{ emoji: "u:👍", count: 2, me: true }, { emoji: "c:abc", count: 1, me: false }],
        thread: { id: "t1", reply_count: 3, last_reply_seq: 9 },
        reply_to: { id: "m0", seq: 0, author_id: "u2", snippet: "earlier" },
        attachments: [
          { id: "a1", position: 0, filename: "doc.pdf", content_type: "application/pdf", size: 2048, width: null, height: null, scan_state: "CLEAN" },
        ],
        pinned: true,
        version: 4,
      }),
    );
    assert.deepEqual(m.reactions, [
      { emoji: "👍", count: 2, me: true },
      { emoji: "c:abc", count: 1, me: false },
    ]);
    assert.equal(m.threadReplyCount, 3);
    assert.deepEqual(m.replyTo, { id: "m0", seq: 0, authorId: "u2", excerpt: "earlier" });
    assert.deepEqual(m.attachments[0], {
      id: "a1", kind: "file", filename: "doc.pdf", sizeLabel: "2 KB", scanState: "CLEAN",
      assetId: "a1", mime: "application/pdf", width: null, height: null,
    });
    assert.equal(m.pinned, true);
    assert.equal(m.version, 4);
    assert.equal(m.status, "ACTIVE");
  });

  it("keeps tombstones in place with an empty body", () => {
    const m = wireToSampleMessage(wire({ deleted: true, body: null, author_id: null }));
    assert.equal(m.status, "DELETED");
    assert.equal(m.body, "");
    assert.equal(m.authorId, "");
  });

  it("strips only the unicode namespace", () => {
    assert.equal(emojiFromKey("u:🎉"), "🎉");
    assert.equal(emojiFromKey("p:pack:item"), "p:pack:item");
  });
});

describe("mergeChannelMessages", () => {
  const base = (id: string, seq: number, extra: Partial<SampleMessage> = {}): SampleMessage => ({
    ...wireToSampleMessage(wire({ id, seq })),
    ...extra,
  });

  it("replaces by id, keeps pending rows and other channels, sorts by seq", () => {
    const other = { ...base("x", 1), channelId: "other" };
    const pending = base("local-1", 99, { sendState: "PENDING" });
    const existing = [other, base("m2", 2, { body: "old" }), pending];
    const merged = mergeChannelMessages(existing, "ch", [base("m1", 1), base("m2", 2, { body: "new", version: 2 })]);
    assert.deepEqual(
      merged.map((m) => m.id),
      ["x", "m1", "m2", "local-1"],
    );
    assert.equal(merged.find((m) => m.id === "m2")?.body, "new");
  });

  it("never downgrades a newer local version with a stale page", () => {
    const merged = mergeChannelMessages([base("m1", 1, { version: 3, body: "edited" })], "ch", [base("m1", 1, { version: 2, body: "stale" })]);
    assert.equal(merged[0].body, "edited");
  });
});

describe("threads and members", () => {
  it("maps and upserts threads by id or root", () => {
    const t = wireToSampleThread({
      id: "t1", channel_id: "ch", root_message_id: "m1", created_by: "u1", name: null, state: "ARCHIVED",
      reply_count: 2, last_reply_seq: null, archived_at: "x", locked_at: null, created_at: "c", updated_at: "u", version: 5,
    });
    assert.equal(t.name, "");
    assert.equal(t.lastReplySeq, 0);
    assert.equal(t.version, 5);
    const list = upsertThread([{ ...t, state: "OPEN", version: 4 }], t);
    assert.equal(list.length, 1);
    assert.equal(list[0].state, "ARCHIVED");
  });

  it("replaces one thread's replies but keeps pending ones", () => {
    const merged = mergeThreadReplies(
      [
        { id: "r-local", parentMessageId: "m1", authorId: "u", body: "", createdAt: "", reactions: [], sendState: "PENDING" },
        { id: "r-old", parentMessageId: "m1", authorId: "u", body: "", createdAt: "", reactions: [] },
        { id: "r-other", parentMessageId: "m2", authorId: "u", body: "", createdAt: "", reactions: [] },
      ],
      "m1",
      [{ id: "r1", parentMessageId: "m1", authorId: "u", body: "", createdAt: "", reactions: [] }],
    );
    assert.deepEqual(merged.map((r) => r.id).sort(), ["r-local", "r-other", "r1"]);
  });

  it("builds members from profiles and upserts", () => {
    const members = profilesToMembers({ u1: { displayName: "Ada Lovelace", handle: "ada" }, u2: { displayName: "", handle: "bob" } }, "c1");
    assert.equal(members.find((m) => m.id === "u1")?.lettermark, "AL");
    assert.equal(members.find((m) => m.id === "u2")?.displayName, "bob");
    const merged = mergeMembers([{ id: "u1", communityId: "c1", displayName: "old", handle: "ada", roleLabel: "Mod", lettermark: "O" }], members);
    assert.equal(merged.length, 2);
    assert.equal(merged.find((m) => m.id === "u1")?.displayName, "Ada Lovelace");
  });
});
