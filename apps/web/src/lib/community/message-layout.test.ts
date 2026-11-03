/**
 * Run: node --test --experimental-strip-types src/lib/community/message-layout.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { SampleMessage } from "../../data/community/types.ts";
import {
  buildMessageListItems,
  findUnreadBoundaryMessageId,
  sortMessagesAsc,
} from "./message-layout.ts";

function msg(
  partial: Partial<SampleMessage> & Pick<SampleMessage, "id" | "createdAt" | "authorId">,
): SampleMessage {
  return {
    channelId: "ch",
    body: "hi",
    reactions: [],
    attachments: [],
    ...partial,
  };
}

describe("message-layout", () => {
  it("sorts ascending", () => {
    const sorted = sortMessagesAsc([
      msg({ id: "b", authorId: "a", createdAt: "2026-10-26T12:00:00.000Z" }),
      msg({ id: "a", authorId: "a", createdAt: "2026-10-25T12:00:00.000Z" }),
    ]);
    assert.equal(sorted[0]?.id, "a");
  });

  it("inserts date and unread separators; groups same author", () => {
    const items = buildMessageListItems([
      msg({
        id: "1",
        authorId: "wm-maya",
        createdAt: "2026-10-26T12:00:00.000Z",
      }),
      msg({
        id: "2",
        authorId: "wm-maya",
        createdAt: "2026-10-26T12:01:00.000Z",
      }),
      msg({
        id: "3",
        authorId: "wm-noah",
        createdAt: "2026-10-26T12:02:00.000Z",
        isUnreadBoundary: true,
      }),
    ]);
    assert.equal(items[0]?.kind, "date");
    assert.equal(items[1]?.kind, "message");
    if (items[1]?.kind === "message") assert.equal(items[1].showHeader, true);
    if (items[2]?.kind === "message") assert.equal(items[2].showHeader, false);
    assert.ok(items.some((i) => i.kind === "unread"));
  });

  it("finds unread boundary message id", () => {
    assert.equal(
      findUnreadBoundaryMessageId([
        msg({
          id: "1",
          authorId: "a",
          createdAt: "2026-10-26T12:00:00.000Z",
        }),
        msg({
          id: "2",
          authorId: "a",
          createdAt: "2026-10-26T12:02:00.000Z",
          isUnreadBoundary: true,
        }),
      ]),
      "2",
    );
    assert.equal(
      findUnreadBoundaryMessageId([
        msg({
          id: "1",
          authorId: "a",
          createdAt: "2026-10-26T12:00:00.000Z",
        }),
      ]),
      null,
    );
  });
});
