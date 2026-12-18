import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { MAX_CHAT_LINES, mentionQuery, mentionsOf, mergeLines, splitMentions, type ChatLine } from "./chat.ts";

const line = (id: string, text = id): ChatLine => ({ id, user_id: "u", text, at: "2026-12-01T00:00:00Z" });

describe("live chat", () => {
  it("merges each line once, in order, capped", () => {
    const a = mergeLines([], [line("1"), line("2")]);
    assert.deepEqual(mergeLines(a, [line("2"), line("3")]).map((l) => l.id), ["1", "2", "3"]);
    const many = mergeLines([], Array.from({ length: MAX_CHAT_LINES + 5 }, (_, i) => line(String(i))));
    assert.equal(many.length, MAX_CHAT_LINES);
    assert.equal(many[0].id, "5");
  });

  it("finds mentions of me by handle or display name", () => {
    assert.ok(mentionsOf("hi @kai_99 there", ["kai_99", "Kai Nguyen"]));
    assert.ok(mentionsOf("@Kai great", ["kai_99", "Kai Nguyen"]));
    assert.ok(!mentionsOf("email kai@x.com", ["kai"]));
    assert.ok(!mentionsOf("no mention", ["kai"]));
    assert.ok(!mentionsOf("@someone", []));
  });

  it("reads the @query being typed", () => {
    assert.equal(mentionQuery("hello @ka"), "ka");
    assert.equal(mentionQuery("@"), "");
    assert.equal(mentionQuery("hello @ka there"), null);
    assert.equal(mentionQuery("a@b"), null);
  });

  it("splits known handles for highlighting", () => {
    assert.deepEqual(splitMentions("hi @kai and @nobody", ["kai"]), [
      { text: "hi ", mention: false },
      { text: "@kai", mention: true },
      { text: " and @nobody", mention: false },
    ]);
    assert.deepEqual(splitMentions("plain", []), [{ text: "plain", mention: false }]);
  });
});
