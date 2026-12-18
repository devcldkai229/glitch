// Run: cd apps/web && node --test --experimental-strip-types src/lib/profile/avatar-ref.test.ts
import assert from "node:assert/strict";
import { test } from "node:test";

import { avatarRef, uploadedAvatar } from "./avatar-ref.ts";

test("an uploaded avatar is a URL that changes with every upload", () => {
  const a = avatarRef({ id: "u1", avatar_kind: "OBJECT", avatar_object_key: "avatars/u1/a.png" });
  assert.equal(a, "/api/avatar/u1?v=a.png");
  assert.equal(uploadedAvatar(a), a);
  assert.notEqual(a, avatarRef({ id: "u1", avatar_kind: "OBJECT", avatar_object_key: "avatars/u1/b.png" }));
});

test("a generated avatar stays a seed, and a leftover key or seed is ignored", () => {
  const s = avatarRef({ id: "u1", avatar_kind: "DICEBEAR", avatar_seed: "nexus", avatar_object_key: "avatars/u1/a.png" });
  assert.equal(s, "nexus");
  assert.equal(uploadedAvatar(s), null);
  assert.equal(avatarRef({ id: "u1", avatar_kind: "OBJECT", avatar_seed: "nexus" }), null);
  assert.equal(avatarRef({ id: "u1", avatar_kind: "NONE", avatar_seed: "nexus" }), null);
  assert.equal(uploadedAvatar(null), null);
});
