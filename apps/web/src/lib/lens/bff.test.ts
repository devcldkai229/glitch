import assert from "node:assert/strict";
import { test } from "node:test";

import { callbackFailure, callbackInput, parseAskBody, pickFragment, safeAskId, upstreamFailure } from "./bff.ts";

const CH = "0193a7f4-1c2d-7e3f-8a9b-0c1d2e3f4a5b";
const STATE = "s".repeat(32);

test("ask body: valid input is trimmed and the channel lowercased", () => {
  assert.deepEqual(parseAskBody(JSON.stringify({ channel_id: CH.toUpperCase(), question: "  why?  " })), {
    channelId: CH,
    question: "why?",
  });
});

test("ask body: malformed JSON, bad ids and empty or long questions are 400", () => {
  for (const raw of [
    "not json",
    "null",
    "[]",
    JSON.stringify({ channel_id: "../admin", question: "q" }),
    JSON.stringify({ channel_id: CH, question: "   " }),
    JSON.stringify({ channel_id: CH, question: 42 }),
    JSON.stringify({ channel_id: CH, question: "x".repeat(2001) }),
  ]) {
    const r = parseAskBody(raw);
    assert.ok("error" in r, raw.slice(0, 40));
    assert.equal(r.status, 400);
    assert.equal(r.error, "invalid_input");
  }
});

test("upstream failure keeps Lens's code, unwraps FastAPI detail and maps a 2xx non-stream to 502", () => {
  assert.deepEqual(upstreamFailure(429, false, JSON.stringify({ error: "budget_exceeded", message: "cap" })), {
    status: 429,
    error: "budget_exceeded",
    message: "cap",
  });
  assert.equal(upstreamFailure(409, false, JSON.stringify({ detail: { error: "lens_disabled" } })).error, "lens_disabled");
  assert.deepEqual(upstreamFailure(200, true, "{}"), { status: 502, error: "http_error", message: "lens answered 200" });
  assert.equal(upstreamFailure(503, false, "<html>").error, "http_error");
  // A code that is not a plain identifier is not forwarded to the browser.
  assert.equal(upstreamFailure(400, false, JSON.stringify({ error: "<script>" })).error, "http_error");
});

test("ask id is forwarded only when it is a UUID", () => {
  assert.equal(safeAskId(CH), CH);
  assert.equal(safeAskId("x\r\nset-cookie: a"), null);
  assert.equal(safeAskId(null), null);
});

test("callback input: denial, malformed code or state, and a valid pair", () => {
  assert.deepEqual(callbackInput(new URLSearchParams({ error: "access_denied" })), { error: "github_denied" });
  assert.deepEqual(callbackInput(new URLSearchParams({ code: "abc", state: "short" })), { error: "invalid_state" });
  assert.deepEqual(callbackInput(new URLSearchParams({ code: "a b", state: STATE })), { error: "invalid_state" });
  assert.deepEqual(callbackInput(new URLSearchParams({ code: "abc123", state: STATE })), { code: "abc123", state: STATE });
});

test("callback failure: Lens's code when well-formed, otherwise by status", () => {
  assert.equal(callbackFailure(403, { error: "github_permission" }), "github_permission");
  assert.equal(callbackFailure(400, { error: "Bad Thing!" }), "invalid_state");
  assert.equal(callbackFailure(502, null), "unavailable");
  assert.equal(callbackFailure(404, "oops"), "invalid_state");
});

test("pick fragment needs a well-formed pick token and channel id", () => {
  assert.deepEqual(pickFragment({ pick_token: STATE, channel_id: CH }), { pick: STATE, channel: CH });
  assert.deepEqual(pickFragment({ pick_token: "x", channel_id: CH }), { error: "unavailable" });
  assert.deepEqual(pickFragment({ pick_token: STATE, channel_id: "nope" }), { error: "unavailable" });
  assert.deepEqual(pickFragment(null), { error: "unavailable" });
});
