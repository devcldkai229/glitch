import assert from "node:assert/strict";
import { test } from "node:test";

import { badgeLabel, matchesQuery, newDay, sortFriends, startsGroup, toFriend, type Friend } from "./types.ts";

test("toFriend maps the profile and uses the accept time as 'since'", () => {
  const f = toFriend({
    id: "f1", user_id: "u1", relation: "FRIENDS", requested_at: "2026-01-01T00:00:00Z",
    accepted_at: "2026-01-02T00:00:00Z", updated_at: "2026-01-02T00:00:00Z",
    user: { id: "u1", handle: "an", display_name: "An", avatar_kind: "DICEBEAR", avatar_seed: "s" },
  });
  assert.equal(f.displayName, "An");
  assert.equal(f.avatarSeed, "s");
  assert.equal(f.since, "2026-01-02T00:00:00Z");
  const bare = toFriend({ id: "f2", user_id: "abcdef1234", relation: "INCOMING", requested_at: "x", updated_at: "x" });
  assert.equal(bare.handle, "abcdef12");
  assert.equal(bare.avatarSeed, null);
});

test("sortFriends puts online first, then names accent-insensitively", () => {
  const mk = (userId: string, displayName: string): Friend =>
    ({ friendshipId: userId, userId, relation: "FRIENDS", displayName, handle: userId, avatarSeed: null, since: "" });
  const out = sortFriends([mk("1", "Ánh"), mk("2", "Bảo"), mk("3", "an")], { "2": true }, "vi");
  assert.deepEqual(out.map((f) => f.userId), ["2", "3", "1"]);
});

test("matchesQuery folds Vietnamese diacritics and đ", () => {
  assert.ok(matchesQuery("Vũ Thu Phương", "vu.thu", "phuong"));
  assert.ok(matchesQuery("Đức", "duc", "đức"));
  assert.ok(matchesQuery("X", "handle_1", "HANDLE"));
  assert.ok(!matchesQuery("An", "an", "binh"));
  assert.ok(matchesQuery("An", "an", "  "));
});

test("startsGroup splits on author change and on a 5 minute gap", () => {
  const a = { authorId: "a", createdAt: "2026-01-01T10:00:00Z" };
  assert.ok(startsGroup(undefined, a));
  assert.ok(!startsGroup(a, { authorId: "a", createdAt: "2026-01-01T10:04:00Z" }));
  assert.ok(startsGroup(a, { authorId: "a", createdAt: "2026-01-01T10:06:00Z" }));
  assert.ok(startsGroup(a, { authorId: "b", createdAt: "2026-01-01T10:00:30Z" }));
});

test("newDay and badgeLabel", () => {
  assert.ok(newDay(undefined, "2026-01-01T10:00:00Z"));
  assert.ok(!newDay("2026-01-01T10:00:00", "2026-01-01T11:00:00"));
  assert.ok(newDay("2026-01-01T10:00:00", "2026-01-02T10:00:00"));
  assert.equal(badgeLabel(7), "7");
  assert.equal(badgeLabel(120), "99+");
});
