import { test } from "node:test";
import assert from "node:assert/strict";
import type { MessageWire } from "@glitch/client/messaging/wire";
import { dropPending, EMPTY_HISTORY, lastSeq, MAX_KEPT, mergeHistory, pendingMessage } from "./history-merge.ts";

const msg = (seq: number, version = 1, body = `m${seq}`): MessageWire => ({
  ...pendingMessage("c", "x", "a", body, 0),
  id: `id${seq}`,
  seq,
  version,
});

test("merges in seq order and dedupes by id", () => {
  let h = mergeHistory(EMPTY_HISTORY, [msg(3), msg(1)], { a: { displayName: "A", handle: "a" } });
  h = mergeHistory(h, [msg(2), msg(3)], undefined);
  assert.deepEqual(h.items.map((m) => m.seq), [1, 2, 3]);
  assert.equal(h.profiles.a?.handle, "a");
  assert.equal(lastSeq(h), 3);
});

test("a newer version replaces, an older one is ignored", () => {
  let h = mergeHistory(EMPTY_HISTORY, [msg(1, 2, "edited")], undefined);
  h = mergeHistory(h, [msg(1, 1, "stale")], undefined);
  assert.equal(h.items[0]?.body, "edited");
  h = mergeHistory(h, [msg(1, 3, "again")], undefined);
  assert.equal(h.items[0]?.body, "again");
});

test("unchanged input keeps the same array (no re-render)", () => {
  const h = mergeHistory(EMPTY_HISTORY, [msg(1)], undefined);
  const same = mergeHistory(h, [h.items[0]!], undefined);
  assert.equal(same.items, h.items);
});

test("caps memory, dropping the oldest when live, the newest when paging back", () => {
  const many = Array.from({ length: MAX_KEPT + 10 }, (_, i) => msg(i + 1));
  const live = mergeHistory({ ...EMPTY_HISTORY, hasMoreBefore: false }, many, undefined);
  assert.equal(live.items.length, MAX_KEPT);
  assert.equal(live.items[0]?.seq, 11);
  assert.equal(live.hasMoreBefore, true);
  const back = mergeHistory(EMPTY_HISTORY, many, undefined, { keepOldest: true });
  assert.equal(back.items[0]?.seq, 1);
});

test("pending row sorts last and is dropped", () => {
  let h = mergeHistory(EMPTY_HISTORY, [msg(5)], undefined);
  h = mergeHistory(h, [pendingMessage("c", "k1", "me", "hi", 5)], undefined);
  assert.equal(h.items.at(-1)?.id, "pending:k1");
  h = dropPending(h, "k1");
  assert.deepEqual(h.items.map((m) => m.id), ["id5"]);
});

test("profiles keep their identity when nothing changed", () => {
  const h = mergeHistory(EMPTY_HISTORY, [msg(1)], { a: { displayName: "A", handle: "a" } });
  const same = mergeHistory(h, [msg(2)], { a: { displayName: "A", handle: "a" } });
  assert.equal(same.profiles, h.profiles);
  const renamed = mergeHistory(h, [], { a: { displayName: "B", handle: "a" } });
  assert.notEqual(renamed.profiles, h.profiles);
});
