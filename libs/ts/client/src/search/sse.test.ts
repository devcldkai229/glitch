// Run: cd libs/ts/client && node --test --experimental-strip-types src/search/sse.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { SseParser, splitCitations } from "./sse.ts";

test("parses events split across chunks", () => {
  const p = new SseParser();
  assert.deepEqual(p.push('event: meta\ndata: {"ask_id":"a"}\n\nevent: del'), [{ event: "meta", data: '{"ask_id":"a"}' }]);
  assert.deepEqual(p.push('ta\ndata: {"text":"Xin"}\n'), []);
  assert.deepEqual(p.push("\n"), [{ event: "delta", data: '{"text":"Xin"}' }]);
});

test("handles CRLF, comments and multi-line data", () => {
  const p = new SseParser();
  assert.deepEqual(p.push(": ping\r\n\r\nevent: done\r\ndata: a\r\ndata: b\r\n\r\n"), [{ event: "done", data: "a\nb" }]);
});

test("splits citations from text", () => {
  assert.deepEqual(splitCitations("Thứ Sáu [E1] hoặc [E2]."), [
    { kind: "text", text: "Thứ Sáu " },
    { kind: "cite", ref: "E1" },
    { kind: "text", text: " hoặc " },
    { kind: "cite", ref: "E2" },
    { kind: "text", text: "." },
  ]);
  assert.deepEqual(splitCitations("no refs"), [{ kind: "text", text: "no refs" }]);
});
