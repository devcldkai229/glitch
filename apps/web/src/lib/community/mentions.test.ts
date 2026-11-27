/**
 * Run via: node --test --experimental-strip-types src/lib/community/mentions.test.ts
 */
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { encodeMentions, mentionsToPlainText, splitMentions } from "./mentions.ts";

const A = "019e2c0c-dc53-7c6d-8f6d-c28ad6514c57";
const R = "01a00000-0000-7000-8000-000000000abc";

describe("splitMentions", () => {
  it("splits user, role and everyone tokens in order", () => {
    assert.deepEqual(splitMentions(`hi <@${A}> and <@&${R}>, @everyone!`), [
      { kind: "text", text: "hi " },
      { kind: "user", id: A },
      { kind: "text", text: " and " },
      { kind: "role", id: R },
      { kind: "text", text: ", " },
      { kind: "everyone", text: "@everyone" },
      { kind: "text", text: "!" },
    ]);
  });

  it("leaves plain @words and emails alone", () => {
    assert.deepEqual(splitMentions("mail me@everyone.com or ping @bob"), [
      { kind: "text", text: "mail me@everyone.com or ping @bob" },
    ]);
  });

  it("ignores malformed ids", () => {
    assert.deepEqual(splitMentions("<@not-a-uuid>"), [{ kind: "text", text: "<@not-a-uuid>" }]);
  });
});

describe("mentionsToPlainText", () => {
  it("renders names and falls back for unknown members", () => {
    const names = new Map([[A, "Phạm An"]]);
    assert.equal(
      mentionsToPlainText(`<@${A}> và <@${R.replace("abc", "abd")}>`, (id) => names.get(id)),
      "@Phạm An và @member",
    );
  });
});

describe("encodeMentions", () => {
  it("encodes only picked handles, case-insensitively", () => {
    const picked = new Map([["pham_an", A]]);
    assert.equal(encodeMentions("@Pham_An xem nè, @someone khác", picked), `<@${A}> xem nè, @someone khác`);
  });

  it("does not touch emails or already-encoded tokens", () => {
    const picked = new Map([["pham_an", A]]);
    assert.equal(encodeMentions(`mail x@pham_an.vn <@${A}>`, picked), `mail x@pham_an.vn <@${A}>`);
  });
});
