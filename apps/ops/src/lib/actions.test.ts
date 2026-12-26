import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { ACTIONS, actionOf, APPROVER, type Vars } from "./actions.ts";

const yaml = readFileSync(new URL("../../../../contracts/ops/permissions.yaml", import.meta.url), "utf8");
const tiers = new Map([...yaml.matchAll(/\{ id: ([a-z_.]+), tier: (T\d)/g)].map((m) => [m[1], m[2]]));

test("every action names a permission of the catalogue", () => {
  for (const [name, spec] of Object.entries(ACTIONS)) assert.ok(tiers.has(spec.perm), `${name}: ${spec.perm}`);
});

test("an action binds approval parameters exactly when its permission is T3", () => {
  for (const [name, spec] of Object.entries(ACTIONS)) {
    const t3 = tiers.get(spec.perm) === "T3";
    assert.equal(!!spec.params, t3, name);
    assert.equal(!!spec.target, t3, name);
  }
});

test("undo names a real action", () => {
  for (const [name, spec] of Object.entries(ACTIONS)) if (spec.undo) assert.ok(ACTIONS[spec.undo], name);
});

test("an approval rebuilds the request it was made for", () => {
  const id = "01993f00-0000-7000-8000-000000000001";
  const cases: [string, Vars][] = [
    ["user.disable", { id }],
    ["refund.create", { id, refund_reason: "OPERATOR" }],
    ["refund.settle", { id, bank_reference: " VCB-1 " }],
    ["plan.override", { id, subscriber_type: "USER", plan_code: "plus", days: "30" }],
    ["gift.refund", { id }],
    ["ai.policy", { key: "ai.policy.routing", value: "local_only" }],
    ["config.set", { key: "platform.live.enabled", value: false }],
    ["audit.export", { service: "payment", from: "2026-12-01T00:00", to: "2026-12-02T00:00" }],
    ["staff.invite", { email: " A@B.co ", display_name: "An", roles: ["SUPPORT", "AI_OPS"] }],
    ["staff.roles", { id, grant: ["SUPPORT"], revoke: [], expires_at: "" }],
    ["staff.status", { id, status: "SUSPENDED" }],
    ["staff.mfa", { id }],
  ];
  assert.equal(cases.length, Object.values(ACTIONS).filter((s) => s.params).length);
  for (const [name, vars] of cases) {
    const spec = ACTIONS[name];
    const params = JSON.parse(JSON.stringify(spec.params!(vars)));
    const back = actionOf({ action: spec.perm, target_ref: spec.target!(vars), params_summary: params });
    assert.equal(back?.name, name);
    assert.equal(back!.spec.path(back!.vars), spec.path(vars), name);
    assert.deepEqual(back!.spec.body?.(back!.vars), spec.body?.(vars), name);
    assert.deepEqual(back!.spec.params!(name.startsWith("staff.") ? { ...back!.vars } : back!.vars), params, name);
  }
});

test("APPROVER is approved_by of the catalogue, for every T3 action here", () => {
  const by = new Map([...yaml.matchAll(/\{ id: ([a-z_.]+), .*?approved_by: ([a-z_.]+)/g)].map((m) => [m[1], m[2]]));
  for (const spec of Object.values(ACTIONS)) if (spec.params) assert.equal(APPROVER[spec.perm], by.get(spec.perm), spec.perm);
});
