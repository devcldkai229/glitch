/**
 * Run: node --test --experimental-strip-types src/lib/community/connection-catchup.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import type { SampleMessage } from "../../data/community/types.ts";
import {
  applyCatchUpEvents,
  buildEventConsistencyDemo,
  mergeMessagesBySeq,
} from "./connection-catchup.ts";

function msg(
  partial: Partial<SampleMessage> & Pick<SampleMessage, "id" | "seq">,
): SampleMessage {
  return {
    channelId: "ch",
    authorId: "u1",
    body: partial.body ?? partial.id,
    createdAt: "2026-11-03T10:00:00.000Z",
    reactions: [],
    attachments: [],
    status: "ACTIVE",
    contentRevision: 1,
    ...partial,
  };
}

describe("connection-catchup", () => {
  it("merges by seq and dedupes duplicate seq", () => {
    const a = msg({ id: "a", seq: 1, body: "one" });
    const b = msg({ id: "b", seq: 2, body: "two" });
    const dup = msg({ id: "dup", seq: 2, body: "two-dup", contentRevision: 2 });
    const merged = mergeMessagesBySeq([a, b], [dup]);
    assert.equal(merged.length, 2);
    assert.equal(merged.find((m) => m.seq === 2)?.body, "two-dup");
  });

  it("ignores stale edits with lower contentRevision", () => {
    const base = [msg({ id: "e", seq: 5, body: "v2", contentRevision: 2 })];
    const next = applyCatchUpEvents(base, [
      {
        type: "STALE_EDIT",
        id: "e",
        body: "v1-stale",
        contentRevision: 1,
        editedAt: "2026-11-03T09:00:00.000Z",
      },
    ]);
    assert.equal(next[0]?.body, "v2");
  });

  it("applies tombstones and keeps seq order from demo batch", () => {
    const events = buildEventConsistencyDemo("ch-x", 100, "u1");
    const next = applyCatchUpEvents([], events);
    const seqs = next.map((m) => m.seq);
    assert.deepEqual(seqs, [...seqs].sort((a, b) => (a ?? 0) - (b ?? 0)));
    const tomb = next.find((m) => m.seq === 101);
    assert.equal(tomb?.status, "DELETED");
    const edited = next.find((m) => m.seq === 103);
    assert.equal(edited?.body, "Edited after catch-up (revision 2).");
    assert.equal(edited?.contentRevision, 2);
  });
});
