import assert from "node:assert/strict";
import { test } from "node:test";

import { clock, groupItems, itemMoves, splitCitations, stripCitations } from "./notes.ts";

test("splitCitations keeps text and markers in order", () => {
  assert.deepEqual(splitCitations("Chose PostgreSQL [E1]. Owner is An [E2][E3]"), [
    { text: "Chose PostgreSQL " },
    { ref: "E1" },
    { text: ". Owner is An " },
    { ref: "E2" },
    { ref: "E3" },
  ]);
  assert.deepEqual(splitCitations("no markers"), [{ text: "no markers" }]);
  assert.deepEqual(splitCitations(""), []);
});

test("stripCitations removes markers for read-aloud", () => {
  assert.equal(stripCitations("Chose PostgreSQL [E1]. Done [E12] now"), "Chose PostgreSQL. Done now");
});

test("clock formats meeting offsets", () => {
  assert.equal(clock(0), "0:00");
  assert.equal(clock(65_400), "1:05");
  assert.equal(clock(3_725_000), "1:02:05");
  assert.equal(clock(-5), "0:00");
});

test("itemMoves mirrors the service lifecycle", () => {
  assert.deepEqual(itemMoves("DECISION", "AGREED_IN_TRANSCRIPT"), ["CONFIRMED_BY_USER", "REVOKED"]);
  assert.deepEqual(itemMoves("DECISION", "SUPERSEDED"), []);
  assert.deepEqual(itemMoves("ACTION", "CANDIDATE"), ["CONFIRMED", "REJECTED"]);
  assert.deepEqual(itemMoves("ACTION", "CONFIRMED"), ["REJECTED"]);
  assert.deepEqual(itemMoves("TOPIC", "NOTED"), []);
});

test("groupItems puts current items first, then meeting order", () => {
  const g = groupItems([
    { id: "a", kind: "DECISION", state: "REVOKED", first_ms: 10 },
    { id: "b", kind: "DECISION", state: "AGREED_IN_TRANSCRIPT", first_ms: 50 },
    { id: "c", kind: "DECISION", state: "PROPOSED", first_ms: 20 },
    { id: "d", kind: "ACTION", state: "CANDIDATE", first_ms: 5 },
    { id: "e", kind: "OTHER", state: "X", first_ms: 0 },
  ]);
  assert.deepEqual(g.DECISION.map((i) => i.id), ["c", "b", "a"]);
  assert.deepEqual(g.ACTION.map((i) => i.id), ["d"]);
  assert.equal(g.TOPIC.length + g.QUESTION.length, 0);
});
