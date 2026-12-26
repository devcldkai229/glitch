import assert from "node:assert/strict";
import test from "node:test";

import { auditActionKey, auditActorLabel, auditPageQuery, auditReasonKey } from "./audit.ts";

test("known actions map to their key; unknown ones fall back", () => {
  assert.equal(auditActionKey("SOURCE_PURGED"), "lens.activity.action.SOURCE_PURGED");
  assert.equal(auditActionKey("SOMETHING_NEW"), "lens.activity.action.SETTINGS_CHANGED");
});

test("reasons: none, redundant, known and unknown", () => {
  assert.equal(auditReasonKey("LENS_ENABLED", null), null);
  assert.equal(auditReasonKey("SOURCE_REMOVED", "UNBOUND"), null);
  assert.equal(auditReasonKey("SOURCE_PURGED", "UNBOUND"), "lens.activity.reason.UNBOUND");
  assert.equal(auditReasonKey("SOURCE_REVOKED", "REVOKED"), "lens.activity.reason.REVOKED");
  assert.equal(auditReasonKey("LENS_DISABLED", "<script>"), "lens.activity.reason.other");
});

test("actor: system, me, a named member, an unnamed member (random tail of the id)", () => {
  const id = "0193ab12-3456-7000-8000-00000a3f9c01";
  assert.deepEqual(auditActorLabel("SYSTEM", null, id), { key: "lens.activity.system" });
  assert.deepEqual(auditActorLabel("USER", id, id), { key: "lens.activity.you" });
  assert.deepEqual(auditActorLabel("USER", id, null, { displayName: "Linh", handle: "linh" }), {
    key: "lens.activity.named",
    params: { name: "Linh" },
  });
  assert.deepEqual(auditActorLabel("USER", id, null), { key: "lens.activity.member", params: { id: "0a3f9c01" } });
  assert.deepEqual(auditActorLabel("USER", null, id), { key: "lens.activity.system" });
});

test("unnamed members created a minute apart still get different labels", () => {
  const a = auditActorLabel("USER", "0193ab12-3456-7000-8000-00000000aaaa", null);
  const b = auditActorLabel("USER", "0193ab12-3457-7000-8000-00000000bbbb", null);
  assert.notDeepEqual(a, b);
});

test("BFF query: channel must be a UUID; a bad cursor is dropped; limit is fixed", () => {
  const ch = "0193AB12-3456-7000-8000-000000000001";
  assert.equal(auditPageQuery(new URLSearchParams({ channel_id: "../admin" })), null);
  assert.equal(auditPageQuery(new URLSearchParams()), null);
  assert.deepEqual(auditPageQuery(new URLSearchParams({ channel_id: ch, cursor: "x&limit=1000" })), {
    channelId: ch.toLowerCase(),
    query: "limit=30",
  });
  const cur = "0193ab12-3456-7000-8000-000000000002";
  assert.deepEqual(auditPageQuery(new URLSearchParams({ channel_id: ch, cursor: cur, limit: "100" })), {
    channelId: ch.toLowerCase(),
    query: `limit=30&cursor=${cur}`,
  });
});
