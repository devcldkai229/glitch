import assert from "node:assert/strict";
import test from "node:test";

import { auditActionKey, auditActorLabel, auditReasonKey } from "./audit.ts";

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

test("actor: system, me, another member (short id only)", () => {
  const id = "0193ab12-3456-7000-8000-000000000001";
  assert.deepEqual(auditActorLabel("SYSTEM", null, id), { key: "lens.activity.system" });
  assert.deepEqual(auditActorLabel("USER", id, id), { key: "lens.activity.you" });
  assert.deepEqual(auditActorLabel("USER", id, null), { key: "lens.activity.member", params: { id: "0193ab12" } });
  assert.deepEqual(auditActorLabel("USER", null, id), { key: "lens.activity.system" });
});
