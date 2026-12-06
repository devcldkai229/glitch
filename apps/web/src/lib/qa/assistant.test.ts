import assert from "node:assert/strict";
import { test } from "node:test";

import {
  ASSISTANT_USER_ID,
  confidencePercent,
  isAssistantMessage,
  isAssistantUser,
  parseTags,
  sourceMessageIds,
  stripEvidenceRefs,
} from "./assistant.ts";

test("only a BOT message from the assistant id is an assistant reply", () => {
  assert.equal(isAssistantMessage({ kind: "BOT", authorId: ASSISTANT_USER_ID }), true);
  assert.equal(isAssistantMessage({ kind: "USER", authorId: ASSISTANT_USER_ID }), false);
  assert.equal(isAssistantMessage({ kind: "BOT", authorId: "someone" }), false);
  assert.equal(isAssistantUser(ASSISTANT_USER_ID), true);
  assert.equal(isAssistantUser(null), false);
});

test("evidence markers are removed, text is kept", () => {
  assert.equal(stripEvidenceRefs("Map 5433:5432 [E1] then restart [E2][K1]."), "Map 5433:5432 then restart.");
  assert.equal(stripEvidenceRefs("Line one [E3]\nLine two"), "Line one\nLine two");
  assert.equal(stripEvidenceRefs("[E] stays and [X1] too"), "[E] stays and [X1] too");
});

test("confidence is clamped and rounded", () => {
  assert.equal(confidencePercent(0.816), "82%");
  assert.equal(confidencePercent(3), "100%");
  assert.equal(confidencePercent(Number.NaN), "0%");
});

test("sources keep this channel's distinct messages in order", () => {
  const ch = "c1";
  const got = sourceMessageIds(
    [
      { message_id: "m2", channel_id: ch },
      { message_id: "m1", channel_id: "other" },
      { message_id: "m2", channel_id: ch },
      { message_id: null, channel_id: ch },
      { message_id: "m3", channel_id: ch },
    ],
    ch,
  );
  assert.deepEqual(got, ["m2", "m3"]);
});

test("tags are trimmed, unique and capped", () => {
  assert.deepEqual(parseTags(" Docker, compose ,,docker"), ["docker", "compose"]);
  assert.equal(parseTags(Array.from({ length: 12 }, (_, i) => `t${i}`).join(",")).length, 8);
});
