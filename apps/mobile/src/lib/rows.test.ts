import { test } from "node:test";
import assert from "node:assert/strict";
import type { MessageWire } from "@glitch/client/messaging/wire";
import { isRunHead } from "./rows.ts";

const m = (author: string, at: string, extra: Partial<MessageWire> = {}): MessageWire =>
  ({ id: at, author_id: author, kind: "USER", created_at: at, reply_to: null, ...extra }) as MessageWire;

test("same author within 5 minutes continues the run", () => {
  assert.equal(isRunHead(m("a", "2026-12-18T10:00:00Z"), m("a", "2026-12-18T10:04:00Z")), false);
});

test("author change, long gap, reply or system message start a run", () => {
  assert.equal(isRunHead(undefined, m("a", "2026-12-18T10:00:00Z")), true);
  assert.equal(isRunHead(m("a", "2026-12-18T10:00:00Z"), m("b", "2026-12-18T10:01:00Z")), true);
  assert.equal(isRunHead(m("a", "2026-12-18T10:00:00Z"), m("a", "2026-12-18T10:06:00Z")), true);
  assert.equal(
    isRunHead(m("a", "2026-12-18T10:00:00Z"), m("a", "2026-12-18T10:01:00Z", { reply_to: { id: "x", seq: 1, author_id: "b" } })),
    true,
  );
  assert.equal(isRunHead(m("a", "2026-12-18T10:00:00Z", { kind: "SYSTEM" }), m("a", "2026-12-18T10:01:00Z")), true);
});
